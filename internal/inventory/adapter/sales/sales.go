// Package sales implements inventory's Sales port with sales' SaleInfo, on
// the caller's transaction (ADR-0004).
package sales

import (
	"context"

	"github.com/google/uuid"

	"familyshop-hub/internal/inventory/app"
	salesapp "familyshop-hub/internal/sales/app"
)

// Sales adapts sales' SaleInfo.
type Sales struct{ info salesapp.SaleInfo }

// New returns a Sales.
func New(info salesapp.SaleInfo) Sales { return Sales{info} }

// Orders implements app.Sales.
func (s Sales) Orders(ctx context.Context, householdID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]app.SoldOrder, error) {
	labels, err := s.info.Orders(ctx, householdID, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]app.SoldOrder, len(labels))
	for id, l := range labels {
		out[id] = app.SoldOrder{Number: l.Number, CustomerName: l.CustomerName, CustomerPhone: l.CustomerPhone}
	}
	return out, nil
}

// Holds implements app.Sales.
func (s Sales) Holds(ctx context.Context, householdID uuid.UUID, unitIDs []uuid.UUID) (map[uuid.UUID]app.Hold, error) {
	holds, err := s.info.Holds(ctx, householdID, unitIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]app.Hold, len(holds))
	for id, h := range holds {
		out[id] = app.Hold{DepositID: h.DepositID, Amount: h.Amount, CustomerName: h.CustomerName, CustomerPhone: h.CustomerPhone}
	}
	return out, nil
}
