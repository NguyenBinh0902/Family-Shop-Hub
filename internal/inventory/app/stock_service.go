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

// ConsumeLine is one order line that takes stock out, or an ingredient
// one of its servings takes (UC-11).
type ConsumeLine struct {
	ProductID uuid.UUID
	Quantity  kernel.Quantity // > 0
	// Ingredient makes it a RECIPE_CONSUMPTION movement instead of a SALE
	// (BR-14).
	Ingredient bool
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
	st, products, levels, err := s.prepare(ctx, scope, ids(lines, func(l ConsumeLine) uuid.UUID { return l.ProductID }), qty)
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
			msg := "Tồn còn: " + before.String()
			if l.Ingredient {
				msg = fmt.Sprintf("Thiếu nguyên liệu %s, tồn còn: %s %s", products[l.ProductID].Name, before, products[l.ProductID].Unit)
			}
			short = append(short, kernel.FieldError{Field: fmt.Sprintf("lines[%d].quantity", i), Message: msg})
			continue
		}
		if err != nil {
			return nil, err
		}
		results[i] = ConsumeResult{UnitCost: cost, CostMissing: missing}
		kind := domain.MovementSale
		if l.Ingredient {
			kind = domain.MovementRecipeConsumption
		}
		moves = append(moves, domain.Movement{
			ID: kernel.NewID(), ProductID: l.ProductID, Type: kind, QuantityDelta: -l.Quantity,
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
	_, _, levels, err := s.prepare(ctx, scope, ids(lines, func(l RestoreLine) uuid.UUID { return l.ProductID }), qty)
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

// RestoreOrder puts back what cancelled order orderID took as counted stock
// and as ingredients (UC-20, M7 plan Q9): one SALE_REVERSAL movement of
// reversal reversalID for each of its movements, at that movement's cost.
// An order that took none changes nothing.
func (s *StockService) RestoreOrder(ctx context.Context, scope tenant.Scope, orderID, reversalID uuid.UUID) error {
	lines, err := s.r.Stock.OrderMoves(ctx, scope.HouseholdID, scope.StoreID, orderID)
	if err != nil || len(lines) == 0 {
		return err
	}
	return s.Restore(ctx, scope, reversalID, lines)
}

// Levels returns the stock of every QUANTITY product of the store, 0 for
// one never received, and the units in stock of every serial product that
// has any, without locking: the till shows it (M4 plan Q17, M6 plan Q3).
// A store without quantity stock has no quantity levels.
func (s *StockService) Levels(ctx context.Context, scope tenant.Scope) (map[uuid.UUID]kernel.Quantity, error) {
	items, err := s.r.Stock.List(ctx, scope.HouseholdID, scope.StoreID, false)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]kernel.Quantity, len(items))
	for _, it := range items {
		out[it.ProductID] = it.OnHand
	}
	counts, err := s.r.Serials.Counts(ctx, scope.HouseholdID, scope.StoreID)
	if err != nil {
		return nil, err
	}
	for id, c := range counts {
		out[id] = kernel.QuantityOf(int64(c.InStock))
	}
	return out, nil
}

// AverageCosts returns the average cost of the store's QUANTITY products
// among ids that have one (BR-10); one never received with a cost is
// absent (BR-28). The catalog prices recipes with it (UC-11).
func (s *StockService) AverageCosts(ctx context.Context, scope tenant.Scope, ids []uuid.UUID) (map[uuid.UUID]kernel.Money, error) {
	items, err := s.r.Stock.List(ctx, scope.HouseholdID, scope.StoreID, false)
	if err != nil {
		return nil, err
	}
	want := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	out := map[uuid.UUID]kernel.Money{}
	for _, it := range items {
		if want[it.ProductID] && it.AvgCost != nil {
			out[it.ProductID] = *it.AvgCost
		}
	}
	return out, nil
}

// SerialLine is a unit an order sells: its order line, product, and the
// deposit the order takes off for it, if any (UC-18, UC-19).
type SerialLine struct {
	LineNo    int
	ProductID uuid.UUID
	UnitID    uuid.UUID
	DepositID *uuid.UUID
}

// TakenSerial is what a unit gives its order line (BR-09, BR-10).
type TakenSerial struct {
	Serial   kernel.Serial
	UnitCost kernel.Money
}

