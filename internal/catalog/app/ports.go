package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/platform/audit"
)

// ErrNotFound is returned by repositories when a row does not exist.
var ErrNotFound = errors.New("catalog: not found")

// Repos are the repositories of one transaction (ADR-0004).
type Repos struct {
	Products   ProductRepository
	Categories CategoryRepository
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

// AuditLogger records sensitive actions (BR-26). *audit.Writer implements it.
type AuditLogger interface {
	Record(ctx context.Context, e audit.Entry) error
}
