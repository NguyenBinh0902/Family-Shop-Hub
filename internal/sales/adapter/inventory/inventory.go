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

func inventoryLine(l app.SerialLine) inventoryapp.SerialLine {
	return inventoryapp.SerialLine{LineNo: l.LineNo, ProductID: l.ProductID, UnitID: l.UnitID, DepositID: l.DepositID}
}

// TakeSerials implements app.Stock. Inventory names the order's own lines
// in its BR-11 fields, so they pass through.
func (s Stock) TakeSerials(ctx context.Context, scope tenant.Scope, lines []app.SerialLine) (map[int]domain.SerialCost, error) {
	in := make([]inventoryapp.SerialLine, len(lines))
	for i, l := range lines {
		in[i] = inventoryLine(l)
	}
	taken, err := s.stock.TakeSerials(ctx, scope, in)
	if err != nil {
		return nil, err
	}
	out := make(map[int]domain.SerialCost, len(taken))
	for no, t := range taken {
		out[no] = domain.SerialCost{Serial: t.Serial, UnitCost: t.UnitCost}
	}
	return out, nil
}

// SellSerials implements app.Stock.
func (s Stock) SellSerials(ctx context.Context, scope tenant.Scope, orderID uuid.UUID, lines []app.SoldSerial) error {
	in := make([]inventoryapp.SoldSerial, len(lines))
	for i, l := range lines {
		in[i] = inventoryapp.SoldSerial{SerialLine: inventoryLine(l.SerialLine), WarrantyUntil: l.WarrantyUntil}
	}
	return s.stock.SellSerials(ctx, scope, orderID, in)
}

// UnsellSerials implements app.Stock.
func (s Stock) UnsellSerials(ctx context.Context, scope tenant.Scope, orderID, reversalID uuid.UUID, lines []app.UnsoldSerial) error {
	in := make([]inventoryapp.UnsoldSerial, len(lines))
	for i, l := range lines {
		in[i] = inventoryapp.UnsoldSerial{UnitID: l.UnitID, UnitCost: l.UnitCost, DepositID: l.DepositID}
	}
	return s.stock.UnsellSerials(ctx, scope, orderID, reversalID, in)
}

// SerialUnit implements app.Stock.
func (s Stock) SerialUnit(ctx context.Context, scope tenant.Scope, unitID uuid.UUID) (app.HeldUnit, error) {
	u, err := s.stock.SerialUnit(ctx, scope, unitID)
	if errors.Is(err, inventoryapp.ErrNotFound) {
		return app.HeldUnit{}, fmt.Errorf("serial unit %s: %w", unitID, app.ErrNotFound)
	}
	if err != nil {
		return app.HeldUnit{}, err
	}
	return app.HeldUnit{ProductID: u.ProductID, Serial: u.Serial}, nil
}

// ReserveSerial implements app.Stock.
func (s Stock) ReserveSerial(ctx context.Context, scope tenant.Scope, unitID, depositID uuid.UUID) error {
	return s.stock.ReserveSerial(ctx, scope, unitID, depositID)
}

// ReleaseSerial implements app.Stock.
func (s Stock) ReleaseSerial(ctx context.Context, scope tenant.Scope, unitID, depositID uuid.UUID) error {
	return s.stock.ReleaseSerial(ctx, scope, unitID, depositID)
}
