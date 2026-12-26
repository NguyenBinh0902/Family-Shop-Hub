package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"familyshop-hub/internal/cashbook/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
)

// Errors returned by repositories.
var (
	ErrNotFound = errors.New("cashbook: not found")
	// ErrDuplicate: an entry with the same id already exists. The
	// transaction is spoiled; the use case reads it again in a new one
	// (BR-17).
	ErrDuplicate = errors.New("cashbook: duplicate entry id")
)

// Repos are the repositories of one transaction (ADR-0004).
type Repos struct {
	Entries EntryRepository
	Stores  StoreInfo
	Audit   AuditLogger
}

// TxRunner opens transactions. *db.TxRunner[Repos] implements it.
type TxRunner interface {
	InTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
	InReadTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
}

// EntryWriter writes cash entries; it is all the Recorder needs.
type EntryWriter interface {
	// Insert stores an entry, or returns ErrDuplicate if its id is taken.
	Insert(ctx context.Context, e domain.Entry) error
}

// EntryRepository stores cash entries.
type EntryRepository interface {
	EntryWriter
	// Get returns an entry of the store with the names it shows, or
	// ErrNotFound.
	Get(ctx context.Context, householdID, storeID, id uuid.UUID) (EntryView, error)
	// Lock queues the adjustments of an entry until the transaction ends
	// and returns it as it is once its turn comes, or ErrNotFound (M5 plan
	// Q4).
	Lock(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.Entry, error)
	// Adjustments lists the adjustments of an entry, oldest first.
	Adjustments(ctx context.Context, householdID, storeID, id uuid.UUID) ([]EntryView, error)
	// List returns entries of the filter's days, newest first.
	List(ctx context.Context, householdID, storeID uuid.UUID, f BookFilter) ([]EntryView, error)
	// Totals sums income and expense of the filter's days, adjustments
	// included.
	Totals(ctx context.Context, householdID, storeID uuid.UUID, f BookFilter) (Totals, error)
}

// EntryView is a stored entry with the names a screen shows.
type EntryView struct {
	domain.Entry
	CreatedByName string
	Account       AccountLabel // only Get fills it
}

// AccountLabel names the account money went to or from.
type AccountLabel struct{ Name, Last4 string }

// BookFilter selects a page of the cash book (M5 plan Q12).
type BookFilter struct {
	From, To kernel.Date
	Category *domain.Category
	Before   *uuid.UUID // the cursor: the last id of the previous page
	Limit    int
}

// Totals are what came in and went out over a range of days.
type Totals struct {
	Income, Expense kernel.Money
}

// Store is what the cashbook needs to know about a store.
type Store struct {
	Cashbook bool  // capability core.cashbook
	ReadOnly error // why the store accepts no changes, or nil (BR-05)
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
	PaymentAccounts(ctx context.Context, householdID, storeID uuid.UUID) ([]PaymentAccount, error)
}

// AuditLogger records sensitive actions (BR-26). *audit.Writer implements it.
type AuditLogger interface {
	Record(ctx context.Context, e audit.Entry) error
}
