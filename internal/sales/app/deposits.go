package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
	"familyshop-hub/internal/sales/domain"
)

// DepositPage is one page of deposits, newest first.
type DepositPage = Page[DepositItem]

// depositStore loads the scope's store and refuses one without deposits
// (serial.deposit, roles-permissions.md).
func depositStore(ctx context.Context, r Repos, scope tenant.Scope) (Store, error) {
	st, err := r.Stores.Store(ctx, scope.HouseholdID, scope.StoreID)
	if err != nil {
		return Store{}, err
	}
	if !st.Deposits {
		return Store{}, domain.ErrNoDeposits
	}
	return st, nil
}

// CreateDeposit takes a deposit to hold a unit in stock for a customer
// (UC-19). In one transaction the unit is held, the deposit stored and the
// money recorded as DEPOSIT_RECEIVED, which is not revenue (BR-30).
//
// The client generates id (BR-17): the same deposit sent again is answered
// with the one recorded and created false; another under its id is
// DOCUMENT_ID_TAKEN.
func (s *Service) CreateDeposit(ctx context.Context, scope tenant.Scope, id uuid.UUID, in domain.DepositInput) (view DepositView, created bool, err error) {
	if err := require(scope, permission.DepositCreate); err != nil {
		return DepositView{}, false, err
	}
	if err := checkDocumentID(id); err != nil {
		return DepositView{}, false, err
	}
	draft, err := domain.NewDepositDraft(id, in)
	if err != nil {
		return DepositView{}, false, err
	}
	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		v, err := storedDeposit(ctx, r, scope, draft)
		if err == nil {
			view = v
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		if view, err = s.takeDeposit(ctx, r, scope, draft); err != nil {
			return err
		}
		created = true
		return nil
	})
	if errors.Is(err, ErrDuplicate) {
		// Another request with the same id committed first; this one's
		// transaction rolled back. Answer with what the first recorded.
		created = false
		err = s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
			var err error
			view, err = storedDeposit(ctx, r, scope, draft)
			return notFound(err, domain.ErrDocumentIDTaken)
		})
	}
	return view, created, err
}

// storedDeposit returns the deposit already recorded with the draft's id,
// or ErrNotFound; another content under the same id is ErrDocumentIDTaken.
func storedDeposit(ctx context.Context, r Repos, scope tenant.Scope, draft domain.DepositDraft) (DepositView, error) {
	v, err := r.Deposits.Get(ctx, scope.HouseholdID, scope.StoreID, draft.ID())
	if err != nil {
		return DepositView{}, err
	}
	if err := domain.RestoreDeposit(v.DepositState).CheckResend(scope.StoreID, draft); err != nil {
		return DepositView{}, err
	}
	if v.Store, err = r.Stores.Store(ctx, scope.HouseholdID, scope.StoreID); err != nil {
		return DepositView{}, err
	}
	return v, nil
}

