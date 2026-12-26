package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"familyshop-hub/internal/inventory/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/inventory/app"
	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
)

// Serials implements app.SerialRepository.
type Serials struct{ q *sqlcgen.Queries }

// NewSerials returns the serial units repository running on tx.
func NewSerials(tx pgx.Tx) Serials { return Serials{sqlcgen.New(tx)} }

// Insert implements app.SerialRepository. The units come from one receipt.
func (r Serials) Insert(ctx context.Context, units []domain.SerialUnit) error {
	if len(units) == 0 {
		return nil
	}
	first := units[0].State()
	p := sqlcgen.InsertSerialUnitsParams{HouseholdID: first.HouseholdID, StoreID: first.StoreID, ReceiptID: first.ReceiptID,
		CreatedAt: first.CreatedAt}
	for _, u := range units {
		s := u.State()
		p.Ids = append(p.Ids, s.ID)
		p.ProductIds = append(p.ProductIds, s.ProductID)
		p.Serials = append(p.Serials, s.Serial.String())
		p.UnitCosts = append(p.UnitCosts, int64(s.UnitCost))
	}
	return wrap("insert serial units", r.q.InsertSerialUnits(ctx, p))
}

// Find implements app.SerialRepository.
func (r Serials) Find(ctx context.Context, householdID uuid.UUID, serials []kernel.Serial) ([]app.SerialMatch, error) {
	values := make([]string, len(serials))
	for i, s := range serials {
		values[i] = s.String()
	}
	rows, err := r.q.FindSerials(ctx, sqlcgen.FindSerialsParams{HouseholdID: householdID, Serials: values})
	if err != nil {
		return nil, wrap("find serials", err)
	}
	out := make([]app.SerialMatch, 0, len(rows))
	for _, row := range rows {
		status, err := decode(serialCode, row.Status)
		if err != nil {
			return nil, err
		}
		out = append(out, app.SerialMatch{Serial: kernel.Serial(row.Serial), Status: status, StoreID: row.StoreID})
	}
	return out, nil
}

// unitOf turns a row into a unit.
func unitOf(row sqlcgen.SerialUnit) (domain.SerialUnit, error) {
	status, err := decode(serialCode, row.Status)
	if err != nil {
		return domain.SerialUnit{}, err
	}
	s := domain.SerialUnitState{
		ID: row.ID, HouseholdID: row.HouseholdID, StoreID: row.StoreID, ProductID: row.ProductID,
		Serial: kernel.Serial(row.Serial), UnitCost: kernel.Money(row.UnitCost), Status: status, ReceiptID: row.ReceiptID,
		SoldOrderID: row.SoldOrderID, SoldAt: row.SoldAt, ReservedDepositID: row.ReservedDepositID, CreatedAt: row.CreatedAt,
	}
	if row.SoldLineNo != nil {
		s.SoldLineNo = int(*row.SoldLineNo)
	}
	if row.WarrantyUntil.Valid {
		d := kernel.DateOf(row.WarrantyUntil.Time)
		s.WarrantyUntil = &d
	}
	return domain.RestoreSerialUnit(s), nil
}

func unitsOf(rows []sqlcgen.SerialUnit) ([]domain.SerialUnit, error) {
	out := make([]domain.SerialUnit, 0, len(rows))
	for _, row := range rows {
		u, err := unitOf(row)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, nil
}

// Lock implements app.SerialRepository.
func (r Serials) Lock(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]domain.SerialUnit, error) {
	rows, err := r.q.LockSerialUnits(ctx, sqlcgen.LockSerialUnitsParams{HouseholdID: householdID, StoreID: storeID, Ids: ids})
	if err != nil {
		return nil, wrap("lock serial units", err)
	}
	units, err := unitsOf(rows)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]domain.SerialUnit, len(units))
	for _, u := range units {
		out[u.State().ID] = u
	}
	return out, nil
}

