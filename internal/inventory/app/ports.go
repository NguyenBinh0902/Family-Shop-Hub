package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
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
	Counts    StockCountRepository
	Stock     StockRepository
	Serials   SerialRepository
	Products  ProductCatalog
	Stores    StoreInfo
	Cash      CashRecorder
	Sales     Sales
	Audit     AuditLogger
}

// TxRunner opens transactions. *db.TxRunner[Repos] implements it.
type TxRunner interface {
	InTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
	InReadTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
}

// Store is what inventory needs to know about a store.
type Store struct {
	QuantityStock      bool  // capability inv.quantity
	SerialStock        bool  // capability inv.serial (M6)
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
	SerialStock   bool // stock tracking SERIAL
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
	// OrderMoves returns the counted stock and ingredients order orderID
	// took, one entry per movement, serial units aside (UC-20).
	OrderMoves(ctx context.Context, householdID, storeID, orderID uuid.UUID) ([]RestoreLine, error)
	// List returns the QUANTITY products of the store with their stock,
	// by name; lowOnly keeps those running low (UC-15).
	List(ctx context.Context, householdID, storeID uuid.UUID, lowOnly bool) ([]StockItem, error)
	// CountLow counts the products List(lowOnly = true) returns.
	CountLow(ctx context.Context, householdID, storeID uuid.UUID) (int, error)
}

// SerialMatch is a unit of the household that holds a serial.
type SerialMatch struct {
	Serial  kernel.Serial
	Status  domain.SerialStatus
	StoreID uuid.UUID
}

// SerialRepository stores serial units (UC-13, M6).
type SerialRepository interface {
	// Insert stores new units, or returns ErrSerialTaken when one of their
	// serials is already in the household's stock (BR-11).
	Insert(ctx context.Context, units []domain.SerialUnit) error
	// Find returns every unit of the household with one of the serials, in
	// stock or not, newest first for each serial.
	Find(ctx context.Context, householdID uuid.UUID, serials []kernel.Serial) ([]SerialMatch, error)
	// Lock returns the store's units among ids, by id, locked until the
	// transaction ends, in id order; ids of other stores are absent.
	Lock(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]domain.SerialUnit, error)
	Update(ctx context.Context, u domain.SerialUnit) error
	// ListProduct returns up to limit units of a product of the store, by
	// serial; status nil means all.
	ListProduct(ctx context.Context, householdID, storeID, productID uuid.UUID, status *domain.SerialStatus, limit int) ([]domain.SerialUnit, error)
	// Counts returns the units in stock and held of every serial product
	// of the store that has any.
	Counts(ctx context.Context, householdID, storeID uuid.UUID) (map[uuid.UUID]SerialCount, error)
	// Stock returns every SERIAL product of the store with its units, by
	// name, as stock items (M6 plan Q8).
	Stock(ctx context.Context, householdID, storeID uuid.UUID) ([]StockItem, error)
	// Lookup returns every unit of the household that held serial, newest
	// first, of one store unless storeID is nil (UC-25).
	Lookup(ctx context.Context, householdID uuid.UUID, serial kernel.Serial, storeID *uuid.UUID) ([]LookupUnit, error)
}

// LookupUnit is a unit found by the warranty lookup, with its product and
// store named.
type LookupUnit struct {
	domain.SerialUnitState
	ProductName, StoreName string
}

// SoldOrder names the order that sold a unit.
type SoldOrder struct {
	Number                      string
	CustomerName, CustomerPhone string
}

// Hold is the active deposit holding a unit.
type Hold struct {
	DepositID                   uuid.UUID
	Amount                      kernel.Money
	CustomerName, CustomerPhone string
}

// Sales is implemented by sales, which owns orders and deposits.
type Sales interface {
	Orders(ctx context.Context, householdID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]SoldOrder, error)
	Holds(ctx context.Context, householdID uuid.UUID, unitIDs []uuid.UUID) (map[uuid.UUID]Hold, error)
}

// SerialCount is the stock of a serial product: its units in stock, held
// by deposits, and their cost.
type SerialCount struct {
	InStock, Reserved int
	Value             kernel.Money
}

// ErrSerialTaken reports a serial already in the household's stock
// (BR-11), found by the unique index when two receipts raced.
var ErrSerialTaken = errors.New("inventory: serial in stock")

// StockItem is one line of the stock screen (UC-15). A product never
// received has OnHand 0 and no AvgCost (Q22).
type StockItem struct {
	ProductID  uuid.UUID
	Name       string
	Unit       string
	CategoryID *uuid.UUID
	Active     bool
	MinStock   *kernel.Quantity // nil: no low-stock warning
	OnHand     kernel.Quantity
	AvgCost    *kernel.Money // removed for users without cost.view (Q13)
	// Serial is the units of a serial product, nil for a quantity one;
	// OnHand is then its units in stock (M6 plan Q8).
	Serial *SerialCount
}

// Low reports whether the product is running low: on sale, with a
// threshold, at or below it (UC-15).
func (i StockItem) Low() bool {
	return i.Active && i.MinStock != nil && i.OnHand <= *i.MinStock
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

// StockCountView is a stored stock count with the names a screen shows.
type StockCountView struct {
	domain.CountState
	// Products names the product of each line, in line order. A list of
	// counts leaves both Lines and Products empty.
	Products []LineProduct
}

// StockCountRepository stores stock counts.
type StockCountRepository interface {
	// Create stores a count with its lines, or returns ErrDuplicate if its
	// id is taken.
	Create(ctx context.Context, c domain.StockCount) error
	Get(ctx context.Context, householdID, storeID, id uuid.UUID) (StockCountView, error)
	// List returns up to limit counts older than before (nil: the newest).
	List(ctx context.Context, householdID, storeID uuid.UUID, before *uuid.UUID, limit int) ([]StockCountView, error)
}

// AuditLogger records sensitive actions (BR-26). *audit.Writer implements it.
type AuditLogger interface {
	Record(ctx context.Context, e audit.Entry) error
}
