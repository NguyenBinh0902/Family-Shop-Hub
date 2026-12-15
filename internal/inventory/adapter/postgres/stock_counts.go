package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/inventory/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/inventory/app"
	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
)

// StockCounts stores stock counts.
type StockCounts struct{ q *sqlcgen.Queries }

// NewStockCounts returns StockCounts on a transaction.
func NewStockCounts(tx pgx.Tx) StockCounts { return StockCounts{sqlcgen.New(tx)} }

// Create implements app.StockCountRepository.
func (r StockCounts) Create(ctx context.Context, c domain.StockCount) error {
	s := c.State()
	if err := r.q.InsertStockCount(ctx, sqlcgen.InsertStockCountParams{
		ID: s.ID, HouseholdID: s.HouseholdID, StoreID: s.StoreID, CountedAt: s.CountedAt, CreatedBy: s.CreatedBy, Reason: s.Reason,
	}); err != nil {
		return wrap("insert stock count", err)
	}
	p := sqlcgen.InsertStockCountLinesParams{HouseholdID: s.HouseholdID, StoreID: s.StoreID, CountID: s.ID}
	for _, l := range s.Lines {
		p.ProductIds = append(p.ProductIds, l.ProductID)
		p.SystemQtys = append(p.SystemQtys, int64(l.SystemQty))
		p.CountedQtys = append(p.CountedQtys, int64(l.CountedQty))
		p.Deltas = append(p.Deltas, int64(l.Delta))
	}
	return wrap("insert stock count lines", r.q.InsertStockCountLines(ctx, p))
}

func countView(c sqlcgen.StockCount) app.StockCountView {
	return app.StockCountView{CountState: domain.CountState{
		ID: c.ID, HouseholdID: c.HouseholdID, StoreID: c.StoreID, CountedAt: c.CountedAt, CreatedBy: c.CreatedBy, Reason: c.Reason,
	}}
}

// Get implements app.StockCountRepository. Lines come by product name.
func (r StockCounts) Get(ctx context.Context, householdID, storeID, id uuid.UUID) (app.StockCountView, error) {
	row, err := r.q.GetStockCount(ctx, sqlcgen.GetStockCountParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	if err != nil {
		return app.StockCountView{}, wrap("get stock count", err)
	}
	view := countView(row)
	lines, err := r.q.ListStockCountLines(ctx, sqlcgen.ListStockCountLinesParams{HouseholdID: householdID, StoreID: storeID, CountID: id})
	if err != nil {
		return app.StockCountView{}, wrap("list stock count lines", err)
	}
	for _, l := range lines {
		view.Lines = append(view.Lines, domain.CountLine{
			ProductID: l.ProductID, SystemQty: kernel.Quantity(l.SystemQty), CountedQty: kernel.Quantity(l.CountedQty), Delta: kernel.Quantity(l.Delta),
		})
		view.Products = append(view.Products, app.LineProduct{Name: l.ProductName, Unit: l.Unit})
	}
	return view, nil
}

// List implements app.StockCountRepository.
func (r StockCounts) List(ctx context.Context, householdID, storeID uuid.UUID, before *uuid.UUID, limit int) ([]app.StockCountView, error) {
	rows, err := r.q.ListStockCounts(ctx, sqlcgen.ListStockCountsParams{
		HouseholdID: householdID, StoreID: storeID, Before: before,
		RowLimit: int32(limit), //nolint:gosec // the use case caps it at 101
	})
	if err != nil {
		return nil, wrap("list stock counts", err)
	}
	out := make([]app.StockCountView, 0, len(rows))
	for _, row := range rows {
		out = append(out, countView(row))
	}
	return out, nil
}
