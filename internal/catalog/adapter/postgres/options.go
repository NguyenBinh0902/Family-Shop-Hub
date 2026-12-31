package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/catalog/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/kernel"
)

// OptionGroups implements app.OptionGroupRepository.
type OptionGroups struct{ q *sqlcgen.Queries }

// NewOptionGroups returns the option group repository on tx.
func NewOptionGroups(tx pgx.Tx) OptionGroups { return OptionGroups{sqlcgen.New(tx)} }

var (
	selections = map[string]domain.Selection{"SINGLE": domain.SelectionSingle, "MULTI": domain.SelectionMulti}
	statuses   = map[string]domain.SettingStatus{"ACTIVE": domain.SettingActive, "ARCHIVED": domain.SettingArchived}
)

func selectionName(s domain.Selection) string {
	if s == domain.SelectionMulti {
		return "MULTI"
	}
	return "SINGLE"
}

func statusName(s domain.SettingStatus) string {
	if s == domain.SettingArchived {
		return "ARCHIVED"
	}
	return "ACTIVE"
}

func toGroup(row sqlcgen.OptionGroup) domain.OptionGroup {
	g := domain.OptionGroup{
		ID: row.ID, HouseholdID: row.HouseholdID, StoreID: row.StoreID, Name: row.Name,
		Selection: selections[row.Selection], Required: row.Required, SortOrder: int(row.SortOrder),
		Status: statuses[row.Status], Used: row.Used, CreatedAt: row.CreatedAt,
	}
	if row.MaxSelect != nil {
		m := int(*row.MaxSelect)
		g.MaxSelect = &m
	}
	return g
}

// withOptions fills in the options of groups and their ingredients; active
// options only unless withArchived. The groups keep their order.
func (r OptionGroups) withOptions(ctx context.Context, householdID, storeID uuid.UUID, groups []domain.OptionGroup, withArchived bool) ([]domain.OptionGroup, error) {
	if len(groups) == 0 {
		return groups, nil
	}
	ids := make([]uuid.UUID, 0, len(groups))
	for _, g := range groups {
		ids = append(ids, g.ID)
	}
	rows, err := r.q.ListOptions(ctx, sqlcgen.ListOptionsParams{HouseholdID: householdID, StoreID: storeID, GroupIds: ids, WithArchived: withArchived})
	if err != nil {
		return nil, wrap("list options", err)
	}
	optionIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		optionIDs = append(optionIDs, row.ID)
	}
	ingRows, err := r.q.ListOptionIngredients(ctx, sqlcgen.ListOptionIngredientsParams{HouseholdID: householdID, StoreID: storeID, OptionIds: optionIDs})
	if err != nil {
		return nil, wrap("list option ingredients", err)
	}
	ingredients := map[uuid.UUID][]domain.Ingredient{}
	for _, row := range ingRows {
		ingredients[row.OptionID] = append(ingredients[row.OptionID], domain.Ingredient{ProductID: row.ProductID, Quantity: kernel.Quantity(row.Quantity)})
	}
	options := map[uuid.UUID][]domain.Option{}
	for _, row := range rows {
		options[row.GroupID] = append(options[row.GroupID], domain.Option{
			ID: row.ID, Name: row.Name, PriceDelta: kernel.Money(row.PriceDelta), SortOrder: int(row.SortOrder),
			Status: statuses[row.Status], Used: row.Used, Ingredients: ingredients[row.ID],
		})
	}
	for i := range groups {
		// Sorted by sort_order: archived options were put after the active
		// ones when they were archived (domain.OptionGroup.Replace).
		groups[i].Options = options[groups[i].ID]
	}
	return groups, nil
}

