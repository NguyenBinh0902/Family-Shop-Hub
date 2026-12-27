package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
)

// ProductAttributes returns the dynamic product fields of the store's type,
// from which the product form is built (UC-09).
func (s *Service) ProductAttributes(ctx context.Context, scope tenant.Scope) ([]domain.AttributeDef, error) {
	var st Store
	err := s.inStore(ctx, scope, func(ctx context.Context, r Repos) error {
		var err error
		st, err = r.Stores.Store(ctx, scope.HouseholdID, scope.StoreID)
		return err
	})
	return st.Rules.Attributes, err
}

// Products lists the store's products. Any member may read them; products
// carry no cost, so staff see nothing they should not (UC-09).
func (s *Service) Products(ctx context.Context, scope tenant.Scope, f ProductFilter) ([]domain.ProductState, error) {
	var out []domain.ProductState
	err := s.inStore(ctx, scope, func(ctx context.Context, r Repos) error {
		products, err := r.Products.List(ctx, scope.HouseholdID, scope.StoreID, f)
		for _, p := range products {
			out = append(out, p.State())
		}
		return err
	})
	return out, err
}

// Product returns one product of the store.
func (s *Service) Product(ctx context.Context, scope tenant.Scope, id uuid.UUID) (domain.ProductState, error) {
	var p domain.Product
	err := s.inStore(ctx, scope, func(ctx context.Context, r Repos) error {
		var err error
		p, err = r.Products.Get(ctx, scope.HouseholdID, scope.StoreID, id)
		return notFound(err, domain.ErrProductNotFound)
	})
	return p.State(), err
}

// CreateProduct creates a product (UC-09). Its stock tracking kind must be
// allowed by the store's capabilities (BR-07).
func (s *Service) CreateProduct(ctx context.Context, scope tenant.Scope, tracking domain.StockTracking, in domain.ProductInput) (domain.ProductState, error) {
	if err := require(scope, permission.CatalogManage); err != nil {
		return domain.ProductState{}, err
	}
	var p domain.Product
	err := s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		st, err := writableStore(ctx, r, scope)
		if err != nil {
			return err
		}
		p, err = domain.NewProduct(kernel.NewID(), scope.HouseholdID, scope.StoreID, tracking, in, st.Rules, s.clock.Now())
		if err != nil {
			return err
		}
		return r.Products.Create(ctx, p)
	})
	return p.State(), err
}

// UpdateProduct replaces the editable fields of a product (UC-09). The
// request names the stock tracking kind too, so that an attempt to change
// it is refused with BR-07 instead of being silently ignored. A new sell
// price is logged with the old one (BR-26); orders already made keep theirs.
func (s *Service) UpdateProduct(ctx context.Context, scope tenant.Scope, id uuid.UUID, tracking domain.StockTracking, in domain.ProductInput) (domain.ProductState, error) {
	if err := require(scope, permission.CatalogManage); err != nil {
		return domain.ProductState{}, err
	}
	var p domain.Product
	err := s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		st, err := writableStore(ctx, r, scope)
		if err != nil {
			return err
		}
		p, err = r.Products.GetForUpdate(ctx, scope.HouseholdID, scope.StoreID, id)
		if err != nil {
			return notFound(err, domain.ErrProductNotFound)
		}
		if err := p.CheckStockTracking(tracking); err != nil {
			return err
		}
		edit, err := p.Update(in, st.Rules, s.clock.Now())
		if err != nil || !edit.Changed {
			return err
		}
		if err := r.Products.Update(ctx, p); err != nil {
			return err
		}
		if edit.PriceChanged() {
			if err := r.Audit.Record(ctx, audit.Entry{
				HouseholdID: scope.HouseholdID, StoreID: scope.StoreID, ActorID: scope.UserID,
				Action: "product.price_changed", TargetType: "product", TargetID: id,
				Before: map[string]any{"sellPrice": edit.PriceBefore},
				After:  map[string]any{"sellPrice": edit.PriceAfter},
			}); err != nil {
				return err
			}
		}
		if !edit.WarrantyChanged() {
			return nil
		}
		// M6 plan Q14: units sold keep their warranty (BR-12).
		return r.Audit.Record(ctx, audit.Entry{
			HouseholdID: scope.HouseholdID, StoreID: scope.StoreID, ActorID: scope.UserID,
			Action: "product.warranty_changed", TargetType: "product", TargetID: id,
			Before: map[string]any{"warrantyMonths": edit.WarrantyBefore},
			After:  map[string]any{"warrantyMonths": edit.WarrantyAfter},
		})
	})
	return p.State(), err
}

// DiscontinueProduct takes a product off sale (UC-09).
func (s *Service) DiscontinueProduct(ctx context.Context, scope tenant.Scope, id uuid.UUID) (domain.ProductState, error) {
	return s.changeStatus(ctx, scope, id, (*domain.Product).Discontinue)
}

// ReactivateProduct puts a product back on sale ("Bán lại"); a product on
// sale with the same name makes it fail on the name field.
func (s *Service) ReactivateProduct(ctx context.Context, scope tenant.Scope, id uuid.UUID) (domain.ProductState, error) {
	return s.changeStatus(ctx, scope, id, (*domain.Product).Reactivate)
}

// changeStatus applies a status change given as a method expression: the
// receiver becomes the first argument, so one helper serves both methods.
func (s *Service) changeStatus(ctx context.Context, scope tenant.Scope, id uuid.UUID, change func(*domain.Product, time.Time) bool) (domain.ProductState, error) {
	if err := require(scope, permission.CatalogManage); err != nil {
		return domain.ProductState{}, err
	}
	var p domain.Product
	err := s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := writableStore(ctx, r, scope); err != nil {
			return err
		}
		var err error
		p, err = r.Products.GetForUpdate(ctx, scope.HouseholdID, scope.StoreID, id)
		if err != nil {
			return notFound(err, domain.ErrProductNotFound)
		}
		if !change(&p, s.clock.Now()) {
			return nil
		}
		return r.Products.Update(ctx, p)
	})
	return p.State(), err
}

// DeleteProduct deletes a product that has no transactions (BR-06).
func (s *Service) DeleteProduct(ctx context.Context, scope tenant.Scope, id uuid.UUID) error {
	if err := require(scope, permission.CatalogManage); err != nil {
		return err
	}
	return s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := writableStore(ctx, r, scope); err != nil {
			return err
		}
		p, err := r.Products.GetForUpdate(ctx, scope.HouseholdID, scope.StoreID, id)
		if err != nil {
			return notFound(err, domain.ErrProductNotFound)
		}
		if err := p.CheckDeletable(); err != nil {
			return err
		}
		return r.Products.Delete(ctx, scope.HouseholdID, scope.StoreID, id)
	})
}
