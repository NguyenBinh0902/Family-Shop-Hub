package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
	"familyshop-hub/internal/platform/tenant"
	"familyshop-hub/internal/sales/domain"
)

// Errors returned by repositories.
var (
	ErrNotFound = errors.New("sales: not found")
	// ErrDuplicate: an order with the same id already exists. The
	// transaction is spoiled; the use case reads the order again in a new
	// one (BR-17).
	ErrDuplicate = errors.New("sales: duplicate order id")
)

// Repos are the repositories of one transaction (ADR-0004).
type Repos struct {
	Orders    OrderRepository
	Stores    StoreInfo
	Products  ProductInfo
	Stock     Stock
	Customers Customers
	Deposits  DepositRepository
	Tables    TableRepository
	Open      OpenOrderRepository
	Cash      Cash
	Audit     AuditLogger
}

// TxRunner opens transactions. *db.TxRunner[Repos] implements it.
type TxRunner interface {
	InTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
	InReadTx(ctx context.Context, householdID uuid.UUID, fn func(context.Context, Repos) error) error
}

// Store is what sales needs to know about a store.
type Store struct {
	POS                bool  // capability core.pos
	Deposits           bool  // capability serial.deposit (UC-19)
	Tables             bool  // capability fnb.table (UC-17)
	AllowNegativeStock bool  // BR-13, shown by the till
	StaffDiscountCap   int   // percent (Q8)
	ReadOnly           error // why the store accepts no changes, or nil (BR-05)
	// Printed on the invoice (UC-21).
	Name, Address, Phone string
}

// PaymentAccount is an active bank account or wallet of the store's
// business entity. Method is the payment method it serves (Q4).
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
	MarkHasTransactions(ctx context.Context, householdID, storeID uuid.UUID) error // BR-04
}

// ProductInfo is implemented by catalog, which owns products.
type ProductInfo interface {
	// Products returns the products of the store among ids, by id, with
	// their option groups (UC-10) and recipes as they are now (UC-11); ids
	// of other stores are absent.
	Products(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]domain.Product, error)
	MarkHaveTransactions(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) error // BR-06
	// MarkOptionsUsed records that an order took the options, which are
	// archived instead of deleted from then on (M7 plan Q5).
	MarkOptionsUsed(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) error
	// OptionIngredients returns what each option among ids takes from
	// stock as it is now, archived options included (M7 plan Q8).
	OptionIngredients(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID][]domain.Ingredient, error)
	// Menu returns the store's categories in display order and the
	// products the till sells, by name (Q9, Q17).
	Menu(ctx context.Context, householdID, storeID uuid.UUID) (Menu, error)
}

// Menu is what the till offers.
type Menu struct {
	Categories []MenuCategory
	Products   []MenuProduct
}

// MenuCategory is a category of the till's menu.
type MenuCategory struct {
	ID   uuid.UUID
	Name string
}

// MenuProduct is a product the till sells.
type MenuProduct struct {
	domain.Product
	CategoryID *uuid.UUID
}

// StockLine is an order line that takes counted stock.
type StockLine struct {
	LineNo    int
	ProductID uuid.UUID
	Quantity  kernel.Quantity
}

// StockCosts is what Consume took: the cost of each QUANTITY line, by line
// number, and the average cost of each need's ingredient, in need order.
type StockCosts struct {
	Lines       map[int]domain.LineCost
	Ingredients []domain.LineCost
}

