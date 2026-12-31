package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
	"familyshop-hub/internal/setup/domain"
)

// StoreTypes lists the types offered for new stores (UC-06).
func (s *Service) StoreTypes() []domain.StoreType { return s.types.Available() }

// StoreView is a store with its pinned type version and the viewer's role.
type StoreView struct {
	Store domain.StoreState
	Type  domain.StoreType
	Role  kernel.Role
}

func (s *Service) storeView(scope tenant.Scope, st domain.Store) (StoreView, error) {
	state := st.State()
	t, ok := s.types.Get(state.TypeCode, state.TypeVersion)
	if !ok {
		// A version in use was removed from the build: a developer error.
		return StoreView{}, fmt.Errorf("store %s: unknown store type %s v%d", state.ID, state.TypeCode, state.TypeVersion)
	}
	return StoreView{Store: state, Type: t, Role: scope.Role}, nil
}

func storeAudit(st domain.StoreState) map[string]any {
	return map[string]any{
		"name": st.Info.Name, "address": st.Info.Address, "phone": st.Info.Phone.String(), "color": string(st.Info.Color),
		"businessEntityId": st.BusinessEntityID, "allowNegativeStock": st.AllowNegativeStock,
		"staffDiscountCapPercent": st.StaffDiscountCap, "status": statusCode[st.Status],
	}
}

var statusCode = map[domain.StoreStatus]string{
	domain.StoreStatusActive: "ACTIVE", domain.StoreStatusSuspended: "SUSPENDED", domain.StoreStatusClosed: "CLOSED",
}

func recordStore(ctx context.Context, r Repos, scope tenant.Scope, action string, before, after *domain.StoreState) error {
	e := audit.Entry{HouseholdID: scope.HouseholdID, ActorID: scope.UserID, Action: action, TargetType: "store"}
	for _, st := range []*domain.StoreState{before, after} {
		if st != nil {
			e.StoreID, e.TargetID = st.ID, st.ID
		}
	}
	if before != nil {
		e.Before = storeAudit(*before)
	}
	if after != nil {
		e.After = storeAudit(*after)
	}
	return r.Audit.Record(ctx, e)
}

// checkEntity makes sure the business entity belongs to the household (BR-03).
func checkEntity(ctx context.Context, r Repos, householdID, entityID uuid.UUID) error {
	_, err := r.Entities.Get(ctx, householdID, entityID)
	if errors.Is(err, ErrNotFound) {
		return kernel.NewValidationError(kernel.FieldError{Field: "businessEntityId", Message: "Hãy chọn chủ thể kinh doanh của hộ"})
	}
	return err
}

// CreateStoreInput is the raw input of CreateStore.
type CreateStoreInput struct {
	TypeCode         string
	BusinessEntityID uuid.UUID
	Name, Address    string
	Phone, Color     string
}

// CreateStore creates a store of the newest version of a type and loads the
// type's sample categories, all in one transaction (UC-06).
func (s *Service) CreateStore(ctx context.Context, scope tenant.Scope, in CreateStoreInput) (StoreView, error) {
	if err := require(scope, permission.StoreManage); err != nil {
		return StoreView{}, err
	}
	t, ok := s.types.Latest(in.TypeCode)
	if !ok {
		return StoreView{}, domain.ErrStoreTypeUnavailable
	}
	info, err := domain.ParseStoreInfo(in.Name, in.Address, in.Phone, in.Color)
	if err != nil {
		return StoreView{}, err
	}
	st, err := domain.NewStore(kernel.NewID(), scope.HouseholdID, in.BusinessEntityID, t, info, s.clock.Now())
	if err != nil {
		return StoreView{}, err
	}
	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		h, err := r.Households.LockWritable(ctx, scope.HouseholdID)
		if err != nil {
			return err
		}
		open, err := r.Stores.CountOpen(ctx, scope.HouseholdID)
		if err != nil {
			return err
		}
		if err := domain.CheckCanAddStore(open, h.MaxStores); err != nil {
			return err
		}
		if err := checkEntity(ctx, r, scope.HouseholdID, in.BusinessEntityID); err != nil {
			return err
		}
		if err := r.Stores.Create(ctx, st); err != nil {
			return err
		}
		if err := r.Catalog.SeedCategories(ctx, scope.HouseholdID, st.State().ID, t.Seed.Categories); err != nil {
			return err
		}
		// Q6 of the M2 plan, M7 plan Q13.
		if t.Capabilities.Has(domain.FnbOptions) {
			if _, err := r.Catalog.SeedOptionGroups(ctx, scope.HouseholdID, st.State().ID, t.Seed.OptionGroups); err != nil {
				return err
			}
		}
		state := st.State()
		return recordStore(ctx, r, scope, "store.created", nil, &state)
	})
	if err != nil {
		return StoreView{}, err
	}
	return s.storeView(tenant.Scope{Role: kernel.RoleOwner}, st)
}

// Store returns a store to anyone with a role in it.
func (s *Service) Store(ctx context.Context, scope tenant.Scope) (StoreView, error) {
	var st domain.Store
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		var err error
		st, err = r.Stores.Get(ctx, scope.HouseholdID, scope.StoreID)
		return notFound(err, domain.ErrStoreNotFound)
	})
	if err != nil {
		return StoreView{}, err
	}
	return s.storeView(scope, st)
}

// StorePatch holds the settings to change; nil fields stay as they are.
type StorePatch struct {
	Name, Address, Phone, Color *string
	BusinessEntityID            *uuid.UUID
	AllowNegativeStock          *bool
	StaffDiscountCap            *int
}

