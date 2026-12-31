package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
	"familyshop-hub/internal/sales/domain"
)

// posStore loads the scope's store and refuses one without counter sales:
// the operation does not exist there.
func posStore(ctx context.Context, r Repos, scope tenant.Scope) (Store, error) {
	st, err := r.Stores.Store(ctx, scope.HouseholdID, scope.StoreID)
	if err != nil {
		return Store{}, err
	}
	if !st.POS {
		return Store{}, domain.ErrCapabilityMissing
	}
	return st, nil
}

// CreateOrder records a counter sale (UC-16). It returns created = false
// when the order was already recorded with this id and the same content:
// a resend, even one racing the first request, gives back the stored order
// (BR-17, Q7).
func (s *Service) CreateOrder(ctx context.Context, scope tenant.Scope, id uuid.UUID, in domain.OrderInput) (view OrderView, created bool, err error) {
	if err := require(scope, permission.SaleCreate); err != nil {
		return OrderView{}, false, err
	}
	if err := checkDocumentID(id); err != nil {
		return OrderView{}, false, err
	}
	draft, err := domain.NewOrderDraft(id, in)
	if err != nil {
		return OrderView{}, false, err
	}
	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		existing, err := stored(ctx, r, scope, draft)
		if err == nil {
			view = existing
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		if view, err = s.create(ctx, r, scope, draft); err != nil {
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
			view, err = stored(ctx, r, scope, draft)
			return notFound(err, domain.ErrDocumentIDTaken)
		})
	}
	if err != nil {
		return OrderView{}, false, err
	}
	if created {
		// TAX-04: the order stands whatever happens to its invoice (Q19).
		if err := s.invoices.Issue(ctx, view.OrderState); err != nil {
			s.logger.ErrorContext(ctx, "issue invoice", "order_id", view.ID, "err", err)
		}
	}
	return view, created, nil
}

// stored returns the order already recorded with the draft's id, with the
// store for its header, or ErrNotFound. Another content under the same id
// is ErrDocumentIDTaken (Q7).
func stored(ctx context.Context, r Repos, scope tenant.Scope, draft domain.OrderDraft) (OrderView, error) {
	v, err := r.Orders.Get(ctx, scope.HouseholdID, scope.StoreID, draft.ID())
	if err != nil {
		return OrderView{}, err
	}
	if err := domain.RestoreOrder(v.OrderState).CheckResend(scope.StoreID, draft); err != nil {
		return OrderView{}, err
	}
	if v.Store, err = r.Stores.Store(ctx, scope.HouseholdID, scope.StoreID); err != nil {
		return OrderView{}, err
	}
	return v, nil
}