// TakeSerials locks the units of an order in id order, so two sales of one
// phone queue, and checks each can be sold: a unit of this store and of the
// line's product, in stock, or held by the deposit the line takes off. Any
// other is BR-11 on its line (lines[LineNo-1].serialUnitId) and nothing
// changes. It returns each line's serial and cost; SellSerials, after the
// order is written, marks them sold. The caller has checked the store
// takes sales (BR-05); only a store with serial stock has serial products.
func (s *StockService) TakeSerials(ctx context.Context, scope tenant.Scope, lines []SerialLine) (map[int]TakenSerial, error) {
	ids := make([]uuid.UUID, len(lines))
	for i, l := range lines {
		ids[i] = l.UnitID
	}
	units, err := s.r.Serials.Lock(ctx, scope.HouseholdID, scope.StoreID, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[int]TakenSerial, len(lines))
	var fields []kernel.FieldError
	for _, l := range lines {
		field := fmt.Sprintf("lines[%d].serialUnitId", l.LineNo-1)
		u, ok := units[l.UnitID]
		switch {
		case !ok || u.State().ProductID != l.ProductID:
			fields = append(fields, kernel.FieldError{Field: field, Message: "Không tìm thấy máy này ở cửa hàng"})
		case u.CanSell(l.DepositID) != nil:
			fields = append(fields, kernel.FieldError{Field: field, Message: "Máy " + u.State().Serial.String() + " đã bán hoặc đang giữ cọc"})
		default:
			out[l.LineNo] = TakenSerial{Serial: u.State().Serial, UnitCost: u.State().UnitCost}
		}
	}
	if fields != nil {
		return nil, domain.ErrSerialUnavailable.WithFields(fields...)
	}
	return out, nil
}

// SoldSerial is a unit marked sold on its order line.
type SoldSerial struct {
	SerialLine
	WarrantyUntil *kernel.Date // BR-12; nil without warranty
}

// SellSerials marks the units sold on order orderID, after TakeSerials and
// the order's insert in the same transaction, with one SALE movement of −1
// each at the unit's cost (BR-37).
func (s *StockService) SellSerials(ctx context.Context, scope tenant.Scope, orderID uuid.UUID, sold []SoldSerial) error {
	ids := make([]uuid.UUID, len(sold))
	for i, l := range sold {
		ids[i] = l.UnitID
	}
	units, err := s.r.Serials.Lock(ctx, scope.HouseholdID, scope.StoreID, ids)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	moves := make([]domain.Movement, 0, len(sold))
	productIDs := make([]uuid.UUID, 0, len(sold))
	for _, l := range sold {
		u, ok := units[l.UnitID]
		if !ok {
			return fmt.Errorf("inventory: sell unit %s: not found", l.UnitID)
		}
		if err := u.Sell(orderID, l.LineNo, now, l.WarrantyUntil, l.DepositID); err != nil {
			return err
		}
		if err := s.r.Serials.Update(ctx, u); err != nil {
			return err
		}
		us := u.State()
		moves = append(moves, domain.Movement{
			ID: kernel.NewID(), ProductID: us.ProductID, Type: domain.MovementSale, QuantityDelta: -kernel.QuantityOf(1),
			UnitCost: us.UnitCost, RefType: domain.RefSalesOrder, RefID: orderID, OccurredAt: now, CreatedBy: scope.UserID,
			SerialUnitID: &us.ID,
		})
		productIDs = append(productIDs, us.ProductID)
	}
	return s.saveSerialMoves(ctx, scope, moves, productIDs)
}

// UnsoldSerial is a unit of a cancelled order going back.
type UnsoldSerial struct {
	UnitID    uuid.UUID
	UnitCost  kernel.Money // the order line's snapshot
	DepositID *uuid.UUID   // the deposit the order had taken off for it
}

// UnsellSerials puts the units of cancelled order orderID back (UC-20): in
// stock, or held again by the deposit the order took off, with one
// SALE_REVERSAL movement of +1 each at the line's cost (BR-15, BR-37).
func (s *StockService) UnsellSerials(ctx context.Context, scope tenant.Scope, orderID, reversalID uuid.UUID, lines []UnsoldSerial) error {
	ids := make([]uuid.UUID, len(lines))
	for i, l := range lines {
		ids[i] = l.UnitID
	}
	units, err := s.r.Serials.Lock(ctx, scope.HouseholdID, scope.StoreID, ids)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	moves := make([]domain.Movement, 0, len(lines))
	productIDs := make([]uuid.UUID, 0, len(lines))
	for _, l := range lines {
		u, ok := units[l.UnitID]
		if !ok {
			return fmt.Errorf("inventory: unsell unit %s: not found", l.UnitID)
		}
		if err := u.Unsell(orderID, l.DepositID); err != nil {
			return err
		}
		if err := s.r.Serials.Update(ctx, u); err != nil {
			return err
		}
		us := u.State()
		moves = append(moves, domain.Movement{
			ID: kernel.NewID(), ProductID: us.ProductID, Type: domain.MovementSaleReversal, QuantityDelta: kernel.QuantityOf(1),
			UnitCost: l.UnitCost, RefType: domain.RefSalesReversal, RefID: reversalID, OccurredAt: now, CreatedBy: scope.UserID,
			SerialUnitID: &us.ID,
		})
		productIDs = append(productIDs, us.ProductID)
	}
	return s.saveSerialMoves(ctx, scope, moves, productIDs)
}

