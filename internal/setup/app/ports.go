// Package app holds the setup use cases and the ports they need.
package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/platform/audit"
	"familyshop-hub/internal/setup/domain"
)

// ErrNotFound is returned by repositories when a row does not exist.
var ErrNotFound = errors.New("setup: not found")

// Repos are the repositories of one transaction (ADR-0004).
type Repos struct {
	Entities   EntityRepository
	Stores     StoreRepository
	Catalog    CatalogSeeder
	Households HouseholdGate
	OpenOrders OpenOrders
	Audit      AuditLogger
}

// OpenOrders is implemented by sales, which owns orders.
type OpenOrders interface {
	// Count returns how many orders are open at the store's tables
	// (UC-17).
	Count(ctx context.Context, householdID, storeID uuid.UUID) (int, error)
}

// TxRunner opens transactions. *db.TxRunner[Repos] implements it.
type TxRunner interface {
	InTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
	InReadTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
	// InSystemTx runs fn without a household; RLS then hides every store.
	InSystemTx(ctx context.Context, fn func(context.Context, Repos) error) error
}

// Household is what setup needs to know about a household.
type Household struct {
	MaxStores int
}

// HouseholdGate is implemented by identity, which owns households.
type HouseholdGate interface {
	// LockWritable locks the household until the transaction ends, or fails
	// if it accepts no changes.
	LockWritable(ctx context.Context, householdID uuid.UUID) (Household, error)
}

// EntityRepository stores business entities with their accounts and wallets.
type EntityRepository interface {
	Create(ctx context.Context, e domain.BusinessEntity) error
	Get(ctx context.Context, householdID, id uuid.UUID) (domain.BusinessEntity, error)
	GetForUpdate(ctx context.Context, householdID, id uuid.UUID) (domain.BusinessEntity, error)
	List(ctx context.Context, householdID uuid.UUID) ([]domain.BusinessEntity, error)
	Update(ctx context.Context, e domain.BusinessEntity) error
	// Delete returns domain.ErrEntityHasStores if a store still refers to it.
	Delete(ctx context.Context, householdID, id uuid.UUID) error
	CountStores(ctx context.Context, householdID, id uuid.UUID) (int, error)

	BankAccounts(ctx context.Context, householdID, entityID uuid.UUID) ([]domain.BankAccount, error)
	BankAccountForUpdate(ctx context.Context, householdID, entityID, id uuid.UUID) (domain.BankAccount, error)
	CreateBankAccount(ctx context.Context, a domain.BankAccount) error
	SaveBankAccount(ctx context.Context, a domain.BankAccount) error

	Wallets(ctx context.Context, householdID, entityID uuid.UUID) ([]domain.Wallet, error)
	WalletForUpdate(ctx context.Context, householdID, entityID, id uuid.UUID) (domain.Wallet, error)
	CreateWallet(ctx context.Context, w domain.Wallet) error
	SaveWallet(ctx context.Context, w domain.Wallet) error
}

// StoreRepository stores stores.
type StoreRepository interface {
	Create(ctx context.Context, s domain.Store) error
	Get(ctx context.Context, householdID, id uuid.UUID) (domain.Store, error)
	GetForUpdate(ctx context.Context, householdID, id uuid.UUID) (domain.Store, error)
	Update(ctx context.Context, s domain.Store) error
	// CountOpen counts stores that are not closed (BR-27).
	CountOpen(ctx context.Context, householdID uuid.UUID) (int, error)
	// HouseholdOf finds the household of a store. Inside a user-scoped
	// transaction it only finds stores the user may enter (ADR-0005).
	HouseholdOf(ctx context.Context, storeID uuid.UUID) (uuid.UUID, error)
	// Visible lists every store RLS lets the transaction see; in a
	// user-scoped transaction, the stores the user may enter.
	Visible(ctx context.Context) ([]StoreSummary, error)
	// MarkCostingLocked sets costing_locked_at unless it is already set (BR-08).
	MarkCostingLocked(ctx context.Context, householdID, id uuid.UUID, at time.Time) error
	// MarkHasTransactions records the store's first transaction (BR-04).
	MarkHasTransactions(ctx context.Context, householdID, id uuid.UUID) error
	// AwaitingOptionSeeds lists the stores of every household, closed
	// ones aside, that never got sample option groups (M7 plan Q13). It
	// works in a transaction without a household.
	AwaitingOptionSeeds(ctx context.Context) ([]StoreTypeRef, error)
}

// StoreTypeRef names a store and the store type version it is pinned to.
type StoreTypeRef struct {
	HouseholdID, StoreID uuid.UUID
	TypeCode             string
	TypeVersion          int
}

// StoreSummary is what a store switcher shows.
type StoreSummary struct {
	ID, HouseholdID uuid.UUID
	Name            string
	Color           domain.Color
	Status          domain.StoreStatus
}

// CatalogSeeder loads sample data into the catalog of a new store (UC-06).
type CatalogSeeder interface {
	SeedCategories(ctx context.Context, householdID, storeID uuid.UUID, names []string) error
	// SeedOptionGroups loads sample option groups once per store, and
	// reports whether it did: a store seeded before gets nothing, even
	// with no groups left (M7 plan Q13).
	SeedOptionGroups(ctx context.Context, householdID, storeID uuid.UUID, groups []domain.OptionGroupSeed) (bool, error)
}

// StoreTypes are the store types of this build. *storetypes.Registry
// implements it.
type StoreTypes interface {
	Get(code string, version int) (domain.StoreType, bool)
	Latest(code string) (domain.StoreType, bool)
	Available() []domain.StoreType
}

// AuditLogger records sensitive actions (BR-26). *audit.Writer implements it.
type AuditLogger interface {
	Record(ctx context.Context, e audit.Entry) error
}
