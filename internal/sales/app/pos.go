package app

import (
	"context"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
	"familyshop-hub/internal/sales/domain"
)

// PosItem is a product on the till, with its stock when it keeps count.
type PosItem struct {
	MenuProduct
	OnHand *kernel.Quantity // counted stock, or units in stock (M6); nil for NONE
}

// PosCatalog is everything the till loads at once (M4 plan Q17). It has no
// costs.
type PosCatalog struct {
	Categories         []MenuCategory
	Products           []PosItem
	Accounts           []PaymentAccount
	AllowNegativeStock bool
	// MaxDiscountPercent is how much the viewer may discount (Q8).
	MaxDiscountPercent int
}

// PosCatalog returns what the till needs to take orders (UC-16).
func (s *Service) PosCatalog(ctx context.Context, scope tenant.Scope) (PosCatalog, error) {
	if err := require(scope, permission.SaleCreate); err != nil {
		return PosCatalog{}, err
	}
	var out PosCatalog
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		st, err := posStore(ctx, r, scope)
		if err != nil {
			return err
		}
		menu, err := r.Products.Menu(ctx, scope.HouseholdID, scope.StoreID)
		if err != nil {
			return err
		}
		levels, err := r.Stock.Levels(ctx, scope)
		if err != nil {
			return err
		}
		accounts, err := r.Stores.PaymentAccounts(ctx, scope.HouseholdID, scope.StoreID)
		if err != nil {
			return err
		}
		out = PosCatalog{
			Categories: menu.Categories, Products: make([]PosItem, 0, len(menu.Products)), Accounts: accounts,
			AllowNegativeStock: st.AllowNegativeStock, MaxDiscountPercent: int(discountLimit(scope, st)),
		}
		for _, p := range menu.Products {
			item := PosItem{MenuProduct: p}
			if p.Tracking == domain.TrackingQuantity || p.Tracking == domain.TrackingSerial {
				q := levels[p.ID] // never received: 0
				item.OnHand = &q
			}
			out.Products = append(out.Products, item)
		}
		return nil
	})
	return out, err
}