// Update implements app.SerialRepository.
func (r Serials) Update(ctx context.Context, u domain.SerialUnit) error {
	s := u.State()
	p := sqlcgen.UpdateSerialUnitParams{
		Status: serialCode[s.Status], SoldOrderID: s.SoldOrderID, SoldAt: s.SoldAt, ReservedDepositID: s.ReservedDepositID,
		HouseholdID: s.HouseholdID, StoreID: s.StoreID, ID: s.ID,
	}
	if s.SoldOrderID != nil {
		n := int32(s.SoldLineNo) //nolint:gosec // an order has at most 200 lines
		p.SoldLineNo = &n
	}
	if s.WarrantyUntil != nil {
		w := *s.WarrantyUntil
		p.WarrantyUntil = pgtype.Date{Time: time.Date(w.Year, w.Month, w.Day, 0, 0, 0, 0, time.UTC), Valid: true}
	}
	n, err := r.q.UpdateSerialUnit(ctx, p)
	if err != nil {
		return wrap("update serial unit", err)
	}
	if n != 1 {
		return fmt.Errorf("update serial unit %s: %d rows", s.ID, n)
	}
	return nil
}

// ListProduct implements app.SerialRepository.
func (r Serials) ListProduct(ctx context.Context, householdID, storeID, productID uuid.UUID, status *domain.SerialStatus, limit int) ([]domain.SerialUnit, error) {
	p := sqlcgen.ListProductUnitsParams{HouseholdID: householdID, StoreID: storeID, ProductID: productID,
		RowLimit: int32(limit)} //nolint:gosec // the use case caps it
	if status != nil {
		code := serialCode[*status]
		p.Status = &code
	}
	rows, err := r.q.ListProductUnits(ctx, p)
	if err != nil {
		return nil, wrap("list product units", err)
	}
	return unitsOf(rows)
}

// Counts implements app.SerialRepository.
func (r Serials) Counts(ctx context.Context, householdID, storeID uuid.UUID) (map[uuid.UUID]app.SerialCount, error) {
	rows, err := r.q.CountUnitsByProduct(ctx, sqlcgen.CountUnitsByProductParams{HouseholdID: householdID, StoreID: storeID})
	if err != nil {
		return nil, wrap("count serial units", err)
	}
	out := make(map[uuid.UUID]app.SerialCount, len(rows))
	for _, row := range rows {
		out[row.ProductID] = app.SerialCount{InStock: int(row.InStock), Reserved: int(row.Reserved), Value: kernel.Money(row.Value)}
	}
	return out, nil
}

// Stock implements app.SerialRepository.
func (r Serials) Stock(ctx context.Context, householdID, storeID uuid.UUID) ([]app.StockItem, error) {
	rows, err := r.q.ListSerialStock(ctx, sqlcgen.ListSerialStockParams{HouseholdID: householdID, StoreID: storeID})
	if err != nil {
		return nil, wrap("list serial stock", err)
	}
	out := make([]app.StockItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, app.StockItem{
			ProductID: row.ProductID, Name: row.Name, Unit: row.Unit, CategoryID: row.CategoryID, Active: row.Status == "ACTIVE",
			OnHand: kernel.QuantityOf(row.InStock),
			Serial: &app.SerialCount{InStock: int(row.InStock), Reserved: int(row.Reserved), Value: kernel.Money(row.Value)},
		})
	}
	return out, nil
}

// Lookup implements app.SerialRepository.
func (r Serials) Lookup(ctx context.Context, householdID uuid.UUID, serial kernel.Serial, storeID *uuid.UUID) ([]app.LookupUnit, error) {
	rows, err := r.q.LookupSerial(ctx, sqlcgen.LookupSerialParams{HouseholdID: householdID, Serial: serial.String(), StoreID: storeID})
	if err != nil {
		return nil, wrap("lookup serial", err)
	}
	out := make([]app.LookupUnit, 0, len(rows))
	for _, row := range rows {
		u, err := unitOf(sqlcgen.SerialUnit{
			ID: row.ID, HouseholdID: row.HouseholdID, StoreID: row.StoreID, ProductID: row.ProductID, Serial: row.Serial,
			UnitCost: row.UnitCost, Status: row.Status, ReceiptID: row.ReceiptID, SoldOrderID: row.SoldOrderID,
			SoldLineNo: row.SoldLineNo, SoldAt: row.SoldAt, WarrantyUntil: row.WarrantyUntil,
			ReservedDepositID: row.ReservedDepositID, CreatedAt: row.CreatedAt,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, app.LookupUnit{SerialUnitState: u.State(), ProductName: row.ProductName, StoreName: row.StoreName})
	}
	return out, nil
}
