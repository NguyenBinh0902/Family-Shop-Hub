package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/setup/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/setup/app"
	"familyshop-hub/internal/setup/domain"
)

// Stores implements app.StoreRepository.
type Stores struct{ q *sqlcgen.Queries }

// NewStores returns the store repository on tx.
func NewStores(tx pgx.Tx) Stores { return Stores{sqlcgen.New(tx)} }

var storeStatus = map[domain.StoreStatus]string{
	domain.StoreStatusActive: "ACTIVE", domain.StoreStatusSuspended: "SUSPENDED", domain.StoreStatusClosed: "CLOSED",
}

func toStore(row sqlcgen.Store) (domain.Store, error) {
	var status domain.StoreStatus
	for s, c := range storeStatus {
		if c == row.Status {
			status = s
		}
	}
	if status == domain.StoreStatusUnknown {
		return domain.Store{}, fmt.Errorf("store %s: unknown status %q in database", row.ID, row.Status)
	}
	return domain.RestoreStore(domain.StoreState{
		ID: row.ID, HouseholdID: row.HouseholdID, BusinessEntityID: row.BusinessEntityID,
		Info:     domain.StoreInfo{Name: row.Name, Address: row.Address, Phone: kernel.Phone(value(row.Phone)), Color: domain.Color(row.Color)},
		TypeCode: row.StoreTypeCode, TypeVersion: int(row.StoreTypeVersion), CostingMethod: row.CostingMethod,
		CostingLockedAt: row.CostingLockedAt, AllowNegativeStock: row.AllowNegativeStock,
		StaffDiscountCap: int(row.StaffDiscountCapPercent), HasTransactions: row.HasTransactions, Status: status,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, ClosedAt: row.ClosedAt,
	}), nil
}

// Create implements app.StoreRepository.
func (r Stores) Create(ctx context.Context, st domain.Store) error {
	s := st.State()
	return wrap("create store", r.q.CreateStore(ctx, sqlcgen.CreateStoreParams{
		ID: s.ID, HouseholdID: s.HouseholdID, BusinessEntityID: s.BusinessEntityID, Name: s.Info.Name,
		Address: s.Info.Address, Phone: nullable(s.Info.Phone.String()), Color: string(s.Info.Color),
		StoreTypeCode: s.TypeCode, StoreTypeVersion: int32(s.TypeVersion), CostingMethod: s.CostingMethod,
		AllowNegativeStock: s.AllowNegativeStock, StaffDiscountCapPercent: int32(s.StaffDiscountCap),
		Status: storeStatus[s.Status], CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}))
}

// Get implements app.StoreRepository.
func (r Stores) Get(ctx context.Context, householdID, id uuid.UUID) (domain.Store, error) {
	row, err := r.q.GetStore(ctx, sqlcgen.GetStoreParams{HouseholdID: householdID, ID: id})
	if err != nil {
		return domain.Store{}, wrap("get store", err)
	}
	return toStore(row)
}

// GetForUpdate implements app.StoreRepository.
func (r Stores) GetForUpdate(ctx context.Context, householdID, id uuid.UUID) (domain.Store, error) {
	row, err := r.q.GetStoreForUpdate(ctx, sqlcgen.GetStoreForUpdateParams{HouseholdID: householdID, ID: id})
	if err != nil {
		return domain.Store{}, wrap("lock store", err)
	}
	return toStore(row)
}

// Update implements app.StoreRepository.
func (r Stores) Update(ctx context.Context, st domain.Store) error {
	s := st.State()
	n, err := r.q.UpdateStore(ctx, sqlcgen.UpdateStoreParams{
		HouseholdID: s.HouseholdID, ID: s.ID, BusinessEntityID: s.BusinessEntityID, Name: s.Info.Name,
		Address: s.Info.Address, Phone: nullable(s.Info.Phone.String()), Color: string(s.Info.Color),
		AllowNegativeStock: s.AllowNegativeStock, StaffDiscountCapPercent: int32(s.StaffDiscountCap),
		Status: storeStatus[s.Status], ClosedAt: s.ClosedAt, UpdatedAt: s.UpdatedAt,
	})
	return exactlyOne("update store", n, err)
}

// CountOpen implements app.StoreRepository.
func (r Stores) CountOpen(ctx context.Context, householdID uuid.UUID) (int, error) {
	n, err := r.q.CountOpenStores(ctx, householdID)
	return int(n), wrap("count open stores", err)
}

// Visible implements app.StoreRepository.
func (r Stores) Visible(ctx context.Context) ([]app.StoreSummary, error) {
	rows, err := r.q.ListVisibleStores(ctx)
	if err != nil {
		return nil, wrap("list visible stores", err)
	}
	out := make([]app.StoreSummary, 0, len(rows))
	for _, row := range rows {
		st, err := toStore(sqlcgen.Store{ID: row.ID, Status: row.Status})
		if err != nil {
			return nil, err
		}
		out = append(out, app.StoreSummary{
			ID: row.ID, HouseholdID: row.HouseholdID, Name: row.Name, Color: domain.Color(row.Color), Status: st.State().Status,
		})
	}
	return out, nil
}

// HouseholdOf implements app.StoreRepository.
func (r Stores) HouseholdOf(ctx context.Context, storeID uuid.UUID) (uuid.UUID, error) {
	id, err := r.q.StoreHousehold(ctx, storeID)
	return id, wrap("find store household", err)
}

// MarkCostingLocked implements app.StoreRepository. The query only sets a
// missing value, so the first stock transaction's time stays (BR-08).
func (r Stores) MarkCostingLocked(ctx context.Context, householdID, id uuid.UUID, at time.Time) error {
	return wrap("mark costing locked", r.q.MarkCostingLocked(ctx, sqlcgen.MarkCostingLockedParams{
		HouseholdID: householdID, ID: id, CostingLockedAt: &at,
	}))
}

// MarkHasTransactions implements app.StoreRepository.
func (r Stores) MarkHasTransactions(ctx context.Context, householdID, id uuid.UUID) error {
	return wrap("mark store has transactions", r.q.MarkStoreHasTransactions(ctx, sqlcgen.MarkStoreHasTransactionsParams{
		HouseholdID: householdID, ID: id,
	}))
}

// AwaitingOptionSeeds implements app.StoreRepository through a SECURITY
// DEFINER function, the only way past RLS (db/migrations/0012_fnb.sql).
func (r Stores) AwaitingOptionSeeds(ctx context.Context) ([]app.StoreTypeRef, error) {
	rows, err := r.q.StoresAwaitingOptionSeeds(ctx)
	if err != nil {
		return nil, wrap("stores awaiting option seeds", err)
	}
	out := make([]app.StoreTypeRef, 0, len(rows))
	for _, row := range rows {
		out = append(out, app.StoreTypeRef{HouseholdID: row.HouseholdID, StoreID: row.StoreID,
			TypeCode: row.StoreTypeCode, TypeVersion: int(row.StoreTypeVersion)})
	}
	return out, nil
}