// List implements app.OptionGroupRepository.
func (r OptionGroups) List(ctx context.Context, householdID, storeID uuid.UUID, withArchived bool) ([]domain.OptionGroup, error) {
	rows, err := r.q.ListOptionGroups(ctx, sqlcgen.ListOptionGroupsParams{HouseholdID: householdID, StoreID: storeID, WithArchived: withArchived})
	if err != nil {
		return nil, wrap("list option groups", err)
	}
	groups := make([]domain.OptionGroup, 0, len(rows))
	for _, row := range rows {
		groups = append(groups, toGroup(row))
	}
	return r.withOptions(ctx, householdID, storeID, groups, true)
}

// Get implements app.OptionGroupRepository.
func (r OptionGroups) Get(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.OptionGroup, error) {
	row, err := r.q.GetOptionGroup(ctx, sqlcgen.GetOptionGroupParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	return r.one(ctx, "get option group", row, err)
}

// GetForUpdate implements app.OptionGroupRepository. Locking the group row
// serialises edits of the group and its options.
func (r OptionGroups) GetForUpdate(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.OptionGroup, error) {
	row, err := r.q.GetOptionGroupForUpdate(ctx, sqlcgen.GetOptionGroupForUpdateParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	return r.one(ctx, "lock option group", row, err)
}

func (r OptionGroups) one(ctx context.Context, op string, row sqlcgen.OptionGroup, err error) (domain.OptionGroup, error) {
	if err != nil {
		return domain.OptionGroup{}, wrap(op, err)
	}
	gs, err := r.withOptions(ctx, row.HouseholdID, row.StoreID, []domain.OptionGroup{toGroup(row)}, true)
	if err != nil {
		return domain.OptionGroup{}, err
	}
	return gs[0], nil
}

// NextSortOrder implements app.OptionGroupRepository.
func (r OptionGroups) NextSortOrder(ctx context.Context, householdID, storeID uuid.UUID) (int, error) {
	n, err := r.q.NextOptionGroupSortOrder(ctx, sqlcgen.NextOptionGroupSortOrderParams{HouseholdID: householdID, StoreID: storeID})
	return int(n), wrap("next option group position", err)
}

func maxSelect(m *int) *int32 {
	if m == nil {
		return nil
	}
	v := int32(*m)
	return &v
}

// Create implements app.OptionGroupRepository.
func (r OptionGroups) Create(ctx context.Context, g domain.OptionGroup) error {
	err := r.q.InsertOptionGroup(ctx, sqlcgen.InsertOptionGroupParams{
		ID: g.ID, HouseholdID: g.HouseholdID, StoreID: g.StoreID, Name: g.Name, Selection: selectionName(g.Selection),
		Required: g.Required, MaxSelect: maxSelect(g.MaxSelect), SortOrder: int32(g.SortOrder), CreatedAt: g.CreatedAt,
	})
	if err != nil {
		return wrap("insert option group", err)
	}
	for _, o := range g.Options {
		if err := r.insertOption(ctx, g, o); err != nil {
			return err
		}
	}
	return nil
}

func (r OptionGroups) insertOption(ctx context.Context, g domain.OptionGroup, o domain.Option) error {
	err := r.q.InsertOption(ctx, sqlcgen.InsertOptionParams{
		ID: o.ID, HouseholdID: g.HouseholdID, StoreID: g.StoreID, GroupID: g.ID, Name: o.Name,
		PriceDelta: int64(o.PriceDelta), SortOrder: int32(o.SortOrder),
	})
	if err != nil {
		return wrap("insert option", err)
	}
	return r.setIngredients(ctx, g, o)
}

func (r OptionGroups) setIngredients(ctx context.Context, g domain.OptionGroup, o domain.Option) error {
	err := r.q.DeleteOptionIngredients(ctx, sqlcgen.DeleteOptionIngredientsParams{HouseholdID: g.HouseholdID, StoreID: g.StoreID, OptionID: o.ID})
	if err != nil || len(o.Ingredients) == 0 {
		return wrap("delete option ingredients", err)
	}
	ids := make([]uuid.UUID, 0, len(o.Ingredients))
	quantities := make([]int64, 0, len(o.Ingredients))
	for _, i := range o.Ingredients {
		ids = append(ids, i.ProductID)
		quantities = append(quantities, int64(i.Quantity))
	}
	return wrap("insert option ingredients", r.q.InsertOptionIngredients(ctx, sqlcgen.InsertOptionIngredientsParams{
		HouseholdID: g.HouseholdID, StoreID: g.StoreID, OptionID: o.ID, ProductIds: ids, Quantities: quantities,
	}))
}

// Update implements app.OptionGroupRepository. Every option is first
// archived, so that names may move between options without tripping the
// unique index of active names; each is then written as it ends up.
func (r OptionGroups) Update(ctx context.Context, g domain.OptionGroup) error {
	n, err := r.q.UpdateOptionGroup(ctx, sqlcgen.UpdateOptionGroupParams{
		HouseholdID: g.HouseholdID, StoreID: g.StoreID, ID: g.ID, Name: g.Name, Selection: selectionName(g.Selection),
		Required: g.Required, MaxSelect: maxSelect(g.MaxSelect), SortOrder: int32(g.SortOrder), Status: statusName(g.Status),
	})
	if err := exactlyOne("update option group", n, err); err != nil {
		return err
	}
	saved, err := r.q.ListOptions(ctx, sqlcgen.ListOptionsParams{HouseholdID: g.HouseholdID, StoreID: g.StoreID, GroupIds: []uuid.UUID{g.ID}, WithArchived: true})
	if err != nil {
		return wrap("list options", err)
	}
	if err := r.q.ArchiveGroupOptions(ctx, sqlcgen.ArchiveGroupOptionsParams{HouseholdID: g.HouseholdID, StoreID: g.StoreID, GroupID: g.ID}); err != nil {
		return wrap("archive options", err)
	}
	keep := make(map[uuid.UUID]bool, len(g.Options))
	for _, o := range g.Options {
		keep[o.ID] = true
	}
	for _, row := range saved {
		if keep[row.ID] {
			continue
		}
		// Not deleted when an order took it since the group was read: it
		// then stays archived.
		if _, err := r.q.DeleteOption(ctx, sqlcgen.DeleteOptionParams{HouseholdID: g.HouseholdID, StoreID: g.StoreID, ID: row.ID}); err != nil {
			return wrap("delete option", err)
		}
	}
	known := make(map[uuid.UUID]bool, len(saved))
	for _, row := range saved {
		known[row.ID] = true
	}
	for _, o := range g.Options {
		if !known[o.ID] {
			if err := r.insertOption(ctx, g, o); err != nil {
				return err
			}
			continue
		}
		n, err := r.q.UpdateOption(ctx, sqlcgen.UpdateOptionParams{
			HouseholdID: g.HouseholdID, StoreID: g.StoreID, ID: o.ID, Name: o.Name, PriceDelta: int64(o.PriceDelta),
			SortOrder: int32(o.SortOrder), Status: statusName(o.Status),
		})
		if err := exactlyOne(fmt.Sprintf("update option %s", o.ID), n, err); err != nil {
			return err
		}
		if o.Status == domain.SettingActive {
			if err := r.setIngredients(ctx, g, o); err != nil {
				return err
			}
		}
	}
	return nil
}

// Delete implements app.OptionGroupRepository.
func (r OptionGroups) Delete(ctx context.Context, householdID, storeID, id uuid.UUID) (bool, error) {
	n, err := r.q.DeleteOptionGroup(ctx, sqlcgen.DeleteOptionGroupParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	return n == 1, wrap("delete option group", err)
}

// SetOrder implements app.OptionGroupRepository.
func (r OptionGroups) SetOrder(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) error {
	_, err := r.q.SetOptionGroupOrder(ctx, sqlcgen.SetOptionGroupOrderParams{HouseholdID: householdID, StoreID: storeID, Ids: ids})
	return wrap("order option groups", err)
}

// Linked implements app.OptionGroupRepository.
func (r OptionGroups) Linked(ctx context.Context, householdID, storeID uuid.UUID, productIDs []uuid.UUID) (map[uuid.UUID][]domain.OptionGroup, error) {
	rows, err := r.q.ListLinkedOptionGroups(ctx, sqlcgen.ListLinkedOptionGroupsParams{HouseholdID: householdID, StoreID: storeID, ProductIds: productIDs})
	if err != nil {
		return nil, wrap("list linked option groups", err)
	}
	// A group shared by products is loaded once.
	var groups []domain.OptionGroup
	seen := map[uuid.UUID]bool{}
	for _, row := range rows {
		if !seen[row.OptionGroup.ID] {
			seen[row.OptionGroup.ID] = true
			groups = append(groups, toGroup(row.OptionGroup))
		}
	}
	groups, err = r.withOptions(ctx, householdID, storeID, groups, false)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]domain.OptionGroup, len(groups))
	for _, g := range groups {
		byID[g.ID] = g
	}
	out := map[uuid.UUID][]domain.OptionGroup{}
	for _, row := range rows {
		out[row.ProductID] = append(out[row.ProductID], byID[row.OptionGroup.ID])
	}
	return out, nil
}

// Link implements app.OptionGroupRepository.
func (r OptionGroups) Link(ctx context.Context, householdID, storeID, productID uuid.UUID, ids []uuid.UUID) error {
	err := r.q.DeleteProductOptionGroups(ctx, sqlcgen.DeleteProductOptionGroupsParams{HouseholdID: householdID, StoreID: storeID, ProductID: productID})
	if err != nil || len(ids) == 0 {
		return wrap("unlink option groups", err)
	}
	return wrap("link option groups", r.q.InsertProductOptionGroups(ctx, sqlcgen.InsertProductOptionGroupsParams{
		HouseholdID: householdID, StoreID: storeID, ProductID: productID, GroupIds: ids,
	}))
}

// MarkUsed implements app.OptionGroupRepository: groups first, in the order
// an edit locks them (see the query).
func (r OptionGroups) MarkUsed(ctx context.Context, householdID, storeID uuid.UUID, optionIDs []uuid.UUID) error {
	if len(optionIDs) == 0 {
		return nil
	}
	if err := r.q.MarkOptionGroupsUsed(ctx, sqlcgen.MarkOptionGroupsUsedParams{HouseholdID: householdID, StoreID: storeID, Ids: optionIDs}); err != nil {
		return wrap("mark option groups used", err)
	}
	return wrap("mark options used", r.q.MarkOptionsUsed(ctx, sqlcgen.MarkOptionsUsedParams{HouseholdID: householdID, StoreID: storeID, Ids: optionIDs}))
}

// MarkSeeded implements app.OptionGroupRepository.
func (r OptionGroups) MarkSeeded(ctx context.Context, householdID, storeID uuid.UUID, at time.Time) (bool, error) {
	n, err := r.q.MarkOptionGroupsSeeded(ctx, sqlcgen.MarkOptionGroupsSeededParams{HouseholdID: householdID, StoreID: storeID, SeededAt: at})
	return n == 1, wrap("mark option groups seeded", err)
}

// Ingredients implements app.OptionGroupRepository.
func (r OptionGroups) Ingredients(ctx context.Context, householdID, storeID uuid.UUID, optionIDs []uuid.UUID) (map[uuid.UUID][]domain.Ingredient, error) {
	rows, err := r.q.ListOptionIngredients(ctx, sqlcgen.ListOptionIngredientsParams{HouseholdID: householdID, StoreID: storeID, OptionIds: optionIDs})
	if err != nil {
		return nil, wrap("list option ingredients", err)
	}
	out := map[uuid.UUID][]domain.Ingredient{}
	for _, row := range rows {
		out[row.OptionID] = append(out[row.OptionID], domain.Ingredient{ProductID: row.ProductID, Quantity: kernel.Quantity(row.Quantity)})
	}
	return out, nil
}
