package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/sales/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/sales/app"
	"familyshop-hub/internal/sales/domain"
)

var (
	depositCode = map[domain.DepositStatus]string{
		domain.DepositActive: "ACTIVE", domain.DepositApplied: "APPLIED", domain.DepositCancelled: "CANCELLED",
	}
	cancelCode = map[domain.CancelMode]string{domain.CancelRefund: "REFUND", domain.CancelForfeit: "FORFEIT"}
)

// Deposits implements app.DepositRepository.
type Deposits struct{ q *sqlcgen.Queries }

// NewDeposits returns the deposit repository running on tx.
func NewDeposits(tx pgx.Tx) Deposits { return Deposits{sqlcgen.New(tx)} }

// Insert implements app.DepositRepository.
func (r Deposits) Insert(ctx context.Context, d domain.Deposit) error {
	s := d.State()
	return wrap("insert deposit", r.q.InsertDeposit(ctx, sqlcgen.InsertDepositParams{
		ID: s.ID, HouseholdID: s.HouseholdID, StoreID: s.StoreID, CustomerID: s.CustomerID, SerialUnitID: s.SerialUnitID,
		Amount: int64(s.Amount), Method: paymentCode[s.Method], AccountID: s.AccountID, RequestHash: s.RequestHash,
		CreatedBy: s.CreatedBy, CreatedAt: s.CreatedAt,
	}))
}

// depositState turns a row into a deposit.
func depositState(row sqlcgen.Deposit) (domain.DepositState, error) {
	status, err := decode(depositCode, row.Status)
	if err != nil {
		return domain.DepositState{}, err
	}
	method, err := decode(paymentCode, row.Method)
	if err != nil {
		return domain.DepositState{}, err
	}
	s := domain.DepositState{
		ID: row.ID, HouseholdID: row.HouseholdID, StoreID: row.StoreID, CustomerID: row.CustomerID,
		SerialUnitID: row.SerialUnitID, Amount: kernel.Money(row.Amount), Method: method, AccountID: row.AccountID,
		Status: status, AppliedOrderID: row.AppliedOrderID, RequestHash: row.RequestHash, CreatedBy: row.CreatedBy,
		CreatedAt: row.CreatedAt,
	}
	if row.CancelMode != nil {
		mode, err := decode(cancelCode, *row.CancelMode)
		if err != nil {
			return domain.DepositState{}, err
		}
		c := &domain.DepositCancel{Mode: mode, Reason: value(row.CancelReason), RefundAccountID: row.RefundAccountID}
		if row.RefundMethod != nil {
			if c.RefundMethod, err = decode(paymentCode, *row.RefundMethod); err != nil {
				return domain.DepositState{}, err
			}
		}
		if row.CancelledAt != nil {
			c.At = *row.CancelledAt
		}
		if row.CancelledBy != nil {
			c.By = *row.CancelledBy
		}
		s.Cancel = c
	}
	return s, nil
}

// Get implements app.DepositRepository.
func (r Deposits) Get(ctx context.Context, householdID, storeID, id uuid.UUID) (app.DepositView, error) {
	row, err := r.q.GetDeposit(ctx, sqlcgen.GetDepositParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	if err != nil {
		return app.DepositView{}, wrap("get deposit", err)
	}
	s, err := depositState(row.Deposit)
	if err != nil {
		return app.DepositView{}, err
	}
	return app.DepositView{
		DepositState: s, CustomerName: row.CustomerName, CustomerPhone: value(row.CustomerPhone),
		Serial: kernel.Serial(row.Serial), ProductID: row.ProductID, ProductName: row.ProductName,
		SellPrice: kernel.Money(row.SellPrice), CreatedByName: row.CreatedByName, CancelledByName: value(row.CancelledByName),
		AppliedOrderNumber: value(row.AppliedOrderNumber),
		Account:            app.AccountLabel{Name: row.AccountName, Last4: row.AccountLast4},
		RefundAccount:      app.AccountLabel{Name: row.RefundAccountName, Last4: row.RefundAccountLast4},
	}, nil
}

// Lock implements app.DepositRepository.
func (r Deposits) Lock(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]domain.Deposit, error) {
	rows, err := r.q.LockDeposits(ctx, sqlcgen.LockDepositsParams{HouseholdID: householdID, StoreID: storeID, Ids: ids})
	if err != nil {
		return nil, wrap("lock deposits", err)
	}
	out := make(map[uuid.UUID]domain.Deposit, len(rows))
	for _, row := range rows {
		s, err := depositState(row)
		if err != nil {
			return nil, err
		}
		out[s.ID] = domain.RestoreDeposit(s)
	}
	return out, nil
}

// Update implements app.DepositRepository.
func (r Deposits) Update(ctx context.Context, d domain.Deposit) error {
	s := d.State()
	p := sqlcgen.UpdateDepositParams{Status: depositCode[s.Status], AppliedOrderID: s.AppliedOrderID,
		HouseholdID: s.HouseholdID, StoreID: s.StoreID, ID: s.ID}
	if c := s.Cancel; c != nil {
		mode := cancelCode[c.Mode]
		p.CancelMode, p.CancelReason, p.CancelledAt, p.CancelledBy = &mode, &c.Reason, &c.At, &c.By
		if c.Mode == domain.CancelRefund {
			m := paymentCode[c.RefundMethod]
			p.RefundMethod, p.RefundAccountID = &m, c.RefundAccountID
		}
	}
	n, err := r.q.UpdateDeposit(ctx, p)
	if err != nil {
		return wrap("update deposit", err)
	}
	if n != 1 {
		return fmt.Errorf("update deposit %s: %d rows", s.ID, n)
	}
	return nil
}

// List implements app.DepositRepository.
func (r Deposits) List(ctx context.Context, householdID, storeID uuid.UUID, f app.DepositFilter) ([]app.DepositItem, error) {
	p := sqlcgen.ListDepositsParams{HouseholdID: householdID, StoreID: storeID, Before: f.Before,
		RowLimit: int32(f.Limit)} //nolint:gosec // the use case caps it at 101
	if f.Status != nil {
		code := depositCode[*f.Status]
		p.Status = &code
	}
	rows, err := r.q.ListDeposits(ctx, p)
	if err != nil {
		return nil, wrap("list deposits", err)
	}
	out := make([]app.DepositItem, 0, len(rows))
	for _, row := range rows {
		status, err := decode(depositCode, row.Status)
		if err != nil {
			return nil, err
		}
		out = append(out, app.DepositItem{
			ID: row.ID, CustomerID: row.CustomerID, SerialUnitID: row.SerialUnitID, Amount: kernel.Money(row.Amount),
			Status: status, CreatedAt: row.CreatedAt, AppliedOrderID: row.AppliedOrderID, CustomerName: row.CustomerName,
			CustomerPhone: value(row.CustomerPhone), Serial: kernel.Serial(row.Serial), ProductName: row.ProductName,
		})
	}
	return out, nil
}

// Summary implements app.DepositRepository.
func (r Deposits) Summary(ctx context.Context, householdID, storeID uuid.UUID) (app.DepositSummary, error) {
	row, err := r.q.DepositSummary(ctx, sqlcgen.DepositSummaryParams{HouseholdID: householdID, StoreID: storeID})
	if err != nil {
		return app.DepositSummary{}, wrap("deposit summary", err)
	}
	return app.DepositSummary{Count: int(row.DepositCount), Total: kernel.Money(row.Total)}, nil
}
