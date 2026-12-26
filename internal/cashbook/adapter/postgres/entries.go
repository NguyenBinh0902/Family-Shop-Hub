// Package postgres implements the cashbook repositories with sqlc.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"familyshop-hub/internal/cashbook/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/cashbook/app"
	"familyshop-hub/internal/cashbook/domain"
	"familyshop-hub/internal/kernel"
)

func wrap(op string, err error) error {
	var pgErr *pgconn.PgError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("%s: %w", op, app.ErrNotFound)
	case errors.As(err, &pgErr) && pgErr.ConstraintName == "cash_entries_pkey":
		return fmt.Errorf("%s: %w", op, app.ErrDuplicate)
	default:
		return fmt.Errorf("%s: %w", op, err)
	}
}

// decode looks a database code up in a code table.
func decode[K comparable](codes map[K]string, code string) (K, error) {
	for k, c := range codes {
		if c == code {
			return k, nil
		}
	}
	var zero K
	return zero, fmt.Errorf("unknown code %q", code)
}

func pgDate(d kernel.Date) time.Time { return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC) }

var (
	directionCode = map[domain.Direction]string{domain.DirectionIncome: "INCOME", domain.DirectionExpense: "EXPENSE"}
	methodCode    = map[domain.Method]string{
		domain.MethodCash: "CASH", domain.MethodBankTransfer: "BANK_TRANSFER", domain.MethodEWallet: "EWALLET",
	}
	sourceCode = map[domain.Source]string{domain.SourceManual: "MANUAL", domain.SourceSystem: "SYSTEM"}
)

// Entries stores cash entries.
type Entries struct{ q *sqlcgen.Queries }

// NewEntries returns Entries on a transaction.
func NewEntries(tx pgx.Tx) Entries { return Entries{sqlcgen.New(tx)} }

// Insert implements app.EntryRepository.
func (r Entries) Insert(ctx context.Context, e domain.Entry) error {
	var refType *string
	if e.RefType != "" {
		refType = &e.RefType
	}
	err := r.q.InsertCashEntry(ctx, sqlcgen.InsertCashEntryParams{
		ID: e.ID, HouseholdID: e.HouseholdID, StoreID: e.StoreID, Direction: directionCode[e.Direction],
		Category: string(e.Category), Amount: int64(e.Amount), Method: methodCode[e.Method], AccountID: e.AccountID,
		OccurredOn: pgDate(e.OccurredOn), Note: e.Note, Source: sourceCode[e.Source],
		RefType: refType, RefID: e.RefID, AdjustsEntryID: e.AdjustsEntryID, RequestHash: e.RequestHash,
		CreatedBy: e.CreatedBy, CreatedAt: e.CreatedAt,
	})
	return wrap("insert cash entry", err)
}

func entryOf(e sqlcgen.CashEntry) (domain.Entry, error) {
	dir, err := decode(directionCode, e.Direction)
	if err != nil {
		return domain.Entry{}, fmt.Errorf("cash entry %s: %w", e.ID, err)
	}
	method, err := decode(methodCode, e.Method)
	if err != nil {
		return domain.Entry{}, fmt.Errorf("cash entry %s: %w", e.ID, err)
	}
	source, err := decode(sourceCode, e.Source)
	if err != nil {
		return domain.Entry{}, fmt.Errorf("cash entry %s: %w", e.ID, err)
	}
	out := domain.Entry{
		ID: e.ID, HouseholdID: e.HouseholdID, StoreID: e.StoreID, Direction: dir, Category: domain.Category(e.Category),
		Amount: kernel.Money(e.Amount), Method: method, AccountID: e.AccountID, OccurredOn: kernel.DateOf(e.OccurredOn),
		Note: e.Note, Source: source, RefID: e.RefID, AdjustsEntryID: e.AdjustsEntryID, RequestHash: e.RequestHash,
		CreatedBy: e.CreatedBy, CreatedAt: e.CreatedAt,
	}
	if e.RefType != nil {
		out.RefType = *e.RefType
	}
	return out, nil
}

func viewOf(e sqlcgen.CashEntry, createdBy string) (app.EntryView, error) {
	entry, err := entryOf(e)
	return app.EntryView{Entry: entry, CreatedByName: createdBy}, err
}

// Get implements app.EntryRepository.
func (r Entries) Get(ctx context.Context, householdID, storeID, id uuid.UUID) (app.EntryView, error) {
	row, err := r.q.GetCashEntry(ctx, sqlcgen.GetCashEntryParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	if err != nil {
		return app.EntryView{}, wrap("get cash entry", err)
	}
	v, err := viewOf(row.CashEntry, row.CreatedByName)
	v.Account = app.AccountLabel{Name: row.AccountName, Last4: row.AccountLast4}
	return v, err
}

// Lock implements app.EntryRepository.
func (r Entries) Lock(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.Entry, error) {
	if err := r.q.LockCashEntry(ctx, id.String()); err != nil {
		return domain.Entry{}, wrap("lock cash entry", err)
	}
	// Read after the lock: in READ COMMITTED each statement sees what
	// committed before it started, the adjustment that held the lock too.
	row, err := r.q.GetCashEntry(ctx, sqlcgen.GetCashEntryParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	if err != nil {
		return domain.Entry{}, wrap("get cash entry", err)
	}
	return entryOf(row.CashEntry)
}

// Adjustments implements app.EntryRepository.
func (r Entries) Adjustments(ctx context.Context, householdID, storeID, id uuid.UUID) ([]app.EntryView, error) {
	rows, err := r.q.ListAdjustments(ctx, sqlcgen.ListAdjustmentsParams{HouseholdID: householdID, StoreID: storeID, EntryID: &id})
	if err != nil {
		return nil, wrap("list cash adjustments", err)
	}
	out := make([]app.EntryView, 0, len(rows))
	for _, row := range rows {
		v, err := viewOf(row.CashEntry, row.CreatedByName)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func category(c *domain.Category) *string {
	if c == nil {
		return nil
	}
	s := string(*c)
	return &s
}

// List implements app.EntryRepository.
func (r Entries) List(ctx context.Context, householdID, storeID uuid.UUID, f app.BookFilter) ([]app.EntryView, error) {
	rows, err := r.q.ListCashEntries(ctx, sqlcgen.ListCashEntriesParams{
		HouseholdID: householdID, StoreID: storeID, FromDate: pgDate(f.From), ToDate: pgDate(f.To),
		Category: category(f.Category), Before: f.Before, RowLimit: int32(f.Limit), //nolint:gosec // the use case caps it at 101
	})
	if err != nil {
		return nil, wrap("list cash entries", err)
	}
	out := make([]app.EntryView, 0, len(rows))
	for _, row := range rows {
		v, err := viewOf(row.CashEntry, row.CreatedByName)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// Totals implements app.EntryRepository.
func (r Entries) Totals(ctx context.Context, householdID, storeID uuid.UUID, f app.BookFilter) (app.Totals, error) {
	row, err := r.q.CashTotals(ctx, sqlcgen.CashTotalsParams{
		HouseholdID: householdID, StoreID: storeID, FromDate: pgDate(f.From), ToDate: pgDate(f.To), Category: category(f.Category),
	})
	if err != nil {
		return app.Totals{}, wrap("cash totals", err)
	}
	return app.Totals{Income: kernel.Money(row.Income), Expense: kernel.Money(row.Expense)}, nil
}
