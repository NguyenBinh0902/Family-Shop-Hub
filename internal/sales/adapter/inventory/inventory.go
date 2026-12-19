// Package inventory implements sales' Stock port with inventory's
// StockService, built on the caller's transaction (ADR-0004).
package inventory

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	inventoryapp "familyshop-hub/internal/inventory/app"
	inventorydomain "familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/tenant"
	"familyshop-hub/internal/sales/app"
	"familyshop-hub/internal/sales/domain"
)

// Stock adapts inventory's StockService.
type Stock struct{ stock *inventoryapp.StockService }

// New returns a Stock.
func New(stock *inventoryapp.StockService) Stock { return Stock{stock} }

// Consume implements app.Stock.
func (s Stock) Consume(ctx context.Context, scope tenant.Scope, orderID uuid.UUID, lines []app.StockLine) (map[int]domain.LineCost, error) {
	in := make([]inventoryapp.ConsumeLine, len(lines))
	for i, l := range lines {
		in[i] = inventoryapp.ConsumeLine{ProductID: l.ProductID, Quantity: l.Quantity}
	}
	results, err := s.stock.Consume(ctx, scope, orderID, in)
	if err != nil {
		return nil, orderFields(err, lines)
	}
	out := make(map[int]domain.LineCost, len(results))
	for i, r := range results {
		out[lines[i].LineNo] = domain.LineCost{UnitCost: r.UnitCost, Missing: r.CostMissing}
	}
	return out, nil
}

// orderFields renames BR-13's field errors from inventory's lines, which
// are only the order's QUANTITY lines, to the order's own lines, so the
// till marks the right one.
func orderFields(err error, lines []app.StockLine) error {
	var e *kernel.Error
	if !errors.Is(err, inventorydomain.ErrInsufficientStock) || !errors.As(err, &e) {
		return err
	}
	fields := make([]kernel.FieldError, len(e.Fields))
	for i, f := range e.Fields {
		var n int
		if _, scanErr := fmt.Sscanf(f.Field, "lines[%d].quantity", &n); scanErr != nil || n < 0 || n >= len(lines) {
			return fmt.Errorf("inventory field %q: %w", f.Field, err)
		}
		fields[i] = kernel.FieldError{Field: fmt.Sprintf("lines[%d].quantity", lines[n].LineNo-1), Message: f.Message}
	}
	c := *e
	c.Fields = fields
	return &c
}

// Restore implements app.Stock.
func (s Stock) Restore(ctx context.Context, scope tenant.Scope, reversalID uuid.UUID, lines []app.RestoreLine) error {
	in := make([]inventoryapp.RestoreLine, len(lines))
	for i, l := range lines {
		in[i] = inventoryapp.RestoreLine{ProductID: l.ProductID, Quantity: l.Quantity, UnitCost: l.UnitCost}
	}
	return s.stock.Restore(ctx, scope, reversalID, in)
}

// Levels implements app.Stock.
func (s Stock) Levels(ctx context.Context, scope tenant.Scope) (map[uuid.UUID]kernel.Quantity, error) {
	return s.stock.Levels(ctx, scope)
}