// takeDeposit is the write part of CreateDeposit, inside its transaction.
func (s *Service) takeDeposit(ctx context.Context, r Repos, scope tenant.Scope, draft domain.DepositDraft) (DepositView, error) {
	st, err := depositStore(ctx, r, scope)
	if err != nil {
		return DepositView{}, err
	}
	if st.ReadOnly != nil {
		return DepositView{}, st.ReadOnly
	}
	in := draft.Input()
	if _, err := r.Customers.Customer(ctx, scope.HouseholdID, in.CustomerID); errors.Is(err, ErrNotFound) {
		return DepositView{}, domain.ErrCustomerNotFound.WithFields(kernel.FieldError{Field: "customerId", Message: "Khách không còn trong danh sách"})
	} else if err != nil {
		return DepositView{}, err
	}
	accounts, err := r.Stores.PaymentAccounts(ctx, scope.HouseholdID, scope.StoreID)
	if err != nil {
		return DepositView{}, err
	}
	if err := checkAccount("accountId", in.Method, in.AccountID, accounts); err != nil {
		return DepositView{}, err
	}
	// The unit's lock makes a second request with the same id wait here;
	// once it goes on, the first has committed and checking the id again
	// turns the resend into ErrDuplicate rather than BR-11 (BR-17).
	unit, err := r.Stock.SerialUnit(ctx, scope, in.SerialUnitID)
	if errors.Is(err, ErrNotFound) {
		return DepositView{}, domain.ErrSerialUnitNotFound.WithFields(kernel.FieldError{Field: "serialUnitId", Message: "Không tìm thấy máy này ở cửa hàng"})
	}
	if err != nil {
		return DepositView{}, err
	}
	if _, err := r.Deposits.Get(ctx, scope.HouseholdID, scope.StoreID, draft.ID()); err == nil {
		return DepositView{}, ErrDuplicate
	} else if !errors.Is(err, ErrNotFound) {
		return DepositView{}, err
	}
	products, err := r.Products.Products(ctx, scope.HouseholdID, scope.StoreID, []uuid.UUID{unit.ProductID})
	if err != nil {
		return DepositView{}, err
	}
	deposit, err := draft.Open(domain.DepositOpening{
		HouseholdID: scope.HouseholdID, StoreID: scope.StoreID, By: scope.UserID, At: s.clock.Now(),
		SellPrice: products[unit.ProductID].SellPrice,
	})
	if err != nil {
		return DepositView{}, err
	}
	if err := r.Stock.ReserveSerial(ctx, scope, in.SerialUnitID, draft.ID()); err != nil {
		return DepositView{}, err
	}
	if err := r.Deposits.Insert(ctx, deposit); err != nil {
		return DepositView{}, err
	}
	ds := deposit.State()
	if err := r.Cash.RecordDeposit(ctx, DepositCash{
		HouseholdID: scope.HouseholdID, StoreID: scope.StoreID, DepositID: ds.ID, Amount: ds.Amount,
		Method: ds.Method, AccountID: ds.AccountID, CreatedBy: scope.UserID,
	}); err != nil {
		return DepositView{}, err
	}
	view, err := r.Deposits.Get(ctx, scope.HouseholdID, scope.StoreID, ds.ID)
	view.Store = st
	return view, err
}

// checkAccount checks where money of one method went (M4 Q4): an active
// account of the method's kind, required when the business entity has one.
func checkAccount(field string, m domain.PaymentMethod, accountID *uuid.UUID, accounts []PaymentAccount) error {
	if !m.NeedsAccount() {
		return nil
	}
	has := false
	for _, a := range accounts {
		if a.Method != m {
			continue
		}
		has = true
		if accountID != nil && a.ID == *accountID {
			return nil
		}
	}
	switch {
	case accountID == nil && has:
		return kernel.NewValidationError(kernel.FieldError{Field: field, Message: "Hãy chọn tài khoản nhận tiền"})
	case accountID != nil:
		return kernel.NewValidationError(kernel.FieldError{Field: field, Message: "Tài khoản không còn dùng hoặc không đúng hình thức"})
	}
	return nil
}

