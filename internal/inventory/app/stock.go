package app

import (
	"context"

	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
)

// ListStock returns the stock of the store's QUANTITY products by name;
// lowOnly keeps those running low (UC-15). The average cost is left out for
// users without cost.view (Q13). A suspended store can still be viewed.
func (s *Service) ListStock(ctx context.Context, scope tenant.Scope, lowOnly bool) ([]StockItem, error) {
	if err := require(scope, permission.StockView); err != nil {
		return nil, err
	}
	var items []StockItem
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := quantityStore(ctx, r, scope); err != nil {
			return err
		}
		var err error
		items, err = r.Stock.List(ctx, scope.HouseholdID, scope.StoreID, lowOnly)
		return err
	})
	if err != nil {
		return nil, err
	}
	if !permission.Can(scope, permission.CostView) {
		for i := range items {
			items[i].AvgCost = nil
		}
	}
	return items, nil
}

// LowStockSummary counts the products running low, for the store's home
// page (UC-15). It counts what ListStock(lowOnly = true) lists.
func (s *Service) LowStockSummary(ctx context.Context, scope tenant.Scope) (int, error) {
	if err := require(scope, permission.StockView); err != nil {
		return 0, err
	}
	var n int
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := quantityStore(ctx, r, scope); err != nil {
			return err
		}
		var err error
		n, err = r.Stock.CountLow(ctx, scope.HouseholdID, scope.StoreID)
		return err
	})
	return n, err
}
