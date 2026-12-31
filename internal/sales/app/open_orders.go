package app

import (
	"bytes"
	"context"
	"errors"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
	"familyshop-hub/internal/sales/domain"
)

// OpenOrderView is an open order with the name of its table (UC-17).
type OpenOrderView struct {
	domain.OpenOrderState
	TableName string
}

// OpenOrderInput is what saving a table order sends (BR-35).
type OpenOrderInput struct {
	Lines      []domain.OpenLineInput
	CustomerID *uuid.UUID
	Note       string
}

// OpenOrders lists the store's open orders, oldest first: those without a
// table are waiting to be paid (M7 plan Q4).
func (s *Service) OpenOrders(ctx context.Context, scope tenant.Scope) ([]OpenOrderSummary, error) {
	if err := require(scope, permission.SaleCreate); err != nil {
		return nil, err
	}
	var out []OpenOrderSummary
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := tableStore(ctx, r, scope); err != nil {
			return err
		}
		var err error
		out, err = r.Open.List(ctx, scope.HouseholdID, scope.StoreID)
		return err
	})
	return out, err
}

// OpenOrder returns one open order.
func (s *Service) OpenOrder(ctx context.Context, scope tenant.Scope, id uuid.UUID) (OpenOrderView, error) {
	if err := require(scope, permission.SaleCreate); err != nil {
		return OpenOrderView{}, err
	}
	var out OpenOrderView
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := tableStore(ctx, r, scope); err != nil {
			return err
		}
		o, err := r.Open.Get(ctx, scope.HouseholdID, scope.StoreID, id)
		if err != nil {
			return notFound(err, domain.ErrOpenOrderNotFound)
		}
		out, err = openView(ctx, r, scope, o)
		return err
	})
	return out, err
}

// CreateOpenOrder opens an order at a free table with what was ordered
// (UC-17, M7 plan Q11). It returns created = false with the order already
// open under this id, or at this table: the till then shows that one. The
// table is locked first, so two tills opening it at once make one order.
func (s *Service) CreateOpenOrder(ctx context.Context, scope tenant.Scope, id, tableID uuid.UUID, in OpenOrderInput) (view OpenOrderView, created bool, err error) {
	if err := require(scope, permission.SaleCreate); err != nil {
		return OpenOrderView{}, false, err
	}
	if err := checkDocumentID(id); err != nil {
		return OpenOrderView{}, false, err
	}
	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := writableTableStore(ctx, r, scope); err != nil {
			return err
		}
		if o, err := existingOpenOrder(ctx, r, scope, id, tableID); !errors.Is(err, ErrNotFound) {
			if err == nil {
				view, err = openView(ctx, r, scope, o)
			}
			return err
		}
		if err := newDocumentID(ctx, r, scope, id); err != nil {
			return err
		}
		if err := lockTable(ctx, r, scope, tableID); err != nil {
			return err
		}
		// Opened by another till while this one waited for the table.
		if o, err := r.Open.OfTable(ctx, scope.HouseholdID, scope.StoreID, tableID); !errors.Is(err, ErrNotFound) {
			if err == nil {
				view, err = openView(ctx, r, scope, o)
			}
			return err
		}
		c, err := openChange(ctx, r, scope, in, nil)
		if err != nil {
			return err
		}
		o, err := domain.OpenTableOrder(id, scope.HouseholdID, scope.StoreID, tableID, scope.UserID, s.clock.Now(), c)
		if err != nil {
			return err
		}
		if err := r.Open.Insert(ctx, o); err != nil {
			return err
		}
		if err := markOptions(ctx, r, scope, o); err != nil {
			return err
		}
		created = true
		view, err = openView(ctx, r, scope, o)
		return err
	})
	if errors.Is(err, ErrDuplicate) {
		// The same id or the same table committed first: show that order.
		created = false
		err = s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
			o, err := existingOpenOrder(ctx, r, scope, id, tableID)
			if err == nil {
				view, err = openView(ctx, r, scope, o)
			}
			return err
		})
	}
	if err != nil {
		return OpenOrderView{}, false, err
	}
	return view, created, nil
}

// existingOpenOrder returns the open order of id, else the one at the
// table, else ErrNotFound.
func existingOpenOrder(ctx context.Context, r Repos, scope tenant.Scope, id, tableID uuid.UUID) (domain.OpenOrder, error) {
	o, err := r.Open.Get(ctx, scope.HouseholdID, scope.StoreID, id)
	if errors.Is(err, ErrNotFound) {
		return r.Open.OfTable(ctx, scope.HouseholdID, scope.StoreID, tableID)
	}
	return o, err
}

