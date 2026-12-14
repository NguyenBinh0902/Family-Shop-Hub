package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
)

// Errors returned by repositories.
var (
	ErrNotFound = errors.New("inventory: not found")
	// ErrDuplicate: a document with the same id already exists. The
	// transaction is spoiled; the use case reads the document again in a
	// new one (Q7).
	ErrDuplicate = errors.New("inventory: duplicate document id")
)

// Repos are the repositories of one transaction (ADR-0004).
type Repos struct {
	Suppliers SupplierRepository
	Receipts  ReceiptRepository
	Stock     StockRepository
	Products  ProductCatalog
	Stores    StoreInfo
	Cash      CashRecorder
}

// TxRunner opens transactions. *db.TxRunner[Repos] implements it.
type TxRunner interface {
	InTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
	InReadTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
}

// Store is what inventory needs to know about a store.
type Store struct {
	QuantityStock      bool  // capability inv.quantity
	AllowNegativeStock bool  // BR-13
	ReadOnly           error // why the store accepts no changes, or nil (BR-05)
}

// PaymentAccount is an active bank account or wallet of the store's
// business entity (Q23). Method is the payment method it serves.
type PaymentAccount struct {
	ID     uuid.UUID
	Method domain.PaymentMethod
	Name   string
	Last4  string
}

// StoreInfo is implemented by setup, which owns stores.
type StoreInfo interface {
	// Store returns a store of the household, or ErrNotFound.
	Store(ctx context.Context, householdID, storeID uuid.UUID) (Store, error)
	PaymentAccounts(ctx context.Context, householdID, storeID uuid.UUID) ([]PaymentAccount, error)
	MarkCostingLocked(ctx context.Context, householdID, storeID uuid.UUID, at time.Time) error // BR-08
	MarkHasTransactions(ctx context.Context, householdID, storeID uuid.UUID) error             // BR-04
}

// Product is what inventory needs to know about a product.
type Product struct {
	ID            uuid.UUID
	Name          string
	Unit          string
	QuantityStock bool // stock tracking QUANTITY
}

// ProductCatalog is implemented by catalog, which owns products.
type ProductCatalog interface {
	// Products returns the products of the store among ids, by id; ids of
	// other stores are absent.
	Products(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]Product, error)
	MarkHaveTransactions(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) error // BR-06
}

// PurchasePayment is the cash entry of a purchase receipt (BR-32).
type PurchasePayment struct {
	HouseholdID, StoreID, ReceiptID uuid.UUID
	Amount                          kernel.Money
	Method                          domain.PaymentMethod
	AccountID                       *uuid.UUID
	CreatedBy                       uuid.UUID
}

// CashRecorder is implemented by cashbook, which owns cash entries.
type CashRecorder interface {
	RecordPurchasePayment(ctx context.Context, p PurchasePayment) error
}

// SupplierRepository stores the household's suppliers.
type SupplierRepository interface {
	Create(ctx context.Context, s domain.Supplier) error
	Get(ctx context.Context, householdID, id uuid.UUID) (domain.Supplier, error)
	// List returns suppliers by name; q, when not empty, matches the name
	// ignoring case and accents, or the phone.
	List(ctx context.Context, householdID uuid.UUID, q string) ([]domain.Supplier, error)
}

// StockRepository stores stock levels and movements.
type StockRepository interface {
	// Lock returns the stock levels of the products, locked until the
	// transaction ends, creating missing ones at zero. Products are locked
	// in id order so that two transactions cannot deadlock.
	Lock(ctx context.Context, householdID, storeID uuid.UUID, productIDs []uuid.UUID, now time.Time) (map[uuid.UUID]*domain.StockLevel, error)
	Save(ctx context.Context, householdID, storeID uuid.UUID, levels map[uuid.UUID]*domain.StockLevel, now time.Time) error
	AddMovements(ctx context.Context, householdID, storeID uuid.UUID, moves []domain.Movement) error
}

// ReceiptView is a stored receipt with the names a screen shows.
type ReceiptView struct {
	domain.ReceiptState
	SupplierName string
	// Products has the name and unit of each line's product, in line
	// order. A list of receipts leaves both Lines and Products empty.
	Products []LineProduct
}

// LineProduct names the product of a receipt line.
type LineProduct struct{ Name, Unit string }

// ReceiptFilter selects a page of receipts, newest first.
type ReceiptFilter struct {
	CreatedBy *uuid.UUID // only this user's receipts (staff, Q25)
	Before    *uuid.UUID // the cursor: the last id of the previous page
	Limit     int
}

// ReceiptRepository stores purchase receipts.
type ReceiptRepository interface {
	// Create stores a receipt with its lines, or returns ErrDuplicate if
	// its id is taken.
	Create(ctx context.Context, r domain.PurchaseReceipt) error
	Get(ctx context.Context, householdID, storeID, id uuid.UUID) (ReceiptView, error)
	List(ctx context.Context, householdID, storeID uuid.UUID, f ReceiptFilter) ([]ReceiptView, error)
}