// Stock is implemented by inventory, which owns stock. It runs on the
// order's transaction, so stock and order commit together.
type Stock interface {
	// Consume takes the lines and the ingredients their servings need out
	// of stock (BR-14), locking every stock level at once, and returns
	// what they cost (BR-10, BR-28). When the store refuses to sell without
	// stock and some lack it, nothing changes and the error is BR-13 with a
	// field error per order line short of stock or of an ingredient.
	Consume(ctx context.Context, scope tenant.Scope, orderID uuid.UUID, lines []StockLine, needs []domain.IngredientNeed) (StockCosts, error)
	// RestoreOrder puts back what a cancelled order took as counted stock
	// and as ingredients, each at the cost it was taken at (BR-15, UC-20).
	RestoreOrder(ctx context.Context, scope tenant.Scope, orderID, reversalID uuid.UUID) error
	// Levels returns the stock of the store's QUANTITY products, and the
	// units in stock of its serial products.
	Levels(ctx context.Context, scope tenant.Scope) (map[uuid.UUID]kernel.Quantity, error)
	// TakeSerials locks the units an order sells and returns each line's
	// serial and cost (BR-09, BR-10). A unit not in stock, or held by a
	// deposit the line does not take off, is BR-11 on that line and
	// nothing changes (UC-18).
	TakeSerials(ctx context.Context, scope tenant.Scope, lines []SerialLine) (map[int]domain.SerialCost, error)
	// SellSerials marks the units sold once the order is written (BR-37).
	SellSerials(ctx context.Context, scope tenant.Scope, orderID uuid.UUID, lines []SoldSerial) error
	// UnsellSerials puts the units of a cancelled order back, held again by
	// the deposit the order took off for them, if any (UC-20).
	UnsellSerials(ctx context.Context, scope tenant.Scope, orderID, reversalID uuid.UUID, lines []UnsoldSerial) error
	// SerialUnit locks a unit of the store until the transaction ends, or
	// returns ErrNotFound (UC-19).
	SerialUnit(ctx context.Context, scope tenant.Scope, unitID uuid.UUID) (HeldUnit, error)
	// ReserveSerial holds a unit in stock for a deposit; a unit not in
	// stock is BR-11.
	ReserveSerial(ctx context.Context, scope tenant.Scope, unitID, depositID uuid.UUID) error
	// ReleaseSerial lets the unit of a cancelled deposit go back to stock.
	ReleaseSerial(ctx context.Context, scope tenant.Scope, unitID, depositID uuid.UUID) error
}

// HeldUnit is what a deposit needs of its unit.
type HeldUnit struct {
	ProductID uuid.UUID
	Serial    kernel.Serial
}

// DepositView is a stored deposit with what its receipt prints (UC-19).
type DepositView struct {
	domain.DepositState
	CustomerName       string
	CustomerPhone      string
	Serial             kernel.Serial
	ProductID          uuid.UUID
	ProductName        string
	SellPrice          kernel.Money // of the product now
	CreatedByName      string
	CancelledByName    string
	AppliedOrderNumber string
	Account            AccountLabel // where the money came in, if not cash
	RefundAccount      AccountLabel
	Store              Store // filled by the use case
}

// DepositItem is a deposit in the list.
type DepositItem struct {
	ID, CustomerID, SerialUnitID uuid.UUID
	Amount                       kernel.Money
	Status                       domain.DepositStatus
	CreatedAt                    time.Time
	AppliedOrderID               *uuid.UUID
	CustomerName, CustomerPhone  string
	Serial                       kernel.Serial
	ProductName                  string
}

// DepositFilter selects a page of deposits, newest first.
type DepositFilter struct {
	Status *domain.DepositStatus
	Before *uuid.UUID
	Limit  int
}

// DepositSummary is what the store holds in deposits (M6 plan Q2).
type DepositSummary struct {
	Count int
	Total kernel.Money
}

// DepositRepository stores deposits.
type DepositRepository interface {
	// Insert stores a new deposit, or returns ErrDuplicate if its id is taken.
	Insert(ctx context.Context, d domain.Deposit) error
	// Get returns a deposit of the store, or ErrNotFound.
	Get(ctx context.Context, householdID, storeID, id uuid.UUID) (DepositView, error)
	// Lock returns the store's deposits among ids, locked until the
	// transaction ends, in id order; others are absent.
	Lock(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]domain.Deposit, error)
	Update(ctx context.Context, d domain.Deposit) error
	List(ctx context.Context, householdID, storeID uuid.UUID, f DepositFilter) ([]DepositItem, error)
	Summary(ctx context.Context, householdID, storeID uuid.UUID) (DepositSummary, error)
}

