package app

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"

	"familyshop-hub/internal/customer/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
)

// phoneLike is a search term made of digits, as typed into a phone field.
var phoneLike = regexp.MustCompile(`^\+?[0-9]+$`)

// SearchQuery is what a person typed to find customers.
type SearchQuery struct {
	Text   string
	Owing  bool
	Limit  int
	Cursor *uuid.UUID
}

// Customers finds customers of the whole household from a store (UC-22,
// Q7): by the first digits of their phone or a part of their name without
// accents. Each comes with what they owe at this store only (BR-21).
func (s *Service) Customers(ctx context.Context, scope tenant.Scope, q SearchQuery) (Page[CustomerHit], error) {
	if err := require(scope, permission.CustomerView); err != nil {
		return Page[CustomerHit]{}, err
	}
	limit, err := pageLimit(q.Limit)
	if err != nil {
		return Page[CustomerHit]{}, err
	}
	f := SearchFilter{Owing: q.Owing, After: q.Cursor, Limit: limit + 1}
	if text := strings.TrimSpace(q.Text); text != "" {
		f.NamePart = &text
		if digits := strings.NewReplacer(" ", "", ".", "", "-", "").Replace(text); phoneLike.MatchString(digits) {
			if rest, ok := strings.CutPrefix(digits, "+84"); ok {
				digits = "0" + rest
			}
			digits = strings.TrimPrefix(digits, "+")
			f.PhonePrefix = &digits
		}
	}
	var hits []CustomerHit
	err = s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := customerStore(ctx, r, scope); err != nil {
			return err
		}
		hits, err = r.Customers.Search(ctx, scope.HouseholdID, scope.StoreID, f)
		return err
	})
	if err != nil {
		return Page[CustomerHit]{}, err
	}
	return cutPage(hits, limit, func(h CustomerHit) uuid.UUID { return h.ID }), nil
}

// CreateCustomer adds a customer to the household from a store (UC-22).
// A phone already in the household gives back that customer, unchanged,
// with existing = true (BR-20); so does a race with another request adding
// the same phone.
func (s *Service) CreateCustomer(ctx context.Context, scope tenant.Scope, in domain.DetailsInput) (c domain.Customer, existing bool, err error) {
	if err := require(scope, permission.CustomerView); err != nil {
		return domain.Customer{}, false, err
	}
	d, err := domain.ParseDetails(in)
	if err != nil {
		return domain.Customer{}, false, err
	}
	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		st, err := customerStore(ctx, r, scope)
		if err != nil {
			return err
		}
		if st.ReadOnly != nil {
			return st.ReadOnly
		}
		if d.Phone != nil {
			c, err = r.Customers.GetByPhone(ctx, scope.HouseholdID, *d.Phone)
			if err == nil {
				existing = true
				return nil
			}
			if !errors.Is(err, ErrNotFound) {
				return err
			}
		}
		c = domain.NewCustomer(kernel.NewID(), scope.HouseholdID, scope.StoreID, scope.UserID, d, s.clock.Now())
		return r.Customers.Insert(ctx, c)
	})
	if errors.Is(err, ErrPhoneTaken) {
		// Another request added the phone first and this transaction
		// rolled back: answer with that customer.
		existing = true
		err = s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
			var err error
			c, err = r.Customers.GetByPhone(ctx, scope.HouseholdID, *d.Phone)
			return err
		})
	}
	if err != nil {
		return domain.Customer{}, false, err
	}
	return c, existing, nil
}

// UpdateCustomer changes a customer's details; every role that finds
// customers may (Q2). A phone of another customer of the household is
// refused (BR-20).
func (s *Service) UpdateCustomer(ctx context.Context, scope tenant.Scope, id uuid.UUID, in domain.DetailsInput) (domain.Customer, error) {
	if err := require(scope, permission.CustomerView); err != nil {
		return domain.Customer{}, err
	}
	d, err := domain.ParseDetails(in)
	if err != nil {
		return domain.Customer{}, err
	}
	var c domain.Customer
	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		st, err := customerStore(ctx, r, scope)
		if err != nil {
			return err
		}
		if st.ReadOnly != nil {
			return st.ReadOnly
		}
		if c, err = r.Customers.Get(ctx, scope.HouseholdID, id); err != nil {
			return notFound(err, domain.ErrCustomerNotFound)
		}
		c.Edit(d, s.clock.Now())
		return r.Customers.Update(ctx, c)
	})
	if errors.Is(err, ErrPhoneTaken) {
		return domain.Customer{}, domain.ErrPhoneTaken
	}
	return c, err
}

