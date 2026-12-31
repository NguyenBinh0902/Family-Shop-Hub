package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/inventory/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/inventory/app"
	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
)

// Stock stores stock levels and movements.
type Stock struct{ q *sqlcgen.Queries }

// NewStock returns Stock on a transaction.
func NewStock(tx pgx.Tx) Stock { return Stock{sqlcgen.New(tx)} }

// Lock implements app.StockRepository.
func (r Stock) Lock(ctx context.Context, householdID, storeID uuid.UUID, productIDs []uuid.UUID, now time.Time) (map[uuid.UUID]*domain.StockLevel, error) {
	if err := r.q.EnsureStockLevels(ctx, sqlcgen.EnsureStockLevelsParams{
		HouseholdID: householdID, StoreID: storeID, ProductIds: productIDs, Now: now,
	}); err != nil {
		return nil, wrap("create stock levels", err)
	}
	rows, err := r.q.LockStockLevels(ctx, sqlcgen.LockStockLevelsParams{HouseholdID: householdID, StoreID: storeID, ProductIds: productIDs})
	if err != nil {
		return nil, wrap("lock stock levels", err)
	}
	levels := make(map[uuid.UUID]*domain.StockLevel, len(rows))
	for _, row := range rows {
		level := &domain.StockLevel{OnHand: kernel.Quantity(row.OnHand)}
		if row.AvgCost != nil {
			c := kernel.Money(*row.AvgCost)
			level.AvgCost = &c
		}
		levels[row.ProductID] = level
	}
	return levels, nil
}

// Save implements app.StockRepository.
func (r Stock) Save(ctx context.Context, householdID, storeID uuid.UUID, levels map[uuid.UUID]*domain.StockLevel, now time.Time) error {
	for id, level := range levels {
		var cost *int64
		if level.AvgCost != nil {
			c := int64(*level.AvgCost)
			cost = &c
		}
		n, err := r.q.UpdateStockLevel(ctx, sqlcgen.UpdateStockLevelParams{
			HouseholdID: householdID, StoreID: storeID, ProductID: id, OnHand: int64(level.OnHand), AvgCost: cost, UpdatedAt: now,
		})
		if err == nil && n != 1 {
			err = fmt.Errorf("stock level of product %s is gone", id)
		}
		if err != nil {
			return wrap("save stock level", err)
		}
	}
	return nil
}

// AddMovements implements app.StockRepository. The movements of one call
// come from one document, so they share its reference, time and author.
func (r Stock) AddMovements(ctx context.Context, householdID, storeID uuid.UUID, moves []domain.Movement) error {
	if len(moves) == 0 {
		return nil
	}
	first := moves[0]
	p := sqlcgen.InsertStockMovementsParams{
		HouseholdID: householdID, StoreID: storeID, RefType: first.RefType, RefID: first.RefID,
		OccurredAt: first.OccurredAt, CreatedBy: first.CreatedBy,
	}
	for _, m := range moves {
		if m.RefType != first.RefType || m.RefID != first.RefID || !m.OccurredAt.Equal(first.OccurredAt) || m.CreatedBy != first.CreatedBy {
			return fmt.Errorf("insert stock movements: movement %s is not from document %s", m.ID, first.RefID)
		}
		p.Ids = append(p.Ids, m.ID)
		p.ProductIds = append(p.ProductIds, m.ProductID)
		p.Types = append(p.Types, movementCode[m.Type])
		p.QuantityDeltas = append(p.QuantityDeltas, int64(m.QuantityDelta))
		p.UnitCosts = append(p.UnitCosts, int64(m.UnitCost))
		unit := uuid.Nil
		if m.SerialUnitID != nil {
			unit = *m.SerialUnitID
		}
		p.SerialUnitIds = append(p.SerialUnitIds, unit)
	}
	return wrap("insert stock movements", r.q.InsertStockMovements(ctx, p))
}

// List implements app.StockRepository.
func (r Stock) List(ctx context.Context, householdID, storeID uuid.UUID, lowOnly bool) ([]app.StockItem, error) {
	rows, err := r.q.ListStock(ctx, sqlcgen.ListStockParams{HouseholdID: householdID, StoreID: storeID, LowOnly: lowOnly})
	if err != nil {
		return nil, wrap("list stock", err)
	}
	items := make([]app.StockItem, 0, len(rows))
	for _, row := range rows {
		item := app.StockItem{
			ProductID: row.ProductID, Name: row.Name, Unit: row.Unit, CategoryID: row.CategoryID,
			Active: row.Status == "ACTIVE", OnHand: kernel.Quantity(row.OnHand),
		}
		if row.MinStock != nil {
			m := kernel.Quantity(*row.MinStock)
			item.MinStock = &m
		}
		if row.AvgCost != nil {
			c := kernel.Money(*row.AvgCost)
			item.AvgCost = &c
		}
		items = append(items, item)
	}
	return items, nil
}

// CountLow implements app.StockRepository.
func (r Stock) CountLow(ctx context.Context, householdID, storeID uuid.UUID) (int, error) {
	n, err := r.q.CountLowStock(ctx, sqlcgen.CountLowStockParams{HouseholdID: householdID, StoreID: storeID})
	return int(n), wrap("count low stock", err)
}

// OrderMoves implements app.StockRepository.
func (r Stock) OrderMoves(ctx context.Context, householdID, storeID, orderID uuid.UUID) ([]app.RestoreLine, error) {
	rows, err := r.q.ListOrderStockMoves(ctx, sqlcgen.ListOrderStockMovesParams{HouseholdID: householdID, StoreID: storeID, OrderID: orderID})
	if err != nil {
		return nil, wrap("list order stock movements", err)
	}
	out := make([]app.RestoreLine, 0, len(rows))
	for _, row := range rows {
		out = append(out, app.RestoreLine{ProductID: row.ProductID, Quantity: -kernel.Quantity(row.QuantityDelta), UnitCost: kernel.Money(row.UnitCost)})
	}
	return out, nil
}