// changeStore runs fn on the locked store of the scope.
func (s *Service) changeStore(ctx context.Context, scope tenant.Scope, action string, fn func(context.Context, Repos, *domain.Store) (bool, error)) (StoreView, error) {
	if err := require(scope, permission.StoreManage); err != nil {
		return StoreView{}, err
	}
	var st domain.Store
	err := s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		var err error
		if st, err = r.Stores.GetForUpdate(ctx, scope.HouseholdID, scope.StoreID); err != nil {
			return notFound(err, domain.ErrStoreNotFound)
		}
		before := st.State()
		changed, err := fn(ctx, r, &st)
		if err != nil || !changed {
			return err
		}
		if err := r.Stores.Update(ctx, st); err != nil {
			return err
		}
		after := st.State()
		return recordStore(ctx, r, scope, action, &before, &after)
	})
	if err != nil {
		return StoreView{}, err
	}
	return s.storeView(scope, st)
}

// UpdateStore changes a store's settings (UC-08, BR-04, BR-13).
func (s *Service) UpdateStore(ctx context.Context, scope tenant.Scope, p StorePatch) (StoreView, error) {
	return s.changeStore(ctx, scope, "store.updated", func(ctx context.Context, r Repos, st *domain.Store) (bool, error) {
		set := st.Settings()
		cur := set.Info
		name, address, phone, color := cur.Name, cur.Address, cur.Phone.String(), string(cur.Color)
		for dst, src := range map[*string]*string{&name: p.Name, &address: p.Address, &phone: p.Phone, &color: p.Color} {
			if src != nil {
				*dst = *src
			}
		}
		info, err := domain.ParseStoreInfo(name, address, phone, color)
		if err != nil {
			return false, err
		}
		set.Info = info
		if p.BusinessEntityID != nil && *p.BusinessEntityID != set.BusinessEntityID {
			if err := checkEntity(ctx, r, scope.HouseholdID, *p.BusinessEntityID); err != nil {
				return false, err
			}
			set.BusinessEntityID = *p.BusinessEntityID
		}
		if p.AllowNegativeStock != nil {
			set.AllowNegativeStock = *p.AllowNegativeStock
		}
		if p.StaffDiscountCap != nil {
			set.StaffDiscountCap = *p.StaffDiscountCap
		}
		return st.Update(set, s.clock.Now())
	})
}

// SuspendStore makes the store read-only for a while (UC-08).
func (s *Service) SuspendStore(ctx context.Context, scope tenant.Scope) (StoreView, error) {
	return s.changeStore(ctx, scope, "store.suspended", func(ctx context.Context, r Repos, st *domain.Store) (bool, error) {
		if err := st.Suspend(s.clock.Now()); err != nil {
			return false, err
		}
		return true, noOpenOrders(ctx, r, scope)
	})
}

// ResumeStore reopens a suspended store (UC-08).
func (s *Service) ResumeStore(ctx context.Context, scope tenant.Scope) (StoreView, error) {
	return s.changeStore(ctx, scope, "store.resumed", func(_ context.Context, _ Repos, st *domain.Store) (bool, error) {
		return true, st.Resume(s.clock.Now())
	})
}

// CloseStore closes the store for good (UC-08, BR-05).
func (s *Service) CloseStore(ctx context.Context, scope tenant.Scope, confirmName string) (StoreView, error) {
	return s.changeStore(ctx, scope, "store.closed", func(ctx context.Context, r Repos, st *domain.Store) (bool, error) {
		if err := st.Close(confirmName, s.clock.Now()); err != nil {
			return false, err
		}
		return true, noOpenOrders(ctx, r, scope)
	})
}

// noOpenOrders refuses to suspend or close a store with orders still open
// at its tables (UC-08, M7 plan Q12): they are paid or deleted first.
func noOpenOrders(ctx context.Context, r Repos, scope tenant.Scope) error {
	n, err := r.OpenOrders.Count(ctx, scope.HouseholdID, scope.StoreID)
	if err != nil || n == 0 {
		return err
	}
	return domain.ErrOpenOrdersPending.WithMessage(
		fmt.Sprintf("Cửa hàng còn %d đơn mở theo bàn. Hãy thanh toán hoặc xóa các đơn đó trước.", n))
}

// StoreReader lets other contexts read stores inside their own transaction:
// main.go builds it from the same transaction as their repositories.
type StoreReader struct{ r Repos }

// NewStoreReader returns a reader over the repositories of one transaction.
func NewStoreReader(r Repos) StoreReader { return StoreReader{r} }

// Store returns a store of the household, or ErrNotFound.
func (sr StoreReader) Store(ctx context.Context, householdID, storeID uuid.UUID) (domain.StoreState, error) {
	st, err := sr.r.Stores.Get(ctx, householdID, storeID)
	return st.State(), err
}

// Visible lists the stores the transaction may see: in a user-scoped one,
// those the user may enter, across households (UC-07).
func (sr StoreReader) Visible(ctx context.Context) ([]StoreSummary, error) {
	return sr.r.Stores.Visible(ctx)
}

// HouseholdOf returns the household of a store, or ErrNotFound. In a
// user-scoped transaction only stores the user may enter are found.
func (sr StoreReader) HouseholdOf(ctx context.Context, storeID uuid.UUID) (uuid.UUID, error) {
	return sr.r.Stores.HouseholdOf(ctx, storeID)
}