// StorePurchases is a customer's history at one store (UC-23).
type StorePurchases struct {
	OrderCount int
	Total      kernel.Money // completed orders only (Q8)
	Debt       kernel.Money
}

// CustomerDetail is a customer as seen from one store.
type CustomerDetail struct {
	Customer  domain.Customer
	Store     StorePurchases
	OpenDebts []domain.Receivable // oldest first
}

// Customer returns a customer with what they bought and owe at the scope's
// store, and nothing of other stores (UC-23, BR-21).
func (s *Service) Customer(ctx context.Context, scope tenant.Scope, id uuid.UUID) (CustomerDetail, error) {
	if err := require(scope, permission.CustomerHistoryStore); err != nil {
		return CustomerDetail{}, err
	}
	var v CustomerDetail
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := customerStore(ctx, r, scope); err != nil {
			return err
		}
		var err error
		if v.Customer, err = r.Customers.Get(ctx, scope.HouseholdID, id); err != nil {
			return notFound(err, domain.ErrCustomerNotFound)
		}
		storeID := scope.StoreID
		bought, err := r.Purchases.ByStore(ctx, scope.HouseholdID, id, &storeID)
		if err != nil {
			return err
		}
		if v.OpenDebts, err = r.Receivables.Open(ctx, scope.HouseholdID, scope.StoreID, id); err != nil {
			return err
		}
		p := bought[scope.StoreID]
		v.Store = StorePurchases{OrderCount: p.OrderCount, Total: p.Total}
		for _, d := range v.OpenDebts {
			v.Store.Debt += d.Remaining
		}
		return nil
	})
	return v, err
}

// StoreLine is what a customer bought and owes at one store.
type StoreLine struct {
	StoreName
	StorePurchases
}

// HouseholdSummary is a customer across the household's stores.
type HouseholdSummary struct {
	Total  kernel.Money
	Debt   kernel.Money
	Stores []StoreLine // stores they bought at or owe to, by name
}

// CustomerSummary returns what a customer bought and owes at each store of
// the household, closed ones included; only the owner may see it (UC-23,
// BR-21).
func (s *Service) CustomerSummary(ctx context.Context, scope tenant.Scope, id uuid.UUID) (HouseholdSummary, error) {
	if !permission.Can(scope, permission.CustomerHistoryHousehold) {
		return HouseholdSummary{}, tenant.ErrForbidden
	}
	var sum HouseholdSummary
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := r.Customers.Get(ctx, scope.HouseholdID, id); err != nil {
			return notFound(err, domain.ErrCustomerNotFound)
		}
		bought, err := r.Purchases.ByStore(ctx, scope.HouseholdID, id, nil)
		if err != nil {
			return err
		}
		debts, err := r.Receivables.DebtByStore(ctx, scope.HouseholdID, id)
		if err != nil {
			return err
		}
		stores, err := r.Stores.Stores(ctx, scope.HouseholdID)
		if err != nil {
			return err
		}
		for _, st := range stores {
			p, debt := bought[st.ID], debts[st.ID]
			if p.OrderCount == 0 && debt == 0 {
				continue
			}
			sum.Stores = append(sum.Stores, StoreLine{StoreName: st,
				StorePurchases: StorePurchases{OrderCount: p.OrderCount, Total: p.Total, Debt: debt}})
			sum.Total += p.Total
			sum.Debt += debt
		}
		slices.SortFunc(sum.Stores, func(a, b StoreLine) int { return strings.Compare(a.Name, b.Name) })
		return nil
	})
	return sum, err
}

// DebtSummary counts the customers who owe the scope's store and what they
// owe, for the store's home page (Q15).
func (s *Service) DebtSummary(ctx context.Context, scope tenant.Scope) (DebtSummary, error) {
	if err := require(scope, permission.CustomerHistoryStore); err != nil {
		return DebtSummary{}, err
	}
	var sum DebtSummary
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := customerStore(ctx, r, scope); err != nil {
			return err
		}
		var err error
		sum, err = r.Receivables.StoreSummary(ctx, scope.HouseholdID, scope.StoreID)
		return err
	})
	return sum, err
}
