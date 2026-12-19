package app

import (
	"context"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
	"familyshop-hub/internal/sales/domain"
)

// OrderQuery is what a list of orders is asked for (Q16).
type OrderQuery struct {
	Day    *kernel.Date // nil: today's business date
	Status *domain.Status
	Cursor *uuid.UUID
	Limit  int
}

// Orders lists one business day's orders, newest first (Q16). Staff see
// only the orders they made (Q2).
func (s *Service) Orders(ctx context.Context, scope tenant.Scope, q OrderQuery) (Page[OrderView], error) {
	if err := require(scope, permission.SaleCreate); err != nil {
		return Page[OrderView]{}, err
	}
	limit, err := pageLimit(q.Limit)
	if err != nil {
		return Page[OrderView]{}, err
	}
	f := OrderFilter{Day: kernel.BusinessDate(s.clock.Now()), Status: q.Status, Before: q.Cursor, Limit: limit + 1}
	if q.Day != nil {
		f.Day = *q.Day
	}
	if !seesAllOrders(scope) {
		f.CreatedBy = &scope.UserID
	}
	var items []OrderView
	err = s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := posStore(ctx, r, scope); err != nil {
			return err
		}
		var err error
		items, err = r.Orders.List(ctx, scope.HouseholdID, scope.StoreID, f)
		return err
	})
	if err != nil {
		return Page[OrderView]{}, err
	}
	return cutPage(items, limit, func(v OrderView) uuid.UUID { return v.ID }), nil
}
