// Package postgres implements the customer repositories with sqlc.
package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"familyshop-hub/internal/customer/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/customer/app"
	"familyshop-hub/internal/customer/domain"
	"familyshop-hub/internal/kernel"
)

// Constraint names from db/migrations, turned into the errors use cases
// expect.
var constraintErrors = map[string]error{
	"customers_phone":       app.ErrPhoneTaken,
	"debt_collections_pkey": app.ErrDuplicate,
}

func wrap(op string, err error) error {
	var pgErr *pgconn.PgError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("%s: %w", op, app.ErrNotFound)
	case errors.As(err, &pgErr) && constraintErrors[pgErr.ConstraintName] != nil:
		return fmt.Errorf("%s: %w", op, constraintErrors[pgErr.ConstraintName])
	default:
		return fmt.Errorf("%s: %w", op, err)
	}
}

var (
	receivableCode = map[domain.ReceivableStatus]string{
		domain.ReceivableOpen: "OPEN", domain.ReceivablePaid: "PAID", domain.ReceivableVoided: "VOIDED",
	}
	methodCode = map[domain.Method]string{
		domain.MethodCash: "CASH", domain.MethodBankTransfer: "BANK_TRANSFER", domain.MethodEWallet: "EWALLET",
	}
)

// decode looks a database code up in a code table.
func decode[K comparable](codes map[K]string, code string) (K, error) {
	for k, c := range codes {
		if c == code {
			return k, nil
		}
	}
	var zero K
	return zero, fmt.Errorf("unknown code %q", code)
}

func phoneText(p *kernel.Phone) *string {
	if p == nil {
		return nil
	}
	s := p.String()
	return &s
}

func phoneOf(s *string) *kernel.Phone {
	if s == nil {
		return nil
	}
	p := kernel.Phone(*s)
	return &p
}

// Customers stores customers.
type Customers struct{ q *sqlcgen.Queries }

// NewCustomers returns Customers on a transaction.
func NewCustomers(tx pgx.Tx) Customers { return Customers{sqlcgen.New(tx)} }