// newDocumentID refuses an id an order was already paid under: the open
// order would become that order (ADR-0006).
func newDocumentID(ctx context.Context, r Repos, scope tenant.Scope, id uuid.UUID) error {
	_, err := r.Orders.Get(ctx, scope.HouseholdID, scope.StoreID, id)
	switch {
	case err == nil:
		return domain.ErrDocumentIDTaken
	case errors.Is(err, ErrNotFound):
		return nil
	default:
		return err
	}
}

// lockTable locks an active table of the store, so opening an order on
// it, moving one to it and archiving it take turns (Q10).
func lockTable(ctx context.Context, r Repos, scope tenant.Scope, id uuid.UUID) error {
	t, err := r.Tables.GetForUpdate(ctx, scope.HouseholdID, scope.StoreID, id)
	if err != nil {
		return notFound(err, domain.ErrTableNotFound)
	}
	if t.Status != domain.TableActive {
		return domain.ErrTableNotFound
	}
	return nil
}

// openChange checks what a till saves: the customer, and the lines priced
// against the saved ones and, for new lines, the products as they are now
// (Q11).
func openChange(ctx context.Context, r Repos, scope tenant.Scope, in OpenOrderInput, saved []domain.OpenLine) (domain.OpenOrderChange, error) {
	if in.CustomerID != nil {
		_, err := r.Customers.Customer(ctx, scope.HouseholdID, *in.CustomerID)
		if errors.Is(err, ErrNotFound) {
			return domain.OpenOrderChange{}, domain.ErrCustomerNotFound.WithFields(
				kernel.FieldError{Field: "customerId", Message: "Khách không còn trong danh sách"})
		}
		if err != nil {
			return domain.OpenOrderChange{}, err
		}
	}
	var ids []uuid.UUID
	for _, l := range in.Lines {
		if l.LineNo == nil {
			ids = append(ids, l.ProductID)
		}
	}
	products := map[uuid.UUID]domain.Product{}
	if len(ids) > 0 {
		var err error
		if products, err = r.Products.Products(ctx, scope.HouseholdID, scope.StoreID, ids); err != nil {
			return domain.OpenOrderChange{}, err
		}
	}
	lines, err := domain.PriceOpenLines(in.Lines, saved, products)
	if err != nil {
		return domain.OpenOrderChange{}, err
	}
	return domain.OpenOrderChange{Lines: lines, CustomerID: in.CustomerID, Note: in.Note}, nil
}

// markOptions marks the options on an open order used (Q5): from now on
// they are archived instead of deleted.
func markOptions(ctx context.Context, r Repos, scope tenant.Scope, o domain.OpenOrder) error {
	ids := o.State().OptionIDs()
	if len(ids) == 0 {
		return nil
	}
	return r.Products.MarkOptionsUsed(ctx, scope.HouseholdID, scope.StoreID, ids)
}

func openView(ctx context.Context, r Repos, scope tenant.Scope, o domain.OpenOrder) (OpenOrderView, error) {
	v := OpenOrderView{OpenOrderState: o.State()}
	if v.TableID == nil {
		return v, nil
	}
	t, err := r.Tables.Get(ctx, scope.HouseholdID, scope.StoreID, *v.TableID)
	v.TableName = t.Name
	return v, err
}

// changeOpen runs fn on the locked open order id at version, then saves it,
// in one transaction of a writable table store.
func (s *Service) changeOpen(ctx context.Context, scope tenant.Scope, id uuid.UUID, version int,
	fn func(ctx context.Context, r Repos, o *domain.OpenOrder) error) (OpenOrderView, error) {
	if err := require(scope, permission.SaleCreate); err != nil {
		return OpenOrderView{}, err
	}
	var view OpenOrderView
	err := s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		o, err := lockOpen(ctx, r, scope, id, version)
		if err != nil {
			return err
		}
		if err := fn(ctx, r, &o); err != nil {
			return err
		}
		if err := r.Open.Update(ctx, o, version); err != nil {
			return err
		}
		view, err = openView(ctx, r, scope, o)
		return err
	})
	return view, err
}

