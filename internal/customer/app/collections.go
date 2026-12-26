package app

import (
	"bytes"
	"context"
	"errors"

	"github.com/google/uuid"

	"familyshop-hub/internal/customer/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
)

// CollectDebt records money a customer paid towards their debts at the
// scope's store (UC-24): it pays the oldest debts first (BR-22) and writes
// the cash entry, which is not revenue (BR-31). It returns created = false
// when the collection was already recorded with this id and the same
// content (BR-17).
func (s *Service) CollectDebt(ctx context.Context, scope tenant.Scope, id uuid.UUID, in domain.CollectionInput) (view CollectionView, created bool, err error) {
	if err := require(scope, permission.DebtCollect); err != nil {
		return CollectionView{}, false, err
	}
	if id.Version() != 7 {
		return CollectionView{}, false, kernel.NewValidationError(kernel.FieldError{Field: "id", Message: "Mã biên nhận phải là UUID v7"})
	}
	draft, err := domain.NewCollectionDraft(id, in)
	if err != nil {
		return CollectionView{}, false, err
	}
	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		existing, err := storedCollection(ctx, r, scope, draft)
		if err == nil {
			view = existing
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		if view, err = s.collect(ctx, r, scope, draft); err != nil {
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
			view, err = storedCollection(ctx, r, scope, draft)
			return notFound(err, domain.ErrDocumentIDTaken)
		})
	}
	if err != nil {
		return CollectionView{}, false, err
	}
	return view, created, nil
}

// storedCollection returns the collection already recorded at the store
// with the draft's id, or ErrNotFound. Other content under the same id is
// ErrDocumentIDTaken.
func storedCollection(ctx context.Context, r Repos, scope tenant.Scope, draft domain.CollectionDraft) (CollectionView, error) {
	v, err := r.Collections.Get(ctx, scope.HouseholdID, scope.StoreID, draft.ID())
	if err != nil {
		return CollectionView{}, err
	}
	if !bytes.Equal(v.Hash, draft.Hash()) {
		return CollectionView{}, domain.ErrDocumentIDTaken
	}
	return receipt(ctx, r, scope, v)
}

// receipt adds what the receipt prints that the collection does not hold:
// the customer as they are now and the store's header.
func receipt(ctx context.Context, r Repos, scope tenant.Scope, v CollectionView) (CollectionView, error) {
	var err error
	if v.Customer, err = r.Customers.Get(ctx, scope.HouseholdID, v.CustomerID); err != nil {
		return CollectionView{}, err
	}
	if v.Store, err = r.Stores.Store(ctx, scope.HouseholdID, scope.StoreID); err != nil {
		return CollectionView{}, err
	}
	return v, nil
}

// collect is the write part of CollectDebt, inside its transaction.
func (s *Service) collect(ctx context.Context, r Repos, scope tenant.Scope, draft domain.CollectionDraft) (CollectionView, error) {
	st, err := customerStore(ctx, r, scope)
	if err != nil {
		return CollectionView{}, err
	}
	if st.ReadOnly != nil {
		return CollectionView{}, st.ReadOnly
	}
	if _, err := r.Customers.Get(ctx, scope.HouseholdID, draft.CustomerID()); err != nil {
		return CollectionView{}, notFound(err, domain.ErrCustomerNotFound)
	}
	accounts, err := r.Stores.PaymentAccounts(ctx, scope.HouseholdID, scope.StoreID)
	if err != nil {
		return CollectionView{}, err
	}
	if err := checkAccount(draft.Method(), draft.AccountID(), accounts); err != nil {
		return CollectionView{}, err
	}

	// Locking the customer's debts queues collections for them, so two
	// cannot pay the same debt. A second request with the same id waits
	// here too; once it goes on the first has committed, and checking again
	// turns it into ErrDuplicate before it pays anything twice or is
	// refused for what is now left (BR-17, BR-22).
	open, err := r.Receivables.OpenForUpdate(ctx, scope.HouseholdID, scope.StoreID, draft.CustomerID())
	if err != nil {
		return CollectionView{}, err
	}
	if _, err := r.Collections.Get(ctx, scope.HouseholdID, scope.StoreID, draft.ID()); err == nil {
		return CollectionView{}, ErrDuplicate
	} else if !errors.Is(err, ErrNotFound) {
		return CollectionView{}, err
	}

	c, err := draft.Collect(open, scope.HouseholdID, scope.StoreID, scope.UserID, s.clock.Now())
	if err != nil {
		return CollectionView{}, err
	}
	// Collect paid open[0:n] in place, the n debts it has allocations for.
	for _, d := range open[:len(c.Allocations)] {
		if err := r.Receivables.Update(ctx, d); err != nil {
			return CollectionView{}, err
		}
	}
	if err := r.Collections.Insert(ctx, c); err != nil {
		return CollectionView{}, err
	}
	if err := r.Cash.RecordCollection(ctx, CashEntry{
		HouseholdID: c.HouseholdID, StoreID: c.StoreID, Amount: c.Amount, Method: c.Method, AccountID: c.AccountID,
		CollectionID: c.ID, CreatedBy: c.CreatedBy,
	}); err != nil {
		return CollectionView{}, err
	}
	view, err := r.Collections.Get(ctx, scope.HouseholdID, scope.StoreID, c.ID)
	if err != nil {
		return CollectionView{}, err
	}
	return receipt(ctx, r, scope, view)
}

// checkAccount checks where a transfer or e-wallet payment went, as for
// orders (M4 plan Q4): an active account of the method's kind, required
// when the business entity has one.
func checkAccount(m domain.Method, accountID *uuid.UUID, accounts []PaymentAccount) error {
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
		return kernel.NewValidationError(kernel.FieldError{Field: "accountId", Message: "Hãy chọn tài khoản nhận tiền"})
	case accountID == nil:
		return nil
	default:
		return kernel.NewValidationError(kernel.FieldError{Field: "accountId", Message: "Tài khoản không còn dùng hoặc không đúng hình thức"})
	}
}

// Collection returns a collection of the store with what its receipt
// prints, to print it again (M5 plan Q3).
func (s *Service) Collection(ctx context.Context, scope tenant.Scope, id uuid.UUID) (CollectionView, error) {
	if err := require(scope, permission.DebtCollect); err != nil {
		return CollectionView{}, err
	}
	var view CollectionView
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := customerStore(ctx, r, scope); err != nil {
			return err
		}
		v, err := r.Collections.Get(ctx, scope.HouseholdID, scope.StoreID, id)
		if err != nil {
			return notFound(err, domain.ErrCollectionNotFound)
		}
		view, err = receipt(ctx, r, scope, v)
		return err
	})
	return view, err
}
