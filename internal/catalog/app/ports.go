package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
	"familyshop-hub/internal/platform/tenant"
)

// ErrNotFound is returned by repositories when a row does not exist.
var ErrNotFound = errors.New("catalog: not found")

// Repos are the repositories of one transaction (ADR-0004).
type Repos struct {
	Products   ProductRepository
	Categories CategoryRepository
	Options    OptionGroupRepository
	Recipes    RecipeRepository
	Costs      CostInfo
	Stores     StoreInfo
	Audit      AuditLogger
}

// TxRunner runs fn in a transaction of the household. *db.TxRunner
// implements it.
type TxRunner interface {
	InTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
	InReadTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
}

// Store is what the catalog needs to know about a store; setup answers it
// through an adapter.
type Store struct {
	Rules domain.StoreRules
	// ReadOnly is nil when the store accepts changes, otherwise the error to
	// return: suspended and closed stores are read-only (BR-05).
	ReadOnly error
}

// StoreInfo reads a store of the household, or returns ErrNotFound.
type StoreInfo interface {
	Store(ctx context.Context, householdID, storeID uuid.UUID) (Store, error)
}

// ProductFilter narrows a product list; nil fields match everything.
type ProductFilter struct {
	Status        *domain.ProductStatus
	CategoryID    *uuid.UUID
	Uncategorised *bool
	IsSellable    *bool
	StockTracking *domain.StockTracking
	Query         string // name or SKU, case and accents ignored
}

// ProductRepository stores products. Create and Update return
// domain.ErrNameTaken or domain.ErrSKUTaken when the database refuses a
// duplicate, and a validation error on categoryId for a category that is
// not the store's.
type ProductRepository interface {
	Create(ctx context.Context, p domain.Product) error
	Get(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.Product, error)
	GetForUpdate(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.Product, error)
	// GetMany returns the products of the store among ids; others are absent.
	GetMany(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) ([]domain.Product, error)
	List(ctx context.Context, householdID, storeID uuid.UUID, f ProductFilter) ([]domain.Product, error)
	Update(ctx context.Context, p domain.Product) error
	// Delete removes a product without transactions; one that has some,
	// even since it was read, gives domain.ErrProductHasTransactions (BR-06).
	Delete(ctx context.Context, householdID, storeID, id uuid.UUID) error
	// MarkHaveTransactions records that products took part in a transaction.
	MarkHaveTransactions(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) error
}

// Category is a product category of a store.
type Category struct {
	ID          uuid.UUID
	HouseholdID uuid.UUID
	StoreID     uuid.UUID
	Name        string
	SortOrder   int
	CreatedAt   time.Time
}

// CategoryRepository stores categories. Create and Rename return
// domain.ErrCategoryNameTaken for a name already used in the store.
type CategoryRepository interface {
	Create(ctx context.Context, c Category) error
	Get(ctx context.Context, householdID, storeID, id uuid.UUID) (Category, error)
	List(ctx context.Context, householdID, storeID uuid.UUID) ([]Category, error)
	Rename(ctx context.Context, householdID, storeID, id uuid.UUID, name string) error
	Delete(ctx context.Context, householdID, storeID, id uuid.UUID) error
	// SetOrder gives each category its position in ids.
	SetOrder(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) error
	NextSortOrder(ctx context.Context, householdID, storeID uuid.UUID) (int, error)
}

// OptionGroupRepository stores option groups with their options and the
// options' ingredients (UC-10). A group comes with all its options, the
// archived ones after the active ones. Create and Update return
// domain.ErrOptionGroupNameTaken for the name of another active group.
type OptionGroupRepository interface {
	List(ctx context.Context, householdID, storeID uuid.UUID, withArchived bool) ([]domain.OptionGroup, error)
	Get(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.OptionGroup, error)
	GetForUpdate(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.OptionGroup, error)
	NextSortOrder(ctx context.Context, householdID, storeID uuid.UUID) (int, error)
	Create(ctx context.Context, g domain.OptionGroup) error
	// Update saves the group as Replace or Retire left it: options it no
	// longer has are deleted, unless an order took them meanwhile, in
	// which case they stay archived.
	Update(ctx context.Context, g domain.OptionGroup) error
	// Delete deletes a group never ordered; false when an order took one of
	// its options since it was read, and nothing changed.
	Delete(ctx context.Context, householdID, storeID, id uuid.UUID) (bool, error)
	// SetOrder gives each group its position in ids.
	SetOrder(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) error
	// Linked returns the active groups of each product among ids, in the
	// product's order, with their active options only.
	Linked(ctx context.Context, householdID, storeID uuid.UUID, productIDs []uuid.UUID) (map[uuid.UUID][]domain.OptionGroup, error)
	// Link replaces the groups of a product with ids, in that order.
	Link(ctx context.Context, householdID, storeID, productID uuid.UUID, ids []uuid.UUID) error
	// MarkUsed records that orders took the options (M7 plan Q5).
	MarkUsed(ctx context.Context, householdID, storeID uuid.UUID, optionIDs []uuid.UUID) error
	// Ingredients returns what each option among ids takes from stock,
	// archived options included: an open order may still carry one.
	Ingredients(ctx context.Context, householdID, storeID uuid.UUID, optionIDs []uuid.UUID) (map[uuid.UUID][]domain.Ingredient, error)
	// MarkSeeded records that the store got its sample groups; false when
	// it had already (M7 plan Q13).
	MarkSeeded(ctx context.Context, householdID, storeID uuid.UUID, at time.Time) (bool, error)
}

// RecipeRepository stores recipes (UC-11).
type RecipeRepository interface {
	// Lines returns the recipe of each product among ids, by ingredient
	// name; a product without one is absent.
	Lines(ctx context.Context, householdID, storeID uuid.UUID, productIDs []uuid.UUID) (map[uuid.UUID][]domain.Ingredient, error)
	// Replace sets the product's recipe; no lines removes it.
	Replace(ctx context.Context, householdID, storeID uuid.UUID, r domain.Recipe) error
}

// CostInfo is implemented by inventory, which owns costs.
type CostInfo interface {
	// AverageCosts returns the average cost of the products among ids that
	// have one; a product never received with a cost is absent (BR-28).
	AverageCosts(ctx context.Context, scope tenant.Scope, ids []uuid.UUID) (map[uuid.UUID]kernel.Money, error)
}

// AuditLogger records sensitive actions (BR-26). *audit.Writer implements it.
type AuditLogger interface {
	Record(ctx context.Context, e audit.Entry) error
}