// lockOpen locks open order id of a writable table store and checks the
// version the till changed.
func lockOpen(ctx context.Context, r Repos, scope tenant.Scope, id uuid.UUID, version int) (domain.OpenOrder, error) {
	if _, err := writableTableStore(ctx, r, scope); err != nil {
		return domain.OpenOrder{}, err
	}
	o, err := r.Open.GetForUpdate(ctx, scope.HouseholdID, scope.StoreID, id)
	if err != nil {
		return domain.OpenOrder{}, notFound(err, domain.ErrOpenOrderNotFound)
	}
	return o, o.CheckVersion(version)
}

// UpdateOpenOrder saves the lines, customer and note of an open order
// (BR-35, Q11): nothing goes to stock or revenue.
func (s *Service) UpdateOpenOrder(ctx context.Context, scope tenant.Scope, id uuid.UUID, version int, in OpenOrderInput) (OpenOrderView, error) {
	return s.changeOpen(ctx, scope, id, version, func(ctx context.Context, r Repos, o *domain.OpenOrder) error {
		c, err := openChange(ctx, r, scope, in, o.State().Lines)
		if err != nil {
			return err
		}
		if err := o.Update(c, s.clock.Now()); err != nil {
			return err
		}
		return markOptions(ctx, r, scope, *o)
	})
}

// MoveOpenOrder moves an open order to a free table (UC-17).
func (s *Service) MoveOpenOrder(ctx context.Context, scope tenant.Scope, id uuid.UUID, version int, tableID uuid.UUID) (OpenOrderView, error) {
	return s.changeOpen(ctx, scope, id, version, func(ctx context.Context, r Repos, o *domain.OpenOrder) error {
		if err := lockTable(ctx, r, scope, tableID); err != nil {
			return err
		}
		other, err := r.Open.OfTable(ctx, scope.HouseholdID, scope.StoreID, tableID)
		switch {
		case err == nil && other.State().ID != id:
			return domain.ErrTableTaken
		case err != nil && !errors.Is(err, ErrNotFound):
			return err
		}
		return o.MoveTo(tableID, s.clock.Now())
	})
}

// MergeOpenOrder moves the lines of open order srcID into order id and
// deletes srcID (UC-17); the till sends the version of both. The two are
// locked in id order, so two merges of the same pair cannot deadlock.
func (s *Service) MergeOpenOrder(ctx context.Context, scope tenant.Scope, id uuid.UUID, version int, srcID uuid.UUID, srcVersion int) (OpenOrderView, error) {
	if err := require(scope, permission.SaleCreate); err != nil {
		return OpenOrderView{}, err
	}
	var view OpenOrderView
	err := s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		var dst, src domain.OpenOrder
		var err error
		if bytes.Compare(id[:], srcID[:]) <= 0 {
			if dst, err = lockOpen(ctx, r, scope, id, version); err == nil {
				src, err = lockOpen(ctx, r, scope, srcID, srcVersion)
			}
		} else if src, err = lockOpen(ctx, r, scope, srcID, srcVersion); err == nil {
			dst, err = lockOpen(ctx, r, scope, id, version)
		}
		if err != nil {
			return err
		}
		if err := dst.Absorb(src, s.clock.Now()); err != nil {
			return err
		}
		if err := r.Open.Delete(ctx, scope.HouseholdID, scope.StoreID, srcID); err != nil {
			return err
		}
		if err := r.Open.Update(ctx, dst, version); err != nil {
			return err
		}
		view, err = openView(ctx, r, scope, dst)
		return err
	})
	return view, err
}

// SplitOpenOrder moves parts of an open order's lines to a new open order
// newID, without a table, to be paid on its own (UC-17, M7 plan Q4).
func (s *Service) SplitOpenOrder(ctx context.Context, scope tenant.Scope, id uuid.UUID, version int, newID uuid.UUID, parts []domain.SplitPart) (order, split OpenOrderView, err error) {
	if err := require(scope, permission.SaleCreate); err != nil {
		return OpenOrderView{}, OpenOrderView{}, err
	}
	if newID.Version() != 7 {
		return OpenOrderView{}, OpenOrderView{}, kernel.NewValidationError(
			kernel.FieldError{Field: "newOrderId", Message: "Mã đơn phải là UUID v7"})
	}
	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		o, err := lockOpen(ctx, r, scope, id, version)
		if err != nil {
			return err
		}
		if _, err := r.Open.Get(ctx, scope.HouseholdID, scope.StoreID, newID); err == nil {
			return domain.ErrDocumentIDTaken
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := newDocumentID(ctx, r, scope, newID); err != nil {
			return err
		}
		part, err := o.SplitOff(newID, parts, scope.UserID, s.clock.Now())
		if err != nil {
			return err
		}
		if err := r.Open.Update(ctx, o, version); err != nil {
			return err
		}
		if err := r.Open.Insert(ctx, part); err != nil {
			if errors.Is(err, ErrDuplicate) {
				return domain.ErrDocumentIDTaken
			}
			return err
		}
		if order, err = openView(ctx, r, scope, o); err != nil {
			return err
		}
		split, err = openView(ctx, r, scope, part)
		return err
	})
	if err != nil {
		return OpenOrderView{}, OpenOrderView{}, err
	}
	return order, split, nil
}

