package app

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
)

// Categories lists the store's categories in their order; any member may
// read them.
func (s *Service) Categories(ctx context.Context, scope tenant.Scope) ([]Category, error) {
	var out []Category
	err := s.inStore(ctx, scope, func(ctx context.Context, r Repos) error {
		var err error
		out, err = r.Categories.List(ctx, scope.HouseholdID, scope.StoreID)
		return err
	})
	return out, err
}

// CreateCategory adds a category at the end of the list (UC-09). The product
// form uses it to create one on the spot.
func (s *Service) CreateCategory(ctx context.Context, scope tenant.Scope, name string) (Category, error) {
	if err := require(scope, permission.CatalogManage); err != nil {
		return Category{}, err
	}
	name, err := domain.ParseCategoryName(name)
	if err != nil {
		return Category{}, err
	}
	c := Category{ID: kernel.NewID(), HouseholdID: scope.HouseholdID, StoreID: scope.StoreID, Name: name, CreatedAt: s.clock.Now()}
	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := writableStore(ctx, r, scope); err != nil {
			return err
		}
		if c.SortOrder, err = r.Categories.NextSortOrder(ctx, scope.HouseholdID, scope.StoreID); err != nil {
			return err
		}
		return r.Categories.Create(ctx, c)
	})
	return c, err
}

// RenameCategory renames a category; names stay unique in the store.
func (s *Service) RenameCategory(ctx context.Context, scope tenant.Scope, id uuid.UUID, name string) (Category, error) {
	if err := require(scope, permission.CatalogManage); err != nil {
		return Category{}, err
	}
	name, err := domain.ParseCategoryName(name)
	if err != nil {
		return Category{}, err
	}
	var c Category
	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := writableStore(ctx, r, scope); err != nil {
			return err
		}
		if err := r.Categories.Rename(ctx, scope.HouseholdID, scope.StoreID, id, name); err != nil {
			return notFound(err, domain.ErrCategoryNotFound)
		}
		c, err = r.Categories.Get(ctx, scope.HouseholdID, scope.StoreID, id)
		return err
	})
	return c, err
}

// DeleteCategory deletes a category; its products become uncategorised
// (Q14 of the M3 plan), which the database does in the same statement.
func (s *Service) DeleteCategory(ctx context.Context, scope tenant.Scope, id uuid.UUID) error {
	if err := require(scope, permission.CatalogManage); err != nil {
		return err
	}
	return s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := writableStore(ctx, r, scope); err != nil {
			return err
		}
		return notFound(r.Categories.Delete(ctx, scope.HouseholdID, scope.StoreID, id), domain.ErrCategoryNotFound)
	})
}

// ReorderCategories puts the categories in the order of ids, which must name
// every category of the store exactly once: a list that is out of date
// (someone added a category meanwhile) is refused rather than half applied.
func (s *Service) ReorderCategories(ctx context.Context, scope tenant.Scope, ids []uuid.UUID) ([]Category, error) {
	if err := require(scope, permission.CatalogManage); err != nil {
		return nil, err
	}
	var out []Category
	err := s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := writableStore(ctx, r, scope); err != nil {
			return err
		}
		current, err := r.Categories.List(ctx, scope.HouseholdID, scope.StoreID)
		if err != nil {
			return err
		}
		if !sameIDs(current, ids) {
			return kernel.NewValidationError(kernel.FieldError{
				Field: "ids", Message: "Danh sách nhóm đã thay đổi, hãy tải lại rồi sắp xếp lại",
			})
		}
		if err := r.Categories.SetOrder(ctx, scope.HouseholdID, scope.StoreID, ids); err != nil {
			return err
		}
		out, err = r.Categories.List(ctx, scope.HouseholdID, scope.StoreID)
		return err
	})
	return out, err
}

// sameIDs reports whether ids lists exactly the categories, once each.
func sameIDs(categories []Category, ids []uuid.UUID) bool {
	want := make([]uuid.UUID, 0, len(categories))
	for _, c := range categories {
		want = append(want, c.ID)
	}
	got := slices.Clone(ids)
	cmp := func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) }
	slices.SortFunc(want, cmp)
	slices.SortFunc(got, cmp)
	return slices.Equal(want, got)
}
