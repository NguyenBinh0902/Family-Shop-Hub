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

// OptionGroupView is an option group with the products its options take
// from stock, by id, for their names and units.
type OptionGroupView struct {
	domain.OptionGroup
	Ingredients map[uuid.UUID]domain.ProductState
}

// optionStore loads the store and refuses one without option groups
// (UC-10): the feature does not exist there.
func optionStore(ctx context.Context, r Repos, scope tenant.Scope) (Store, error) {
	st, err := r.Stores.Store(ctx, scope.HouseholdID, scope.StoreID)
	if err != nil {
		return Store{}, err
	}
	if !st.Rules.OptionGroups {
		return Store{}, domain.ErrNoOptions
	}
	return st, nil
}

// writableOptionStore is optionStore for a change: the store must accept
// changes too (BR-05).
func writableOptionStore(ctx context.Context, r Repos, scope tenant.Scope) error {
	st, err := optionStore(ctx, r, scope)
	if err != nil {
		return err
	}
	return st.ReadOnly
}

// OptionGroups lists the store's option groups in their order (UC-10); any
// member may read them.
func (s *Service) OptionGroups(ctx context.Context, scope tenant.Scope, withArchived bool) ([]OptionGroupView, error) {
	var out []OptionGroupView
	err := s.inStore(ctx, scope, func(ctx context.Context, r Repos) error {
		if _, err := optionStore(ctx, r, scope); err != nil {
			return err
		}
		groups, err := r.Options.List(ctx, scope.HouseholdID, scope.StoreID, withArchived)
		if err != nil {
			return err
		}
		out, err = views(ctx, r, scope, groups...)
		return err
	})
	return out, err
}

// CreateOptionGroup adds a group at the end of the list (UC-10, M7 plan Q5).
func (s *Service) CreateOptionGroup(ctx context.Context, scope tenant.Scope, in domain.OptionGroupInput) (OptionGroupView, error) {
	if err := require(scope, permission.CatalogManage); err != nil {
		return OptionGroupView{}, err
	}
	var out OptionGroupView
	err := s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if err := writableOptionStore(ctx, r, scope); err != nil {
			return err
		}
		order, err := r.Options.NextSortOrder(ctx, scope.HouseholdID, scope.StoreID)
		if err != nil {
			return err
		}
		kinds, err := ingredientKinds(ctx, r, scope, in)
		if err != nil {
			return err
		}
		g, err := domain.NewOptionGroup(scope.HouseholdID, scope.StoreID, order, in, kinds, s.clock.Now())
		if err != nil {
			return err
		}
		if err := r.Options.Create(ctx, g); err != nil {
			return err
		}
		return s.reread(ctx, r, scope, g.ID, &out)
	})
	return out, err
}

// UpdateOptionGroup sets a group to the form (UC-10, M7 plan Q5): options
// named by id are kept, others added, those left out deleted, or archived
// when an order has them. An archived group is not found: it is history.
func (s *Service) UpdateOptionGroup(ctx context.Context, scope tenant.Scope, id uuid.UUID, in domain.OptionGroupInput) (OptionGroupView, error) {
	if err := require(scope, permission.CatalogManage); err != nil {
		return OptionGroupView{}, err
	}
	var out OptionGroupView
	err := s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if err := writableOptionStore(ctx, r, scope); err != nil {
			return err
		}
		g, err := activeGroupForUpdate(ctx, r, scope, id)
		if err != nil {
			return err
		}
		kinds, err := ingredientKinds(ctx, r, scope, in)
		if err != nil {
			return err
		}
		if err := g.Replace(in, kinds); err != nil {
			return err
		}
		if err := r.Options.Update(ctx, g); err != nil {
			return err
		}
		return s.reread(ctx, r, scope, id, &out)
	})
	return out, err
}

// DeleteOptionGroup deletes a group, or archives it when an order has one
// of its options (M7 plan Q5). Products lose it either way.
func (s *Service) DeleteOptionGroup(ctx context.Context, scope tenant.Scope, id uuid.UUID) error {
	if err := require(scope, permission.CatalogManage); err != nil {
		return err
	}
	return s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if err := writableOptionStore(ctx, r, scope); err != nil {
			return err
		}
		g, err := activeGroupForUpdate(ctx, r, scope, id)
		if err != nil {
			return err
		}
		if g.Retire() {
			deleted, err := r.Options.Delete(ctx, scope.HouseholdID, scope.StoreID, id)
			if err != nil || deleted {
				return err
			}
			// An order took an option after the group was read.
			g.Used = true
			g.Retire()
		}
		return r.Options.Update(ctx, g)
	})
}

// ReorderOptionGroups puts the active groups in the order of ids, which must
// name each of them once, like ReorderCategories.
func (s *Service) ReorderOptionGroups(ctx context.Context, scope tenant.Scope, ids []uuid.UUID) ([]OptionGroupView, error) {
	if err := require(scope, permission.CatalogManage); err != nil {
		return nil, err
	}
	var out []OptionGroupView
	err := s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if err := writableOptionStore(ctx, r, scope); err != nil {
			return err
		}
		current, err := r.Options.List(ctx, scope.HouseholdID, scope.StoreID, false)
		if err != nil {
			return err
		}
		have := make([]uuid.UUID, 0, len(current))
		for _, g := range current {
			have = append(have, g.ID)
		}
		if !sameSet(have, ids) {
			return kernel.NewValidationError(kernel.FieldError{
				Field: "ids", Message: "Danh sách nhóm đã thay đổi, hãy tải lại rồi sắp xếp lại",
			})
		}
		if err := r.Options.SetOrder(ctx, scope.HouseholdID, scope.StoreID, ids); err != nil {
			return err
		}
		groups, err := r.Options.List(ctx, scope.HouseholdID, scope.StoreID, false)
		if err != nil {
			return err
		}
		out, err = views(ctx, r, scope, groups...)
		return err
	})
	return out, err
}