// create is the write part of CreateOrder, inside its transaction.
func (s *Service) create(ctx context.Context, r Repos, scope tenant.Scope, draft domain.OrderDraft) (OrderView, error) {
	st, err := posStore(ctx, r, scope)
	if err != nil {
		return OrderView{}, err
	}
	if st.ReadOnly != nil {
		return OrderView{}, st.ReadOnly
	}
	customer, err := orderCustomer(ctx, r, scope, draft)
	if err != nil {
		return OrderView{}, err
	}
	products, err := r.Products.Products(ctx, scope.HouseholdID, scope.StoreID, draft.ProductIDs())
	if err != nil {
		return OrderView{}, err
	}
	priced, err := draft.Price(products, discountLimit(scope, st))
	if err != nil {
		return OrderView{}, err
	}
	accounts, err := r.Stores.PaymentAccounts(ctx, scope.HouseholdID, scope.StoreID)
	if err != nil {
		return OrderView{}, err
	}
	if err := checkAccounts(draft.Payments(), accounts); err != nil {
		return OrderView{}, err
	}

	// Taking the number locks the store's counter for the day until commit,
	// so a second request with the same id waits here. Once it goes on, the
	// first has committed and the order is visible: checking again turns
	// the resend into ErrDuplicate before it touches stock, which would
	// otherwise be taken a second time or refused for lack of it (Q7, the
	// lesson of 3cc9898).
	now := s.clock.Now()
	seq, err := r.Orders.NextNumber(ctx, scope.HouseholdID, scope.StoreID, kernel.BusinessDate(now))
	if err != nil {
		return OrderView{}, err
	}
	if _, err := r.Orders.Get(ctx, scope.HouseholdID, scope.StoreID, draft.ID()); err == nil {
		return OrderView{}, ErrDuplicate
	} else if !errors.Is(err, ErrNotFound) {
		return OrderView{}, err
	}

	// UC-19: the deposits the order takes off, locked before their units,
	// as cancelling a deposit does, and checked against them (BR-18).
	deposits, err := takeDeposits(ctx, r, scope, draft, &priced)
	if err != nil {
		return OrderView{}, err
	}
	var lines []StockLine
	var units []SerialLine
	for _, l := range priced.Lines() {
		switch {
		case l.Tracking == domain.TrackingQuantity:
			lines = append(lines, StockLine{LineNo: l.LineNo, ProductID: l.ProductID, Quantity: l.Quantity})
		case l.SerialUnitID != nil:
			units = append(units, SerialLine{LineNo: l.LineNo, ProductID: l.ProductID, UnitID: *l.SerialUnitID,
				DepositID: priced.DepositFor(*l.SerialUnitID)})
		}
	}
	// UC-18: the units are locked and checked first, so a phone sold by
	// someone else refuses the order before any counted stock is taken.
	serials := map[int]domain.SerialCost{}
	if len(units) > 0 {
		if serials, err = r.Stock.TakeSerials(ctx, scope, units); err != nil {
			return OrderView{}, err
		}
	}
	// BR-14: what the recipes and options take, as they are now (M7 plan
	// Q8), taken from stock with the lines' own stock.
	needs, err := ingredientNeeds(ctx, r, scope, &priced)
	if err != nil {
		return OrderView{}, err
	}
	taken := StockCosts{Lines: map[int]domain.LineCost{}}
	if len(lines) > 0 || len(needs) > 0 { // NONE products take no stock and cost 0 (Q3)
		if taken, err = r.Stock.Consume(ctx, scope, draft.ID(), lines, needs); err != nil {
			return OrderView{}, err
		}
	}
	ingredients, err := domain.IngredientCosts(needs, taken.Ingredients)
	if err != nil {
		return OrderView{}, err
	}
	order, err := priced.Complete(domain.Completion{
		HouseholdID: scope.HouseholdID, StoreID: scope.StoreID, By: scope.UserID, At: now, Seq: seq, Costs: taken.Lines,
		Ingredients: ingredients, Serials: serials, Customer: customer,
	})
	if err != nil {
		return OrderView{}, err
	}
	if err := r.Orders.Insert(ctx, order); err != nil {
		return OrderView{}, err
	}
	if len(units) > 0 {
		sold := make([]SoldSerial, 0, len(units))
		for _, l := range order.State().SerialLines() {
			sold = append(sold, SoldSerial{SerialLine: SerialLine{LineNo: l.LineNo, ProductID: l.ProductID,
				UnitID: *l.SerialUnitID, DepositID: priced.DepositFor(*l.SerialUnitID)}, WarrantyUntil: l.WarrantyUntil})
		}
		if err := r.Stock.SellSerials(ctx, scope, order.State().ID, sold); err != nil {
			return OrderView{}, err
		}
	}
	for _, d := range deposits {
		if err := d.Apply(order.State().ID); err != nil {
			return OrderView{}, err
		}
		if err := r.Deposits.Update(ctx, *d); err != nil {
			return OrderView{}, err
		}
	}
	if err := r.Stores.MarkHasTransactions(ctx, scope.HouseholdID, scope.StoreID); err != nil {
		return OrderView{}, err
	}
	if err := r.Products.MarkHaveTransactions(ctx, scope.HouseholdID, scope.StoreID, draft.ProductIDs()); err != nil {
		return OrderView{}, err
	}
	if ids := order.State().OptionIDs(); len(ids) > 0 {
		if err := r.Products.MarkOptionsUsed(ctx, scope.HouseholdID, scope.StoreID, ids); err != nil {
			return OrderView{}, err
		}
	}
	if customer != nil {
		if err := r.Customers.RecordSale(ctx, order.State(), order.State().Debt()); err != nil {
			return OrderView{}, err
		}
	}
	view, err := r.Orders.Get(ctx, scope.HouseholdID, scope.StoreID, draft.ID())
	if err != nil {
		return OrderView{}, err
	}
	view.Store = st
	return view, nil
}

