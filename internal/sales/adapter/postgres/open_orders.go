package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/sales/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/sales/app"
	"familyshop-hub/internal/sales/domain"
)

var tableStatusCode = map[domain.TableStatus]string{domain.TableActive: "ACTIVE", domain.TableArchived: "ARCHIVED"}

// Tables implements app.TableRepository.
type Tables struct{ q *sqlcgen.Queries }

// NewTables returns the table repository running on tx.
func NewTables(tx pgx.Tx) Tables { return Tables{sqlcgen.New(tx)} }

func table(row sqlcgen.DiningTable) (domain.DiningTable, error) {
	status, err := decode(tableStatusCode, row.Status)
	if err != nil {
		return domain.DiningTable{}, err
	}
	return domain.DiningTable{ID: row.ID, HouseholdID: row.HouseholdID, StoreID: row.StoreID, Name: row.Name,
		SortOrder: int(row.SortOrder), Status: status, CreatedAt: row.CreatedAt}, nil
}

// List implements app.TableRepository.
func (r Tables) List(ctx context.Context, householdID, storeID uuid.UUID, withArchived bool) ([]app.TableView, error) {
	rows, err := r.q.ListTables(ctx, sqlcgen.ListTablesParams{HouseholdID: householdID, StoreID: storeID, WithArchived: withArchived})
	if err != nil {
		return nil, wrap("list tables", err)
	}
	out := make([]app.TableView, 0, len(rows))
	for _, row := range rows {
		t, err := table(sqlcgen.DiningTable{ID: row.ID, HouseholdID: row.HouseholdID, StoreID: row.StoreID, Name: row.Name,
			SortOrder: row.SortOrder, Status: row.Status, CreatedAt: row.CreatedAt})
		if err != nil {
			return nil, err
		}
		v := app.TableView{DiningTable: t}
		if row.OrderID != nil {
			v.Order = &app.TableOrder{ID: *row.OrderID, Version: int(*row.OrderVersion), OpenedAt: *row.OpenedAt,
				Total: kernel.Money(row.OrderTotal)}
		}
		out = append(out, v)
	}
	return out, nil
}