// ProductOptionGroups returns the active groups of a product in the order
// the till shows them (UC-10).
func (s *Service) ProductOptionGroups(ctx context.Context, scope tenant.Scope, productID uuid.UUID) ([]uuid.UUID, error) {
	var out []uuid.UUID
	err := s.inStore(ctx, scope, func(ctx context.Context, r Repos) error {
		if _, err := optionStore(ctx, r, scope); err != nil {
			return err
		}
		if _, err := r.Products.Get(ctx, scope.HouseholdID, scope.StoreID, productID); err != nil {
			return notFound(err, domain.ErrProductNotFound)
		}
		var err error
		out, err = linkedIDs(ctx, r, scope, productID)
		return err
	})
	return out, err
}

// SetProductOptionGroups gives a product the groups of ids, in that order;
// an empty list takes them all away (UC-10).
func (s *Service) SetProductOptionGroups(ctx context.Context, scope tenant.Scope, productID uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	if err := require(scope, permission.CatalogManage); err != nil {
		return nil, err
	}
	var out []uuid.UUID
	err := s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if err := writableOptionStore(ctx, r, scope); err != nil {
			return err
		}
		p, err := r.Products.GetForUpdate(ctx, scope.HouseholdID, scope.StoreID, productID)
		if err != nil {
			return notFound(err, domain.ErrProductNotFound)
		}
		groups, err := r.Options.List(ctx, scope.HouseholdID, scope.StoreID, false)
		if err != nil {
			return err
		}
		active := make(map[uuid.UUID]bool, len(groups))
		for _, g := range groups {
			active[g.ID] = true
		}
		if err := domain.CheckOptionGroupLinks(p.State().StockTracking, ids, active); err != nil {
			return err
		}
		if err := r.Options.Link(ctx, scope.HouseholdID, scope.StoreID, productID, ids); err != nil {
			return err
		}
		out, err = linkedIDs(ctx, r, scope, productID)
		return err
	})
	return out, err
}

func linkedIDs(ctx context.Context, r Repos, scope tenant.Scope, productID uuid.UUID) ([]uuid.UUID, error) {
	linked, err := r.Options.Linked(ctx, scope.HouseholdID, scope.StoreID, []uuid.UUID{productID})
	if err != nil {
		return nil, err
	}
	out := make([]uuid.UUID, 0, len(linked[productID]))
	for _, g := range linked[productID] {
		out = append(out, g.ID)
	}
	return out, nil
}

// activeGroupForUpdate locks a group of the store that is still in use.
func activeGroupForUpdate(ctx context.Context, r Repos, scope tenant.Scope, id uuid.UUID) (domain.OptionGroup, error) {
	g, err := r.Options.GetForUpdate(ctx, scope.HouseholdID, scope.StoreID, id)
	if err != nil {
		return domain.OptionGroup{}, notFound(err, domain.ErrOptionGroupNotFound)
	}
	if g.Status != domain.SettingActive {
		return domain.OptionGroup{}, domain.ErrOptionGroupNotFound
	}
	return g, nil
}

// ingredientKinds returns the stock tracking of the store's products the
// form names as ingredients; a product of another store stays absent.
func ingredientKinds(ctx context.Context, r Repos, scope tenant.Scope, in domain.OptionGroupInput) (domain.IngredientKinds, error) {
	var ids []uuid.UUID
	for _, o := range in.Options {
		for _, i := range o.Ingredients {
			ids = append(ids, i.ProductID)
		}
	}
	kinds := domain.IngredientKinds{}
	if len(ids) == 0 {
		return kinds, nil
	}
	products, err := r.Products.GetMany(ctx, scope.HouseholdID, scope.StoreID, ids)
	for _, p := range products {
		kinds[p.State().ID] = p.State().StockTracking
	}
	return kinds, err
}

// reread loads a group as saved, with its ingredients' names.
func (s *Service) reread(ctx context.Context, r Repos, scope tenant.Scope, id uuid.UUID, out *OptionGroupView) error {
	g, err := r.Options.Get(ctx, scope.HouseholdID, scope.StoreID, id)
	if err != nil {
		return err
	}
	vs, err := views(ctx, r, scope, g)
	if err == nil {
		*out = vs[0]
	}
	return err
}

// views attaches to groups the products their options take.
func views(ctx context.Context, r Repos, scope tenant.Scope, groups ...domain.OptionGroup) ([]OptionGroupView, error) {
	var ids []uuid.UUID
	for _, g := range groups {
		for _, o := range g.Options {
			for _, i := range o.Ingredients {
				ids = append(ids, i.ProductID)
			}
		}
	}
	products := map[uuid.UUID]domain.ProductState{}
	if len(ids) > 0 {
		found, err := r.Products.GetMany(ctx, scope.HouseholdID, scope.StoreID, ids)
		if err != nil {
			return nil, err
		}
		for _, p := range found {
			products[p.State().ID] = p.State()
		}
	}
	out := make([]OptionGroupView, 0, len(groups))
	for _, g := range groups {
		out = append(out, OptionGroupView{OptionGroup: g, Ingredients: products})
	}
	return out, nil
}

// sameSet reports whether ids lists exactly the ids of have, once each.
func sameSet(have, ids []uuid.UUID) bool {
	a, b := slices.Clone(have), slices.Clone(ids)
	cmp := func(x, y uuid.UUID) int { return slices.Compare(x[:], y[:]) }
	slices.SortFunc(a, cmp)
	slices.SortFunc(b, cmp)
	return slices.Equal(a, b)
}