// orderCustomer returns the draft's customer as the order keeps them, nil
// without one. It runs before pricing, so a stale customer shows before a
// moved price.
func orderCustomer(ctx context.Context, r Repos, scope tenant.Scope, draft domain.OrderDraft) (*domain.Customer, error) {
	id := draft.CustomerID()
	if id == nil {
		return nil, nil
	}
	c, err := r.Customers.Customer(ctx, scope.HouseholdID, *id)
	if errors.Is(err, ErrNotFound) {
		return nil, domain.ErrCustomerNotFound.WithFields(kernel.FieldError{Field: "customerId", Message: "Khách không còn trong danh sách"})
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// checkAccounts checks where transfers and e-wallet payments went (Q4): an
// active account of the method's kind, required when the business entity
// has one.
func checkAccounts(payments []domain.Payment, accounts []PaymentAccount) error {
	byID := map[uuid.UUID]PaymentAccount{}
	has := map[domain.PaymentMethod]bool{}
	for _, a := range accounts {
		byID[a.ID] = a
		has[a.Method] = true
	}
	var fields []kernel.FieldError
	for i, p := range payments {
		if !p.Method.NeedsAccount() {
			continue
		}
		field := fmt.Sprintf("payments[%d].accountId", i)
		switch {
		case p.AccountID == nil && has[p.Method]:
			fields = append(fields, kernel.FieldError{Field: field, Message: "Hãy chọn tài khoản nhận tiền"})
		case p.AccountID == nil:
		case byID[*p.AccountID].Method != p.Method:
			fields = append(fields, kernel.FieldError{Field: field, Message: "Tài khoản không còn dùng hoặc không đúng hình thức"})
		}
	}
	if fields != nil {
		return kernel.NewValidationError(fields...)
	}
	return nil
}

// Order returns an order with what its invoice prints (UC-16, UC-21).
// Staff see only the orders they made; another's is not found (Q2).
func (s *Service) Order(ctx context.Context, scope tenant.Scope, id uuid.UUID) (OrderView, error) {
	if err := require(scope, permission.SaleCreate); err != nil {
		return OrderView{}, err
	}
	var view OrderView
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		st, err := posStore(ctx, r, scope)
		if err != nil {
			return err
		}
		view, err = r.Orders.Get(ctx, scope.HouseholdID, scope.StoreID, id)
		if err != nil {
			return notFound(err, domain.ErrOrderNotFound)
		}
		if !seesAllOrders(scope) && view.CreatedBy != scope.UserID {
			return domain.ErrOrderNotFound
		}
		view.Store = st
		return nil
	})
	return view, err
}

// takeDeposits locks the deposits the draft's DEPOSIT payments name and
// checks them against the order (BR-18, UC-19). It returns them, to apply
// once the order is written.
func takeDeposits(ctx context.Context, r Repos, scope tenant.Scope, draft domain.OrderDraft, priced *domain.PricedOrder) ([]*domain.Deposit, error) {
	ids := draft.DepositIDs()
	if len(ids) == 0 {
		return nil, nil
	}
	locked, err := r.Deposits.Lock(ctx, scope.HouseholdID, scope.StoreID, ids)
	if err != nil {
		return nil, err
	}
	refs := make(map[uuid.UUID]domain.DepositRef, len(locked))
	out := make([]*domain.Deposit, 0, len(locked))
	for id := range locked {
		d := locked[id]
		refs[id] = d.Ref()
		out = append(out, &d)
	}
	if err := priced.TakeDeposits(refs); err != nil {
		return nil, err
	}
	return out, nil
}

// ingredientNeeds works out what the order's lines take as ingredients:
// their recipes came with the products; their options' ingredients are
// read here, as they are now (M7 plan Q8).
func ingredientNeeds(ctx context.Context, r Repos, scope tenant.Scope, priced *domain.PricedOrder) ([]domain.IngredientNeed, error) {
	var ids []uuid.UUID
	for _, l := range priced.Lines() {
		for _, o := range l.Options {
			ids = append(ids, o.OptionID)
		}
	}
	var optionIngredients map[uuid.UUID][]domain.Ingredient
	if len(ids) > 0 {
		var err error
		if optionIngredients, err = r.Products.OptionIngredients(ctx, scope.HouseholdID, scope.StoreID, ids); err != nil {
			return nil, err
		}
	}
	return priced.IngredientNeeds(optionIngredients)
}
