// Package app holds the setup use cases and the ports they need.
package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"familyshop-hub/internal/platform/audit"
	"familyshop-hub/internal/setup/domain"
)

// ErrNotFound is returned by repositories when a row does not exist.
var ErrNotFound = errors.New("setup: not found")

// Repos are the repositories of one transaction (ADR-0004).
type Repos struct {
	Entities   EntityRepository
	Households HouseholdGate
	Audit      AuditLogger
}

// TxRunner opens transactions. *db.TxRunner[Repos] implements it.
type TxRunner interface {
	InTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
	InReadTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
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

// AuditLogger records sensitive actions (BR-26). *audit.Writer implements it.
type AuditLogger interface {
	Record(ctx context.Context, e audit.Entry) error
}
