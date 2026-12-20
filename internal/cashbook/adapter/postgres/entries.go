// Package postgres implements the cashbook repositories with sqlc.
package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/cashbook/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/cashbook/domain"
)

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
	d := e.OccurredOn
	err := r.q.InsertCashEntry(ctx, sqlcgen.InsertCashEntryParams{
		ID: e.ID, HouseholdID: e.HouseholdID, StoreID: e.StoreID, Direction: directionCode[e.Direction],
		Category: string(e.Category), Amount: int64(e.Amount), Method: methodCode[e.Method], AccountID: e.AccountID,
		OccurredOn: time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC), Note: e.Note, Source: sourceCode[e.Source],
		RefType: refType, RefID: e.RefID, AdjustsEntryID: e.AdjustsEntryID, RequestHash: e.RequestHash,
		CreatedBy: e.CreatedBy, CreatedAt: e.CreatedAt,
	})
	if err != nil {
		return fmt.Errorf("insert cash entry: %w", err)
	}
	return nil
}
