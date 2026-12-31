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

// Consume implements app.Stock: the lines and the ingredients go to
// inventory in one call, so all their stock levels are locked together, in
// id order.
func (s Stock) Consume(ctx context.Context, scope tenant.Scope, orderID uuid.UUID, lines []app.StockLine, needs []domain.IngredientNeed) (app.StockCosts, error) {
	in := make([]inventoryapp.ConsumeLine, 0, len(lines)+len(needs))
	lineOf := make([]int, 0, len(lines)+len(needs)) // the order line of each of in
	for _, l := range lines {
		in = append(in, inventoryapp.ConsumeLine{ProductID: l.ProductID, Quantity: l.Quantity})
		lineOf = append(lineOf, l.LineNo)
	}
	for _, n := range needs {
		in = append(in, inventoryapp.ConsumeLine{ProductID: n.ProductID, Quantity: n.Quantity, Ingredient: true})
		lineOf = append(lineOf, n.LineNo)
	}
	results, err := s.stock.Consume(ctx, scope, orderID, in)
	if err != nil {
		return app.StockCosts{}, orderFields(err, lineOf)
	}
	out := app.StockCosts{Lines: make(map[int]domain.LineCost, len(lines)), Ingredients: make([]domain.LineCost, 0, len(needs))}
	for i, r := range results {
		c := domain.LineCost{UnitCost: r.UnitCost, Missing: r.CostMissing}
		if i < len(lines) {
			out.Lines[lines[i].LineNo] = c
		} else {
			out.Ingredients = append(out.Ingredients, c)
		}
	}
	return out, nil
}

// orderFields renames BR-13's field errors from inventory's lines, which
// are the order's QUANTITY lines and then its ingredients, to the order's
// own lines, so the till marks the right one. Two ingredients of one line
// short both name it.
func orderFields(err error, lineOf []int) error {
	var e *kernel.Error
	if !errors.Is(err, inventorydomain.ErrInsufficientStock) || !errors.As(err, &e) {
		return err
	}
	fields := make([]kernel.FieldError, len(e.Fields))
	for i, f := range e.Fields {
		var n int
		if _, scanErr := fmt.Sscanf(f.Field, "lines[%d].quantity", &n); scanErr != nil || n < 0 || n >= len(lineOf) {
			return fmt.Errorf("inventory field %q: %w", f.Field, err)
		}
		fields[i] = kernel.FieldError{Field: fmt.Sprintf("lines[%d].quantity", lineOf[n]-1), Message: f.Message}
	}
	c := *e
	c.Fields = fields
	return &c
}

// RestoreOrder implements app.Stock.
func (s Stock) RestoreOrder(ctx context.Context, scope tenant.Scope, orderID, reversalID uuid.UUID) error {
	return s.stock.RestoreOrder(ctx, scope, orderID, reversalID)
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
