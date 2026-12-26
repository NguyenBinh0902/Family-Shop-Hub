package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"familyshop-hub/internal/customer/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
)

// Errors returned by repositories.
var (
	ErrNotFound = errors.New("customer: not found")
	// ErrPhoneTaken: another customer of the household has the phone. The
	// transaction is spoiled when the database reported it (BR-20).
	ErrPhoneTaken = errors.New("customer: phone taken")
	// ErrDuplicate: a collection with the same id already exists. The
	// transaction is spoiled; the use case reads it again in a new one
	// (BR-17).
	ErrDuplicate = errors.New("customer: duplicate collection id")
)

// Repos are the repositories of one transaction (ADR-0004).
type Repos struct {
	Customers   CustomerRepository
	Receivables ReceivableRepository
	Collections CollectionRepository
	Stores      StoreInfo
	Purchases   Purchases
	Cash        Cashbook
	Audit       AuditLogger
}

// TxRunner opens transactions. *db.TxRunner[Repos] implements it.
type TxRunner interface {
	InTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
	InReadTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
}

// CustomerRepository stores customers.
type CustomerRepository interface {
	// Insert stores a customer, or returns ErrPhoneTaken.
	Insert(ctx context.Context, c domain.Customer) error
	// Get returns a customer of the household, or ErrNotFound.
	Get(ctx context.Context, householdID, id uuid.UUID) (domain.Customer, error)
	// GetByPhone returns the customer with the phone, or ErrNotFound.
	GetByPhone(ctx context.Context, householdID uuid.UUID, phone kernel.Phone) (domain.Customer, error)
	// Search lists customers of the household by name (Q7).
	Search(ctx context.Context, householdID, storeID uuid.UUID, f SearchFilter) ([]CustomerHit, error)
	// Update stores new details, or returns ErrPhoneTaken.
	Update(ctx context.Context, c domain.Customer) error
	// MarkHasTransactions records that the customer bought or owes
	// something, after which they are never deleted.
	MarkHasTransactions(ctx context.Context, householdID, id uuid.UUID) error
}

// SearchFilter selects a page of customers. A nil PhonePrefix and NamePart
// select every customer.
type SearchFilter struct {
	PhonePrefix *string // digits a phone starts with
	NamePart    *string // text an unaccented name contains
	Owing       bool    // only customers who owe something at the store
	After       *uuid.UUID
	Limit       int
}

// CustomerHit is a customer as a search lists them: nothing of other stores
// (BR-21).
type CustomerHit struct {
	ID    uuid.UUID
	Name  string
	Phone *kernel.Phone
	Debt  kernel.Money // left to pay at the store searched from
}

// ReceivableRepository stores debts.
type ReceivableRepository interface {
	Insert(ctx context.Context, r domain.Receivable) error
	// GetByOrderForUpdate returns the debt of an order locked until the
	// transaction ends, or ErrNotFound when it was not sold on credit.
	GetByOrderForUpdate(ctx context.Context, householdID, storeID, orderID uuid.UUID) (domain.Receivable, error)
	// Open lists a customer's open debts at a store, oldest first.
	Open(ctx context.Context, householdID, storeID, customerID uuid.UUID) ([]domain.Receivable, error)
	// OpenForUpdate is Open with the debts locked until the transaction
	// ends, so two collections queue (BR-22).
	OpenForUpdate(ctx context.Context, householdID, storeID, customerID uuid.UUID) ([]domain.Receivable, error)
	// Update stores what is left of a debt and how it ended.
	Update(ctx context.Context, r domain.Receivable) error
	// StoreSummary counts the store's customers in debt and what they owe.
	StoreSummary(ctx context.Context, householdID, storeID uuid.UUID) (DebtSummary, error)
	// DebtByStore returns what a customer owes at each store that has an
	// open debt.
	DebtByStore(ctx context.Context, householdID, customerID uuid.UUID) (map[uuid.UUID]kernel.Money, error)
}

// DebtSummary is what a store's customers owe (Q15).
type DebtSummary struct {
	CustomerCount int
	Total         kernel.Money
}

// CollectionRepository stores debt collections.
type CollectionRepository interface {
	// Insert stores a collection with its allocations, or returns
	// ErrDuplicate if its id is taken.
	Insert(ctx context.Context, c domain.Collection) error
	// Get returns a collection of the store, or ErrNotFound.
	Get(ctx context.Context, householdID, storeID, id uuid.UUID) (CollectionView, error)
}

// CollectionView is a stored collection with the names its receipt shows.
type CollectionView struct {
	domain.Collection
	CollectorName string
	Account       AccountLabel
	Customer      domain.Customer // filled by the use case
	Store         Store           // filled by the use case, for the header
}

// AccountLabel names the account money went to, as printed.
type AccountLabel struct{ Name, Last4 string }

// Store is what the customer context needs to know about a store.
type Store struct {
	Customers bool  // capability core.customer
	ReadOnly  error // why the store accepts no changes, or nil (BR-05)
	// Printed on a collection receipt.
	Name, Address, Phone string
}

// StoreName names a store of the household.
type StoreName struct {
	ID     uuid.UUID
	Name   string
	Closed bool
}

// PaymentAccount is an active bank account or wallet of the store's
// business entity. Method is the method it serves (M4 plan Q4).
type PaymentAccount struct {
	ID     uuid.UUID
	Method domain.Method
}

// StoreInfo is implemented by setup, which owns stores.
type StoreInfo interface {
	// Store returns a store of the household, or ErrNotFound.
	Store(ctx context.Context, householdID, storeID uuid.UUID) (Store, error)
	// Stores lists the stores of the household, closed ones included.
	Stores(ctx context.Context, householdID uuid.UUID) ([]StoreName, error)
	PaymentAccounts(ctx context.Context, householdID, storeID uuid.UUID) ([]PaymentAccount, error)
}

// Purchase is what a customer bought at one store: completed orders only.
type Purchase struct {
	OrderCount int
	Total      kernel.Money
}

// Purchases is implemented by sales, which owns orders.
type Purchases interface {
	// ByStore returns what the customer bought at each store; storeID
	// limits it to one store.
	ByStore(ctx context.Context, householdID, customerID uuid.UUID, storeID *uuid.UUID) (map[uuid.UUID]Purchase, error)
}

// CashEntry is the cash entry of a collection (BR-31).
type CashEntry struct {
	HouseholdID, StoreID uuid.UUID
	Amount               kernel.Money
	Method               domain.Method
	AccountID            *uuid.UUID
	CollectionID         uuid.UUID
	CreatedBy            uuid.UUID
}

// Cashbook is implemented by the cashbook context.
type Cashbook interface {
	// RecordCollection writes the INCOME entry of a debt collection.
	RecordCollection(ctx context.Context, e CashEntry) error
}

// AuditLogger records sensitive actions (BR-26). *audit.Writer implements it.
type AuditLogger interface {
	Record(ctx context.Context, e audit.Entry) error
}