// DepositCash is a cash entry of a deposit: money in when taken, out when
// refunded (UC-19, BR-30).
type DepositCash struct {
	HouseholdID, StoreID, DepositID uuid.UUID
	Amount                          kernel.Money
	Method                          domain.PaymentMethod
	AccountID                       *uuid.UUID
	CreatedBy                       uuid.UUID
}

// Cash is implemented by cashbook, which owns cash entries. It runs on the
// deposit's transaction.
type Cash interface {
	RecordDeposit(ctx context.Context, e DepositCash) error // DEPOSIT_RECEIVED, not revenue (BR-30)
	RecordRefund(ctx context.Context, e DepositCash) error  // DEPOSIT_REFUND
}

// SerialLine is a unit an order sells, with the deposit it takes off for it.
type SerialLine struct {
	LineNo    int
	ProductID uuid.UUID
	UnitID    uuid.UUID
	DepositID *uuid.UUID
}

// SoldSerial is a unit sold on its line, with its warranty end (BR-12).
type SoldSerial struct {
	SerialLine
	WarrantyUntil *kernel.Date
}

// UnsoldSerial is a unit of a cancelled order going back.
type UnsoldSerial struct {
	UnitID    uuid.UUID
	UnitCost  kernel.Money // the order line's snapshot
	DepositID *uuid.UUID
}

// Customers is implemented by the customer context, which owns customers
// and their debts. It runs on the order's transaction, so the debt and the
// order commit together (ADR-0004).
type Customers interface {
	// Customer returns a customer of the household, or ErrNotFound.
	Customer(ctx context.Context, householdID, id uuid.UUID) (domain.Customer, error)
	// RecordSale records that the order's customer bought it and opens its
	// debt when debt > 0 (M5 plan Q1).
	RecordSale(ctx context.Context, o domain.OrderState, debt kernel.Money) error
	// VoidSale voids the debt of a cancelled order, if it has one. Once
	// part of it was collected it returns domain.ErrDebtCollected and
	// changes nothing (M5 plan Q9).
	VoidSale(ctx context.Context, householdID, storeID, orderID uuid.UUID) error
}

// TableOrder is the open order on a table, as the table screen shows it.
type TableOrder struct {
	ID       uuid.UUID
	Version  int
	OpenedAt time.Time
	Total    kernel.Money // before any discount
}

// TableView is a table with its open order, if any (UC-17).
type TableView struct {
	domain.DiningTable
	Order *TableOrder
}

// TableRepository stores dining tables (UC-17).
type TableRepository interface {
	// List returns the store's tables in display order, archived ones
	// only when asked.
	List(ctx context.Context, householdID, storeID uuid.UUID, withArchived bool) ([]TableView, error)
	Get(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.DiningTable, error)
	// GetForUpdate locks the table: opening an order on it, moving one to
	// it and archiving it take turns (Q10).
	GetForUpdate(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.DiningTable, error)
	NextSortOrder(ctx context.Context, householdID, storeID uuid.UUID) (int, error)
	// Insert and Update return domain.ErrTableNameTaken for the name of
	// another active table.
	Insert(ctx context.Context, t domain.DiningTable) error
	Update(ctx context.Context, t domain.DiningTable) error
}

// OpenOrderSummary is an open order in the list of a store (UC-17).
type OpenOrderSummary struct {
	ID                   uuid.UUID
	TableID              *uuid.UUID
	TableName            string
	Version              int
	LineCount            int
	Total                kernel.Money
	CreatedAt, UpdatedAt time.Time
}