func customerOf(c sqlcgen.Customer) domain.Customer {
	return domain.Customer{
		ID: c.ID, HouseholdID: c.HouseholdID, Name: c.Name, Phone: phoneOf(c.Phone), Note: c.Note,
		HasTransactions: c.HasTransactions, CreatedInStoreID: c.CreatedInStoreID, CreatedBy: c.CreatedBy,
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

// Insert implements app.CustomerRepository.
func (r Customers) Insert(ctx context.Context, c domain.Customer) error {
	return wrap("insert customer", r.q.InsertCustomer(ctx, sqlcgen.InsertCustomerParams{
		ID: c.ID, HouseholdID: c.HouseholdID, Name: c.Name, Phone: phoneText(c.Phone), Note: c.Note,
		CreatedInStoreID: c.CreatedInStoreID, CreatedBy: c.CreatedBy, CreatedAt: c.CreatedAt,
	}))
}

// Get implements app.CustomerRepository.
func (r Customers) Get(ctx context.Context, householdID, id uuid.UUID) (domain.Customer, error) {
	c, err := r.q.GetCustomer(ctx, sqlcgen.GetCustomerParams{HouseholdID: householdID, ID: id})
	if err != nil {
		return domain.Customer{}, wrap("get customer", err)
	}
	return customerOf(c), nil
}

// GetByPhone implements app.CustomerRepository.
func (r Customers) GetByPhone(ctx context.Context, householdID uuid.UUID, phone kernel.Phone) (domain.Customer, error) {
	c, err := r.q.GetCustomerByPhone(ctx, sqlcgen.GetCustomerByPhoneParams{HouseholdID: householdID, Phone: phoneText(&phone)})
	if err != nil {
		return domain.Customer{}, wrap("get customer by phone", err)
	}
	return customerOf(c), nil
}

// Search implements app.CustomerRepository.
func (r Customers) Search(ctx context.Context, householdID, storeID uuid.UUID, f app.SearchFilter) ([]app.CustomerHit, error) {
	rows, err := r.q.SearchCustomers(ctx, sqlcgen.SearchCustomersParams{
		HouseholdID: householdID, StoreID: storeID, PhonePrefix: f.PhonePrefix, NamePart: f.NamePart, Owing: f.Owing,
		After: f.After, RowLimit: int32(f.Limit), //nolint:gosec // limits are checked by the use case
	})
	if err != nil {
		return nil, wrap("search customers", err)
	}
	out := make([]app.CustomerHit, 0, len(rows))
	for _, h := range rows {
		out = append(out, app.CustomerHit{ID: h.ID, Name: h.Name, Phone: phoneOf(h.Phone), Debt: kernel.Money(h.Debt)})
	}
	return out, nil
}

// Update implements app.CustomerRepository.
func (r Customers) Update(ctx context.Context, c domain.Customer) error {
	n, err := r.q.UpdateCustomer(ctx, sqlcgen.UpdateCustomerParams{
		HouseholdID: c.HouseholdID, ID: c.ID, Name: c.Name, Phone: phoneText(c.Phone), Note: c.Note, UpdatedAt: c.UpdatedAt,
	})
	if err != nil {
		return wrap("update customer", err)
	}
	if n != 1 {
		return fmt.Errorf("update customer %s: %w", c.ID, app.ErrNotFound)
	}
	return nil
}

// MarkHasTransactions implements app.CustomerRepository.
func (r Customers) MarkHasTransactions(ctx context.Context, householdID, id uuid.UUID) error {
	return wrap("mark customer", r.q.MarkCustomerHasTransactions(ctx, sqlcgen.MarkCustomerHasTransactionsParams{
		HouseholdID: householdID, ID: id,
	}))
}

// Receivables stores debts.
type Receivables struct{ q *sqlcgen.Queries }

// NewReceivables returns Receivables on a transaction.
func NewReceivables(tx pgx.Tx) Receivables { return Receivables{sqlcgen.New(tx)} }

func receivableOf(r sqlcgen.Receivable) (domain.Receivable, error) {
	status, err := decode(receivableCode, r.Status)
	if err != nil {
		return domain.Receivable{}, fmt.Errorf("receivable %s: %w", r.ID, err)
	}
	return domain.Receivable{
		ID: r.ID, HouseholdID: r.HouseholdID, StoreID: r.StoreID, CustomerID: r.CustomerID, OrderID: r.OrderID,
		OrderNumber: r.OrderNumber, Original: kernel.Money(r.OriginalAmount), Remaining: kernel.Money(r.RemainingAmount),
		Status: status, CreatedAt: r.CreatedAt, ClosedAt: r.ClosedAt,
	}, nil
}

func receivablesOf(rows []sqlcgen.Receivable) ([]domain.Receivable, error) {
	out := make([]domain.Receivable, 0, len(rows))
	for _, row := range rows {
		r, err := receivableOf(row)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// Insert implements app.ReceivableRepository.
func (r Receivables) Insert(ctx context.Context, d domain.Receivable) error {
	return wrap("insert receivable", r.q.InsertReceivable(ctx, sqlcgen.InsertReceivableParams{
		ID: d.ID, HouseholdID: d.HouseholdID, StoreID: d.StoreID, CustomerID: d.CustomerID, OrderID: d.OrderID,
		OrderNumber: d.OrderNumber, Amount: int64(d.Original), CreatedAt: d.CreatedAt,
	}))
}

// GetByOrderForUpdate implements app.ReceivableRepository.
func (r Receivables) GetByOrderForUpdate(ctx context.Context, householdID, storeID, orderID uuid.UUID) (domain.Receivable, error) {
	row, err := r.q.GetReceivableByOrderForUpdate(ctx, sqlcgen.GetReceivableByOrderForUpdateParams{
		HouseholdID: householdID, StoreID: storeID, OrderID: orderID,
	})
	if err != nil {
		return domain.Receivable{}, wrap("get receivable", err)
	}
	return receivableOf(row)
}

// Open implements app.ReceivableRepository.
func (r Receivables) Open(ctx context.Context, householdID, storeID, customerID uuid.UUID) ([]domain.Receivable, error) {
	rows, err := r.q.ListOpenReceivables(ctx, sqlcgen.ListOpenReceivablesParams{
		HouseholdID: householdID, StoreID: storeID, CustomerID: customerID,
	})
	if err != nil {
		return nil, wrap("list receivables", err)
	}
	return receivablesOf(rows)
}

// OpenForUpdate implements app.ReceivableRepository.
func (r Receivables) OpenForUpdate(ctx context.Context, householdID, storeID, customerID uuid.UUID) ([]domain.Receivable, error) {
	rows, err := r.q.ListOpenReceivablesForUpdate(ctx, sqlcgen.ListOpenReceivablesForUpdateParams{
		HouseholdID: householdID, StoreID: storeID, CustomerID: customerID,
	})
	if err != nil {
		return nil, wrap("lock receivables", err)
	}
	return receivablesOf(rows)
}

// Update implements app.ReceivableRepository.
func (r Receivables) Update(ctx context.Context, d domain.Receivable) error {
	return wrap("update receivable", r.q.UpdateReceivable(ctx, sqlcgen.UpdateReceivableParams{
		HouseholdID: d.HouseholdID, ID: d.ID, RemainingAmount: int64(d.Remaining), Status: receivableCode[d.Status],
		ClosedAt: d.ClosedAt,
	}))
}

// StoreSummary implements app.ReceivableRepository.
func (r Receivables) StoreSummary(ctx context.Context, householdID, storeID uuid.UUID) (app.DebtSummary, error) {
	row, err := r.q.StoreDebtSummary(ctx, sqlcgen.StoreDebtSummaryParams{HouseholdID: householdID, StoreID: storeID})
	if err != nil {
		return app.DebtSummary{}, wrap("debt summary", err)
	}
	return app.DebtSummary{CustomerCount: int(row.CustomerCount), Total: kernel.Money(row.Total)}, nil
}

// DebtByStore implements app.ReceivableRepository.
func (r Receivables) DebtByStore(ctx context.Context, householdID, customerID uuid.UUID) (map[uuid.UUID]kernel.Money, error) {
	rows, err := r.q.CustomerDebtByStore(ctx, sqlcgen.CustomerDebtByStoreParams{HouseholdID: householdID, CustomerID: customerID})
	if err != nil {
		return nil, wrap("debt by store", err)
	}
	out := make(map[uuid.UUID]kernel.Money, len(rows))
	for _, row := range rows {
		out[row.StoreID] = kernel.Money(row.Debt)
	}
	return out, nil
}

// Collections stores debt collections.
type Collections struct{ q *sqlcgen.Queries }

// NewCollections returns Collections on a transaction.
func NewCollections(tx pgx.Tx) Collections { return Collections{sqlcgen.New(tx)} }

// Insert implements app.CollectionRepository.
func (r Collections) Insert(ctx context.Context, c domain.Collection) error {
	if err := r.q.InsertCollection(ctx, sqlcgen.InsertCollectionParams{
		ID: c.ID, HouseholdID: c.HouseholdID, StoreID: c.StoreID, CustomerID: c.CustomerID, Amount: int64(c.Amount),
		Method: methodCode[c.Method], AccountID: c.AccountID, Note: c.Note, DebtAfter: int64(c.DebtAfter),
		RequestHash: c.Hash, CreatedBy: c.CreatedBy, CreatedAt: c.CreatedAt,
	}); err != nil {
		return wrap("insert debt collection", err)
	}
	a := sqlcgen.InsertAllocationsParams{HouseholdID: c.HouseholdID, StoreID: c.StoreID, CollectionID: c.ID}
	for _, x := range c.Allocations {
		a.ReceivableIds = append(a.ReceivableIds, x.ReceivableID)
		a.Amounts = append(a.Amounts, int64(x.Amount))
	}
	return wrap("insert debt allocations", r.q.InsertAllocations(ctx, a))
}

// Get implements app.CollectionRepository.
func (r Collections) Get(ctx context.Context, householdID, storeID, id uuid.UUID) (app.CollectionView, error) {
	row, err := r.q.GetCollection(ctx, sqlcgen.GetCollectionParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	if err != nil {
		return app.CollectionView{}, wrap("get debt collection", err)
	}
	method, err := decode(methodCode, row.Method)
	if err != nil {
		return app.CollectionView{}, fmt.Errorf("debt collection %s: %w", row.ID, err)
	}
	v := app.CollectionView{
		Collection: domain.Collection{
			ID: row.ID, HouseholdID: row.HouseholdID, StoreID: row.StoreID, CustomerID: row.CustomerID,
			Amount: kernel.Money(row.Amount), Method: method, AccountID: row.AccountID, Note: row.Note,
			DebtAfter: kernel.Money(row.DebtAfter), Hash: row.RequestHash, CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt,
		},
		CollectorName: row.CollectorName,
		Account:       app.AccountLabel{Name: row.AccountName, Last4: row.AccountLast4},
	}
	rows, err := r.q.ListAllocations(ctx, sqlcgen.ListAllocationsParams{HouseholdID: householdID, StoreID: storeID, CollectionID: id})
	if err != nil {
		return app.CollectionView{}, wrap("list debt allocations", err)
	}
	for _, a := range rows {
		v.Allocations = append(v.Allocations, domain.Allocation{
			ReceivableID: a.ReceivableID, OrderID: a.OrderID, OrderNumber: a.OrderNumber, Amount: kernel.Money(a.Amount),
		})
	}
	return v, nil
}