// CancelDeposit cancels an active deposit with a reason (UC-19): the unit
// goes back to stock; a refund gives back the whole amount, by default as
// it came in (M6 plan Q5), with a DEPOSIT_REFUND entry; kept money has no
// entry (domain/cashbook.md). The audit log has deposit.cancelled (BR-26).
func (s *Service) CancelDeposit(ctx context.Context, scope tenant.Scope, id uuid.UUID, in domain.CancelInput) (DepositView, error) {
	if err := require(scope, permission.DepositCancel); err != nil {
		return DepositView{}, err
	}
	var view DepositView
	err := s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		st, err := depositStore(ctx, r, scope)
		if err != nil {
			return err
		}
		if st.ReadOnly != nil {
			return st.ReadOnly
		}
		deposits, err := r.Deposits.Lock(ctx, scope.HouseholdID, scope.StoreID, []uuid.UUID{id})
		if err != nil {
			return err
		}
		d, ok := deposits[id]
		if !ok {
			return domain.ErrDepositNotFound
		}
		if err := d.Cancel(in, scope.UserID, s.clock.Now()); err != nil {
			return err
		}
		ds := d.State()
		c := ds.Cancel
		if c.Mode == domain.CancelRefund {
			accounts, err := r.Stores.PaymentAccounts(ctx, scope.HouseholdID, scope.StoreID)
			if err != nil {
				return err
			}
			if err := checkAccount("refundAccountId", c.RefundMethod, c.RefundAccountID, accounts); err != nil {
				return err
			}
		}
		if err := r.Stock.ReleaseSerial(ctx, scope, ds.SerialUnitID, ds.ID); err != nil {
			return err
		}
		if err := r.Deposits.Update(ctx, d); err != nil {
			return err
		}
		if c.Mode == domain.CancelRefund {
			if err := r.Cash.RecordRefund(ctx, DepositCash{
				HouseholdID: scope.HouseholdID, StoreID: scope.StoreID, DepositID: ds.ID, Amount: ds.Amount,
				Method: c.RefundMethod, AccountID: c.RefundAccountID, CreatedBy: scope.UserID,
			}); err != nil {
				return err
			}
		}
		mode := map[domain.CancelMode]string{domain.CancelRefund: "REFUND", domain.CancelForfeit: "FORFEIT"}[c.Mode]
		if err := r.Audit.Record(ctx, audit.Entry{
			HouseholdID: scope.HouseholdID, StoreID: scope.StoreID, ActorID: scope.UserID,
			Action: "deposit.cancelled", TargetType: "deposit", TargetID: id,
			Before: map[string]any{"status": "ACTIVE", "amount": ds.Amount},
			After:  map[string]any{"status": "CANCELLED", "mode": mode},
			Reason: c.Reason,
		}); err != nil {
			return err
		}
		if view, err = r.Deposits.Get(ctx, scope.HouseholdID, scope.StoreID, id); err != nil {
			return err
		}
		view.Store = st
		return nil
	})
	return view, err
}

// Deposit returns a deposit with what its receipt prints (UC-19).
func (s *Service) Deposit(ctx context.Context, scope tenant.Scope, id uuid.UUID) (DepositView, error) {
	if err := require(scope, permission.DepositCreate); err != nil {
		return DepositView{}, err
	}
	var view DepositView
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		st, err := depositStore(ctx, r, scope)
		if err != nil {
			return err
		}
		if view, err = r.Deposits.Get(ctx, scope.HouseholdID, scope.StoreID, id); err != nil {
			return notFound(err, domain.ErrDepositNotFound)
		}
		view.Store = st
		return nil
	})
	return view, err
}

// Deposits returns a page of the store's deposits, newest first, of one
// status unless status is nil. limit 0 means DefaultPageSize.
func (s *Service) Deposits(ctx context.Context, scope tenant.Scope, status *domain.DepositStatus, before *uuid.UUID, limit int) (DepositPage, error) {
	if err := require(scope, permission.DepositCreate); err != nil {
		return DepositPage{}, err
	}
	limit, err := pageLimit(limit)
	if err != nil {
		return DepositPage{}, err
	}
	var page DepositPage
	err = s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := depositStore(ctx, r, scope); err != nil {
			return err
		}
		items, err := r.Deposits.List(ctx, scope.HouseholdID, scope.StoreID, DepositFilter{Status: status, Before: before, Limit: limit + 1})
		page = cutPage(items, limit, func(d DepositItem) uuid.UUID { return d.ID })
		return err
	})
	return page, err
}

// DepositSummary is "Đang giữ cọc" on the store's home page (M6 plan Q2).
func (s *Service) DepositSummary(ctx context.Context, scope tenant.Scope) (DepositSummary, error) {
	if err := require(scope, permission.DepositCreate); err != nil {
		return DepositSummary{}, err
	}
	var out DepositSummary
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := depositStore(ctx, r, scope); err != nil {
			return err
		}
		var err error
		out, err = r.Deposits.Summary(ctx, scope.HouseholdID, scope.StoreID)
		return err
	})
	return out, err
}
