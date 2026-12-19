// Package app holds the reporting use cases. Reporting stores nothing of its
// own: every figure is a query over the records of the other contexts
// (BR-24, domain/reporting.md).
package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
)

// SalesFilter selects the sales of one store in [From, To).
type SalesFilter struct {
	From, To time.Time
	// CreatedBy, when set, keeps the orders of one seller (Q6).
	CreatedBy *uuid.UUID
}

// Sales are the figures of a period: orders completed in it, less the
// reversals recorded in it (BR-29).
type Sales struct {
	OrderCount     int
	CancelledCount int
	Revenue        kernel.Money
}

// SalesReader reads sales figures.
type SalesReader interface {
	Day(ctx context.Context, householdID, storeID uuid.UUID, f SalesFilter) (Sales, error)
}

// Repos are the readers of one transaction.
type Repos struct {
	Sales SalesReader
}

// TxRunner opens transactions. *db.TxRunner[Repos] implements it.
type TxRunner interface {
	InReadTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
}

// Service implements the reporting use cases.
type Service struct {
	tx    TxRunner
	clock kernel.Clock
}

// NewService returns a Service.
func NewService(tx TxRunner, clock kernel.Clock) *Service { return &Service{tx: tx, clock: clock} }

// Scope says whose sales a figure counts.
type Scope int

// Scopes of a figure.
const (
	ScopeStore Scope = iota + 1 // the whole store
	ScopeMine                   // the viewer's own orders
)

// TodaySales is the home page's figure of the day.
type TodaySales struct {
	Scope Scope
	Day   kernel.Date
	Sales
}

// SalesToday returns today's sales of the store in Vietnam (BR-25):
// the whole store with report.store, otherwise the viewer's own orders (Q6).
func (s *Service) SalesToday(ctx context.Context, scope tenant.Scope) (TodaySales, error) {
	if scope.StoreID == uuid.Nil || !permission.Can(scope, permission.SaleCreate) {
		return TodaySales{}, tenant.ErrForbidden
	}
	out := TodaySales{Scope: ScopeStore, Day: kernel.BusinessDate(s.clock.Now())}
	f := SalesFilter{}
	f.From, f.To = out.Day.Bounds()
	if !permission.Can(scope, permission.ReportStore) {
		out.Scope, f.CreatedBy = ScopeMine, &scope.UserID
	}
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		var err error
		out.Sales, err = r.Sales.Day(ctx, scope.HouseholdID, scope.StoreID, f)
		return err
	})
	return out, err
}
