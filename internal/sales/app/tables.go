package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
	"familyshop-hub/internal/sales/domain"
)

// tableStore loads the store and refuses one that does not sell by table.
func tableStore(ctx context.Context, r Repos, scope tenant.Scope) (Store, error) {
	st, err := r.Stores.Store(ctx, scope.HouseholdID, scope.StoreID)
	if err != nil {
		return Store{}, err
	}
	if !st.Tables {
		return Store{}, domain.ErrNoTables
	}
	return st, nil
}

// writableTableStore is tableStore for a change: a suspended or closed
// store takes none (BR-05).
func writableTableStore(ctx context.Context, r Repos, scope tenant.Scope) (Store, error) {
	st, err := tableStore(ctx, r, scope)
	if err == nil && st.ReadOnly != nil {
		err = st.ReadOnly
	}
	return st, err
}

// Tables lists the store's tables with the open order on each (UC-17).
// Archived tables are only for those who keep them.
func (s *Service) Tables(ctx context.Context, scope tenant.Scope, withArchived bool) ([]TableView, error) {
	if err := require(scope, permission.SaleCreate); err != nil {
		return nil, err
	}
	if withArchived && !permission.Can(scope, permission.CatalogManage) {
		return nil, tenant.ErrForbidden
	}
	var out []TableView
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := tableStore(ctx, r, scope); err != nil {
			return err
		}
		var err error
		out, err = r.Tables.List(ctx, scope.HouseholdID, scope.StoreID, withArchived)
		return err
	})
	return out, err
}

// CreateTable adds a table at the end of the list (UC-17, M7 plan Q10).
func (s *Service) CreateTable(ctx context.Context, scope tenant.Scope, name string) (domain.DiningTable, error) {
	if err := require(scope, permission.CatalogManage); err != nil {
		return domain.DiningTable{}, err
	}
	var t domain.DiningTable
	err := s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := writableTableStore(ctx, r, scope); err != nil {
			return err
		}
		sort, err := r.Tables.NextSortOrder(ctx, scope.HouseholdID, scope.StoreID)
		if err != nil {
			return err
		}
		if t, err = domain.NewDiningTable(scope.HouseholdID, scope.StoreID, name, sort, s.clock.Now()); err != nil {
			return err
		}
		return r.Tables.Insert(ctx, t)
	})
	return t, err
}

// TablePatch is a change to a table; nil fields stay as they are.
type TablePatch struct {
	Name      *string
	SortOrder *int
	Archived  *bool
}

// UpdateTable renames, reorders, archives or brings back a table (Q10). A
// table with an open order stays in use. It is locked first, so an order
// cannot be opened on it while it is being archived.
func (s *Service) UpdateTable(ctx context.Context, scope tenant.Scope, id uuid.UUID, p TablePatch) (domain.DiningTable, error) {
	if err := require(scope, permission.CatalogManage); err != nil {
		return domain.DiningTable{}, err
	}
	var t domain.DiningTable
	err := s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := writableTableStore(ctx, r, scope); err != nil {
			return err
		}
		var err error
		if t, err = r.Tables.GetForUpdate(ctx, scope.HouseholdID, scope.StoreID, id); err != nil {
			return notFound(err, domain.ErrTableNotFound)
		}
		in := domain.TableInput{Name: t.Name, SortOrder: t.SortOrder, Archived: t.Status == domain.TableArchived}
		if p.Name != nil {
			in.Name = *p.Name
		}
		if p.SortOrder != nil {
			in.SortOrder = *p.SortOrder
		}
		if p.Archived != nil {
			in.Archived = *p.Archived
		}
		_, err = r.Open.OfTable(ctx, scope.HouseholdID, scope.StoreID, id)
		busy := err == nil
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := t.Change(in, busy); err != nil {
			return err
		}
		return r.Tables.Update(ctx, t)
	})
	return t, err
}