// Get implements app.TableRepository.
func (r Tables) Get(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.DiningTable, error) {
	row, err := r.q.GetTable(ctx, sqlcgen.GetTableParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	if err != nil {
		return domain.DiningTable{}, wrap("get table", err)
	}
	return table(row)
}

// GetForUpdate implements app.TableRepository.
func (r Tables) GetForUpdate(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.DiningTable, error) {
	row, err := r.q.GetTableForUpdate(ctx, sqlcgen.GetTableForUpdateParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	if err != nil {
		return domain.DiningTable{}, wrap("lock table", err)
	}
	return table(row)
}

// NextSortOrder implements app.TableRepository.
func (r Tables) NextSortOrder(ctx context.Context, householdID, storeID uuid.UUID) (int, error) {
	n, err := r.q.NextTableSortOrder(ctx, sqlcgen.NextTableSortOrderParams{HouseholdID: householdID, StoreID: storeID})
	return int(n), wrap("next table sort order", err)
}

// Insert implements app.TableRepository.
func (r Tables) Insert(ctx context.Context, t domain.DiningTable) error {
	return wrap("insert table", r.q.InsertTable(ctx, sqlcgen.InsertTableParams{ID: t.ID, HouseholdID: t.HouseholdID,
		StoreID: t.StoreID, Name: t.Name, SortOrder: int32(t.SortOrder), CreatedAt: t.CreatedAt}))
}

// Update implements app.TableRepository.
func (r Tables) Update(ctx context.Context, t domain.DiningTable) error {
	n, err := r.q.UpdateTable(ctx, sqlcgen.UpdateTableParams{Name: t.Name, SortOrder: int32(t.SortOrder),
		Status: tableStatusCode[t.Status], HouseholdID: t.HouseholdID, StoreID: t.StoreID, ID: t.ID})
	if err == nil && n == 0 {
		err = pgx.ErrNoRows
	}
	return wrap("update table", err)
}

// OpenOrders implements app.OpenOrderRepository.
type OpenOrders struct{ q *sqlcgen.Queries }

// NewOpenOrders returns the open order repository running on tx.
func NewOpenOrders(tx pgx.Tx) OpenOrders { return OpenOrders{sqlcgen.New(tx)} }

// withLines loads the lines of an open order row.
func (r OpenOrders) withLines(ctx context.Context, row sqlcgen.OpenOrder) (domain.OpenOrder, error) {
	rows, err := r.q.ListOpenOrderLines(ctx, sqlcgen.ListOpenOrderLinesParams{HouseholdID: row.HouseholdID,
		StoreID: row.StoreID, OrderID: row.ID})
	if err != nil {
		return domain.OpenOrder{}, wrap("list open order lines", err)
	}
	s := domain.OpenOrderState{ID: row.ID, HouseholdID: row.HouseholdID, StoreID: row.StoreID, TableID: row.TableID,
		CustomerID: row.CustomerID, Note: row.Note, Version: int(row.Version), CreatedBy: row.CreatedBy,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}
	for _, l := range rows {
		line := domain.OpenLine{LineNo: int(l.LineNo), ProductID: l.ProductID, ProductName: l.ProductName, Unit: l.Unit,
			Quantity: kernel.Quantity(l.Quantity), UnitPrice: kernel.Money(l.UnitPrice)}
		if err := json.Unmarshal(l.Options, &line.Options); err != nil {
			return domain.OpenOrder{}, fmt.Errorf("open order %s line %d options: %w", row.ID, l.LineNo, err)
		}
		if len(line.Options) == 0 {
			line.Options = nil
		}
		s.Lines = append(s.Lines, line)
	}
	return domain.RestoreOpenOrder(s), nil
}

// Get implements app.OpenOrderRepository.
func (r OpenOrders) Get(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.OpenOrder, error) {
	row, err := r.q.GetOpenOrder(ctx, sqlcgen.GetOpenOrderParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	if err != nil {
		return domain.OpenOrder{}, wrap("get open order", err)
	}
	return r.withLines(ctx, row)
}

// GetForUpdate implements app.OpenOrderRepository.
func (r OpenOrders) GetForUpdate(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.OpenOrder, error) {
	row, err := r.q.GetOpenOrderForUpdate(ctx, sqlcgen.GetOpenOrderForUpdateParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	if err != nil {
		return domain.OpenOrder{}, wrap("lock open order", err)
	}
	return r.withLines(ctx, row)
}

// OfTable implements app.OpenOrderRepository.
func (r OpenOrders) OfTable(ctx context.Context, householdID, storeID, tableID uuid.UUID) (domain.OpenOrder, error) {
	row, err := r.q.GetOpenOrderOfTable(ctx, sqlcgen.GetOpenOrderOfTableParams{HouseholdID: householdID, StoreID: storeID,
		TableID: &tableID})
	if err != nil {
		return domain.OpenOrder{}, wrap("get open order of table", err)
	}
	return r.withLines(ctx, row)
}

// List implements app.OpenOrderRepository.
func (r OpenOrders) List(ctx context.Context, householdID, storeID uuid.UUID) ([]app.OpenOrderSummary, error) {
	rows, err := r.q.ListOpenOrders(ctx, sqlcgen.ListOpenOrdersParams{HouseholdID: householdID, StoreID: storeID})
	if err != nil {
		return nil, wrap("list open orders", err)
	}
	out := make([]app.OpenOrderSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, app.OpenOrderSummary{ID: row.ID, TableID: row.TableID, TableName: value(row.TableName),
			Version: int(row.Version), LineCount: int(row.LineCount), Total: kernel.Money(row.Total),
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt})
	}
	return out, nil
}

// Count implements app.OpenOrderRepository.
func (r OpenOrders) Count(ctx context.Context, householdID, storeID uuid.UUID) (int, error) {
	n, err := r.q.CountOpenOrders(ctx, sqlcgen.CountOpenOrdersParams{HouseholdID: householdID, StoreID: storeID})
	return int(n), wrap("count open orders", err)
}

// Insert implements app.OpenOrderRepository.
func (r OpenOrders) Insert(ctx context.Context, o domain.OpenOrder) error {
	s := o.State()
	if err := r.q.InsertOpenOrder(ctx, sqlcgen.InsertOpenOrderParams{ID: s.ID, HouseholdID: s.HouseholdID, StoreID: s.StoreID,
		TableID: s.TableID, CustomerID: s.CustomerID, Note: s.Note, Version: int32(s.Version), CreatedBy: s.CreatedBy,
		CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt}); err != nil {
		return wrap("insert open order", err)
	}
	return r.insertLines(ctx, s)
}

// Update implements app.OpenOrderRepository.
func (r OpenOrders) Update(ctx context.Context, o domain.OpenOrder, read int) error {
	s := o.State()
	if s.Version != read+1 {
		return fmt.Errorf("open order %s: version %d saved over %d", s.ID, s.Version, read)
	}
	n, err := r.q.UpdateOpenOrder(ctx, sqlcgen.UpdateOpenOrderParams{TableID: s.TableID, CustomerID: s.CustomerID,
		Note: s.Note, UpdatedAt: s.UpdatedAt, HouseholdID: s.HouseholdID, StoreID: s.StoreID, ID: s.ID, Version: int32(read)})
	if err != nil {
		return wrap("update open order", err)
	}
	if n == 0 {
		return domain.ErrVersionConflict
	}
	if err := r.q.DeleteOpenOrderLines(ctx, sqlcgen.DeleteOpenOrderLinesParams{HouseholdID: s.HouseholdID,
		StoreID: s.StoreID, OrderID: s.ID}); err != nil {
		return wrap("delete open order lines", err)
	}
	return r.insertLines(ctx, s)
}

func (r OpenOrders) insertLines(ctx context.Context, s domain.OpenOrderState) error {
	if len(s.Lines) == 0 {
		return nil
	}
	p := sqlcgen.InsertOpenOrderLinesParams{HouseholdID: s.HouseholdID, StoreID: s.StoreID, OrderID: s.ID}
	for _, l := range s.Lines {
		opts, err := lineOptions(l.Options)
		if err != nil {
			return err
		}
		p.LineNos = append(p.LineNos, int32(l.LineNo))
		p.ProductIds = append(p.ProductIds, l.ProductID)
		p.ProductNames = append(p.ProductNames, l.ProductName)
		p.Units = append(p.Units, l.Unit)
		p.Quantities = append(p.Quantities, int64(l.Quantity))
		p.UnitPrices = append(p.UnitPrices, int64(l.UnitPrice))
		p.Options = append(p.Options, opts)
	}
	return wrap("insert open order lines", r.q.InsertOpenOrderLines(ctx, p))
}

// Delete implements app.OpenOrderRepository.
func (r OpenOrders) Delete(ctx context.Context, householdID, storeID, id uuid.UUID) error {
	n, err := r.q.DeleteOpenOrder(ctx, sqlcgen.DeleteOpenOrderParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	if err == nil && n == 0 {
		err = pgx.ErrNoRows
	}
	return wrap("delete open order", err)
}