// saveSerialMoves writes the movements of serial units and marks the store
// and products as having stock transactions (BR-08, BR-04, BR-06).
func (s *StockService) saveSerialMoves(ctx context.Context, scope tenant.Scope, moves []domain.Movement, productIDs []uuid.UUID) error {
	now := s.clock.Now()
	if err := s.r.Stock.AddMovements(ctx, scope.HouseholdID, scope.StoreID, moves); err != nil {
		return err
	}
	if err := s.r.Stores.MarkCostingLocked(ctx, scope.HouseholdID, scope.StoreID, now); err != nil {
		return err
	}
	if err := s.r.Stores.MarkHasTransactions(ctx, scope.HouseholdID, scope.StoreID); err != nil {
		return err
	}
	return s.r.Products.MarkHaveTransactions(ctx, scope.HouseholdID, scope.StoreID, productIDs)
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
func (s *StockService) prepare(ctx context.Context, scope tenant.Scope, productIDs []uuid.UUID, qty []kernel.Quantity) (Store, map[uuid.UUID]Product, map[uuid.UUID]*domain.StockLevel, error) {
	if len(productIDs) == 0 {
		return Store{}, nil, nil, errors.New("inventory: no stock lines")
	}
	st, err := quantityStore(ctx, s.r, scope)
	if err != nil {
		return Store{}, nil, nil, err
	}
	if st.ReadOnly != nil {
		return Store{}, nil, nil, st.ReadOnly
	}
	products, err := s.r.Products.Products(ctx, scope.HouseholdID, scope.StoreID, productIDs)
	if err != nil {
		return Store{}, nil, nil, err
	}
	for i, id := range productIDs {
		if p, ok := products[id]; !ok || !p.QuantityStock {
			return Store{}, nil, nil, fmt.Errorf("inventory: line %d: product %s is not a QUANTITY product of the store", i, id)
		}
		if qty[i] <= 0 {
			return Store{}, nil, nil, fmt.Errorf("inventory: line %d: quantity %s is not positive", i, qty[i])
		}
	}
	levels, err := s.r.Stock.Lock(ctx, scope.HouseholdID, scope.StoreID, productIDs, s.clock.Now())
	return st, products, levels, err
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

// HeldUnit is what a deposit needs of the unit it would hold.
type HeldUnit struct {
	ProductID uuid.UUID
	Serial    kernel.Serial
	Status    domain.SerialStatus
}

// SerialUnit locks a unit of the store until the transaction ends and
// returns it, or ErrNotFound. A deposit locks its unit before checking its
// own id again, so a resend waits for the first and finds it (UC-19).
func (s *StockService) SerialUnit(ctx context.Context, scope tenant.Scope, unitID uuid.UUID) (HeldUnit, error) {
	units, err := s.r.Serials.Lock(ctx, scope.HouseholdID, scope.StoreID, []uuid.UUID{unitID})
	if err != nil {
		return HeldUnit{}, err
	}
	u, ok := units[unitID]
	if !ok {
		return HeldUnit{}, ErrNotFound
	}
	st := u.State()
	return HeldUnit{ProductID: st.ProductID, Serial: st.Serial, Status: st.Status}, nil
}

// ReserveSerial holds a unit in stock for a deposit (UC-19); a unit not in
// stock is BR-11. It changes no stock, so it writes no movement (M6 Q8).
func (s *StockService) ReserveSerial(ctx context.Context, scope tenant.Scope, unitID, depositID uuid.UUID) error {
	return s.changeUnit(ctx, scope, unitID, func(u *domain.SerialUnit) error { return u.Reserve(depositID) })
}

// ReleaseSerial lets a unit held by a cancelled deposit go back to stock.
func (s *StockService) ReleaseSerial(ctx context.Context, scope tenant.Scope, unitID, depositID uuid.UUID) error {
	return s.changeUnit(ctx, scope, unitID, func(u *domain.SerialUnit) error { return u.Release(depositID) })
}

func (s *StockService) changeUnit(ctx context.Context, scope tenant.Scope, unitID uuid.UUID, change func(*domain.SerialUnit) error) error {
	units, err := s.r.Serials.Lock(ctx, scope.HouseholdID, scope.StoreID, []uuid.UUID{unitID})
	if err != nil {
		return err
	}
	u, ok := units[unitID]
	if !ok {
		return ErrNotFound
	}
	if err := change(&u); err != nil {
		return err
	}
	return s.r.Serials.Update(ctx, u)
}