// OpenOrderRepository stores open orders (UC-17, ADR-0006).
type OpenOrderRepository interface {
	Get(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.OpenOrder, error)
	// GetForUpdate locks the order: every change and paying it take turns.
	GetForUpdate(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.OpenOrder, error)
	// OfTable returns the table's open order, or ErrNotFound.
	OfTable(ctx context.Context, householdID, storeID, tableID uuid.UUID) (domain.OpenOrder, error)
	List(ctx context.Context, householdID, storeID uuid.UUID) ([]OpenOrderSummary, error)
	Count(ctx context.Context, householdID, storeID uuid.UUID) (int, error)
	// Insert returns ErrDuplicate when the id or the table already has an
	// open order.
	Insert(ctx context.Context, o domain.OpenOrder) error
	// Update saves the order changed from version read.
	Update(ctx context.Context, o domain.OpenOrder, read int) error
	Delete(ctx context.Context, householdID, storeID, id uuid.UUID) error
}

// AccountLabel names the account a payment went to, as printed.
type AccountLabel struct{ Name, Last4 string }

// ReversalView is the cancellation of an order, as shown.
type ReversalView struct {
	Reason          string
	Total           kernel.Money
	CancelledByName string
}

// OrderView is a stored order with the names a screen and an invoice show.
type OrderView struct {
	domain.OrderState
	SellerName string
	// Accounts labels the account of each payment, in payment order; empty
	// labels for payments without one.
	Accounts []AccountLabel
	Reversal *ReversalView // nil unless cancelled
	Store    Store         // filled by the use case, for the invoice header
}

// OrderRepository stores orders.
type OrderRepository interface {
	// NextNumber takes the next sequence number of the store's business
	// day. The counter stays locked until the transaction ends, which also
	// queues orders of the store (Q11).
	NextNumber(ctx context.Context, householdID, storeID uuid.UUID, day kernel.Date) (int, error)
	// Insert stores an order with its lines and payments, or returns
	// ErrDuplicate if its id is taken.
	Insert(ctx context.Context, o domain.Order) error
	// Get returns an order of the store with its lines and payments, or
	// ErrNotFound. Line tracking is not stored and is left unknown.
	Get(ctx context.Context, householdID, storeID, id uuid.UUID) (OrderView, error)
	// GetForUpdate returns an order with its lines, without payments,
	// locked until the transaction ends, or ErrNotFound (Q12).
	GetForUpdate(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.Order, error)
	// Cancel stores the reversal and the order's cancellation (BR-15).
	Cancel(ctx context.Context, cancelled domain.Order, r domain.Reversal) error
	// List returns orders without lines or payments, newest first.
	List(ctx context.Context, householdID, storeID uuid.UUID, f OrderFilter) ([]OrderView, error)
	// ListByCustomer returns a customer's orders at the store without
	// lines or payments, newest first (UC-23).
	ListByCustomer(ctx context.Context, householdID, storeID, customerID uuid.UUID, before *uuid.UUID, limit int) ([]OrderView, error)
	// Purchases sums a customer's completed orders per store; storeID
	// limits it to one store (UC-23).
	Purchases(ctx context.Context, householdID, customerID uuid.UUID, storeID *uuid.UUID) (map[uuid.UUID]Purchase, error)
}

// Purchase is what a customer bought at one store: completed orders only,
// a cancelled one counts for nothing (UC-23).
type Purchase struct {
	OrderCount int
	Total      kernel.Money
}

// OrderFilter selects a page of one business day's orders (Q16).
type OrderFilter struct {
	Day       kernel.Date
	Status    *domain.Status
	CreatedBy *uuid.UUID // only this user's orders (staff, Q2)
	Before    *uuid.UUID // the cursor: the last id of the previous page
	Limit     int
}

// InvoiceIssuer issues the electronic invoice of a completed order
// (TAX-04). It is called after commit; the MVP's does nothing.
type InvoiceIssuer interface {
	Issue(ctx context.Context, o domain.OrderState) error
}

// AuditLogger records sensitive actions (BR-26). *audit.Writer implements it.
type AuditLogger interface {
	Record(ctx context.Context, e audit.Entry) error
}