// DeleteOpenOrder deletes an open order (UC-17): it was never revenue nor
// stock, so nothing is reversed (BR-35). Staff may do it, since they change
// orders freely; the log keeps its lines (Q11).
func (s *Service) DeleteOpenOrder(ctx context.Context, scope tenant.Scope, id uuid.UUID, version int) error {
	if err := require(scope, permission.SaleCreate); err != nil {
		return err
	}
	return s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		o, err := lockOpen(ctx, r, scope, id, version)
		if err != nil {
			return err
		}
		if err := r.Open.Delete(ctx, scope.HouseholdID, scope.StoreID, id); err != nil {
			return err
		}
		st := o.State()
		lines := make([]map[string]any, 0, len(st.Lines))
		for _, l := range st.Lines {
			lines = append(lines, map[string]any{"productId": l.ProductID, "productName": l.ProductName,
				"quantity": l.Quantity.String(), "unitPrice": l.UnitPrice, "options": l.Options})
		}
		return r.Audit.Record(ctx, audit.Entry{
			HouseholdID: scope.HouseholdID, StoreID: scope.StoreID, ActorID: scope.UserID,
			Action: "open_order.deleted", TargetType: "open_order", TargetID: id,
			Before: map[string]any{"tableId": st.TableID, "total": st.Total(), "lines": lines},
		})
	})
}

// CompleteOpenOrder pays an open order (UC-17, ADR-0006): the order of the
// same id is made by the counter sale's own path, from the lines at the
// prices they were saved with (Q11), and the open order goes, all in one
// transaction. Paid already, it returns that order with created = false:
// a resend, or the loser of two tills paying at once, which waited on the
// lock until the open order was gone.
func (s *Service) CompleteOpenOrder(ctx context.Context, scope tenant.Scope, id uuid.UUID, version int, in domain.OrderInput) (view OrderView, created bool, err error) {
	if err := require(scope, permission.SaleCreate); err != nil {
		return OrderView{}, false, err
	}
	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		st, err := tableStore(ctx, r, scope)
		if err != nil {
			return err
		}
		o, err := r.Open.GetForUpdate(ctx, scope.HouseholdID, scope.StoreID, id)
		if errors.Is(err, ErrNotFound) {
			if view, err = r.Orders.Get(ctx, scope.HouseholdID, scope.StoreID, id); err != nil {
				return notFound(err, domain.ErrOpenOrderNotFound)
			}
			view.Store = st
			return nil
		}
		if err != nil {
			return err
		}
		if err := o.CheckVersion(version); err != nil {
			return err
		}
		draft, err := o.Draft(in)
		if err != nil {
			return err
		}
		if view, err = s.create(ctx, r, scope, draft); err != nil {
			return err
		}
		created = true
		return r.Open.Delete(ctx, scope.HouseholdID, scope.StoreID, id)
	})
	if err != nil {
		return OrderView{}, false, err
	}
	if created {
		// TAX-04, as for a counter sale.
		if err := s.invoices.Issue(ctx, view.OrderState); err != nil {
			s.logger.ErrorContext(ctx, "issue invoice", "order_id", view.ID, "err", err)
		}
	}
	return view, created, nil
}

// OpenOrderCounter lets setup count a store's open orders inside its own
// transaction (UC-08, M7 plan Q12).
type OpenOrderCounter struct{ open OpenOrderRepository }

// NewOpenOrderCounter returns a counter over the open orders of one
// transaction.
func NewOpenOrderCounter(open OpenOrderRepository) OpenOrderCounter { return OpenOrderCounter{open} }

// Count returns how many open orders the store has.
func (c OpenOrderCounter) Count(ctx context.Context, householdID, storeID uuid.UUID) (int, error) {
	return c.open.Count(ctx, householdID, storeID)
}
