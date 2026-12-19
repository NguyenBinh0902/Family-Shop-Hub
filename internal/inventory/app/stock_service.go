package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/tenant"
)

// StockService is what sales uses to move stock (domain/inventory.md). It
// runs inside the caller's transaction: sales builds it from the
// repositories of that transaction (ADR-0004), so the order and the stock
// commit or roll back together. The caller has already checked who may
// sell; StockService only enforces the stock rules.
type StockService struct {
	r     Repos
	clock kernel.Clock
}

// NewStockService returns a StockService on the repositories of one
// transaction.
func NewStockService(r Repos, clock kernel.Clock) *StockService {
	return &StockService{r: r, clock: clock}
}

// ConsumeLine is one order line that takes stock out.
type ConsumeLine struct {
	ProductID uuid.UUID
	Quantity  kernel.Quantity // > 0
}

// ConsumeResult is the cost to snapshot on the order line (BR-10). When
// the product was never received with a cost, UnitCost is 0 and
// CostMissing is set (BR-28).
type ConsumeResult struct {
	UnitCost    kernel.Money
	CostMissing bool
}

// RestoreLine is one line of a cancelled sale going back to stock, with
// the cost snapshot of its order line.
type RestoreLine struct {
	ProductID uuid.UUID
	Quantity  kernel.Quantity // > 0
	UnitCost  kernel.Money    // the order line's snapshot
}

// Consume takes the lines of order orderID out of stock, one SALE movement
// per line (BR-37), and returns their costs in line order. The average
// cost does not change. Lines may repeat a product; they are taken in
// order from the same stock.
//
// If the store does not allow selling without stock and some lines lack
// stock, it changes nothing and returns BR-13 with a field error for each
// such line, giving the stock left for it (BR-13).
func (s *StockService) Consume(ctx context.Context, scope tenant.Scope, orderID uuid.UUID, lines []ConsumeLine) ([]ConsumeResult, error) {
	qty := make([]kernel.Quantity, len(lines))
	for i, l := range lines {
		qty[i] = l.Quantity
	}
	st, levels, err := s.prepare(ctx, scope, ids(lines, func(l ConsumeLine) uuid.UUID { return l.ProductID }), qty)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	results := make([]ConsumeResult, len(lines))
	moves := make([]domain.Movement, 0, len(lines))
	var short []kernel.FieldError
	for i, l := range lines {
		level := levels[l.ProductID]
		before := level.OnHand
		cost, missing, err := level.Consume(l.Quantity, st.AllowNegativeStock)
		if errors.Is(err, domain.ErrInsufficientStock) {
			short = append(short, kernel.FieldError{Field: fmt.Sprintf("lines[%d].quantity", i), Message: "Tồn còn: " + before.String()})
			continue
		}
		if err != nil {
			return nil, err
		}
		results[i] = ConsumeResult{UnitCost: cost, CostMissing: missing}
		moves = append(moves, domain.Movement{
			ID: kernel.NewID(), ProductID: l.ProductID, Type: domain.MovementSale, QuantityDelta: -l.Quantity,
			UnitCost: cost, RefType: domain.RefSalesOrder, RefID: orderID, OccurredAt: now, CreatedBy: scope.UserID,
		})
	}
	if len(short) > 0 {
		return nil, domain.ErrInsufficientStock.WithFields(short...)
	}
	if err := s.save(ctx, scope, levels, moves); err != nil {
		return nil, err
	}
	return results, nil
}

// Restore puts the lines of reversal reversalID back into stock, one
// SALE_REVERSAL movement per line at the order line's cost snapshot
// (BR-15). The average cost does not change.
func (s *StockService) Restore(ctx context.Context, scope tenant.Scope, reversalID uuid.UUID, lines []RestoreLine) error {
	qty := make([]kernel.Quantity, len(lines))
	for i, l := range lines {
		qty[i] = l.Quantity
		if l.UnitCost < 0 {
			return fmt.Errorf("inventory: restore line %d has a negative cost", i)
		}
	}
	_, levels, err := s.prepare(ctx, scope, ids(lines, func(l RestoreLine) uuid.UUID { return l.ProductID }), qty)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	moves := make([]domain.Movement, 0, len(lines))
	for _, l := range lines {
		if err := levels[l.ProductID].Restore(l.Quantity); err != nil {
			return err
		}
		moves = append(moves, domain.Movement{
			ID: kernel.NewID(), ProductID: l.ProductID, Type: domain.MovementSaleReversal, QuantityDelta: l.Quantity,
			UnitCost: l.UnitCost, RefType: domain.RefSalesReversal, RefID: reversalID, OccurredAt: now, CreatedBy: scope.UserID,
		})
	}
	return s.save(ctx, scope, levels, moves)
}

// Levels returns the stock of every QUANTITY product of the store, 0 for
// one never received, without locking it: the till shows it (M4 plan Q17).
// A store without quantity stock has none.
func (s *StockService) Levels(ctx context.Context, scope tenant.Scope) (map[uuid.UUID]kernel.Quantity, error) {
	items, err := s.r.Stock.List(ctx, scope.HouseholdID, scope.StoreID, false)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]kernel.Quantity, len(items))
	for _, it := range items {
		out[it.ProductID] = it.OnHand
	}
	return out, nil
}

// ids returns the product of each line, in line order, repeats included.
func ids[L any](lines []L, product func(L) uuid.UUID) []uuid.UUID {
	out := make([]uuid.UUID, len(lines))
	for i, l := range lines {
		out[i] = product(l)
	}
	return out
}

// prepare checks the store and the lines and locks their stock levels.
// Sales sends only QUANTITY products of the store with positive
// quantities; anything else is a programming error, not a user's mistake.
func (s *StockService) prepare(ctx context.Context, scope tenant.Scope, productIDs []uuid.UUID, qty []kernel.Quantity) (Store, map[uuid.UUID]*domain.StockLevel, error) {
	if len(productIDs) == 0 {
		return Store{}, nil, errors.New("inventory: no stock lines")
	}
	st, err := quantityStore(ctx, s.r, scope)
	if err != nil {
		return Store{}, nil, err
	}
	if st.ReadOnly != nil {
		return Store{}, nil, st.ReadOnly
	}
	products, err := s.r.Products.Products(ctx, scope.HouseholdID, scope.StoreID, productIDs)
	if err != nil {
		return Store{}, nil, err
	}
	for i, id := range productIDs {
		if p, ok := products[id]; !ok || !p.QuantityStock {
			return Store{}, nil, fmt.Errorf("inventory: line %d: product %s is not a QUANTITY product of the store", i, id)
		}
		if qty[i] <= 0 {
			return Store{}, nil, fmt.Errorf("inventory: line %d: quantity %s is not positive", i, qty[i])
		}
	}
	levels, err := s.r.Stock.Lock(ctx, scope.HouseholdID, scope.StoreID, productIDs, s.clock.Now())
	return st, levels, err
}

// save writes the movements and levels and marks the store and products
// as having stock transactions (BR-08, BR-04, BR-06).
func (s *StockService) save(ctx context.Context, scope tenant.Scope, levels map[uuid.UUID]*domain.StockLevel, moves []domain.Movement) error {
	now := s.clock.Now()
	if err := s.r.Stock.AddMovements(ctx, scope.HouseholdID, scope.StoreID, moves); err != nil {
		return err
	}
	if err := s.r.Stock.Save(ctx, scope.HouseholdID, scope.StoreID, levels, now); err != nil {
		return err
	}
	if err := s.r.Stores.MarkCostingLocked(ctx, scope.HouseholdID, scope.StoreID, now); err != nil {
		return err
	}
	if err := s.r.Stores.MarkHasTransactions(ctx, scope.HouseholdID, scope.StoreID); err != nil {
		return err
	}
	productIDs := make([]uuid.UUID, 0, len(levels))
	for id := range levels {
		productIDs = append(productIDs, id)
	}
	return s.r.Products.MarkHaveTransactions(ctx, scope.HouseholdID, scope.StoreID, productIDs)
}
