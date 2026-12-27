package app

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
	"familyshop-hub/internal/sales/domain"
)

// CancelOrder cancels a completed order with a reason (UC-20): a reversal of
// every line is recorded on today's date (BR-29), counted stock and serial
// units go back at the cost they were sold with, and the order becomes
// CANCELLED (BR-15). The
// order is locked first, so of two cancellations at once the second finds
// it cancelled (Q12).
func (s *Service) CancelOrder(ctx context.Context, scope tenant.Scope, id uuid.UUID, reason string) (OrderView, error) {
	if err := require(scope, permission.SaleCancel); err != nil {
		return OrderView{}, err
	}
	var view OrderView
	err := s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		st, err := posStore(ctx, r, scope)
		if err != nil {
			return err
		}
		if st.ReadOnly != nil {
			return st.ReadOnly
		}
		order, err := r.Orders.GetForUpdate(ctx, scope.HouseholdID, scope.StoreID, id)
		if err != nil {
			return notFound(err, domain.ErrOrderNotFound)
		}
		cancelled, reversal, err := order.Cancel(kernel.NewID(), scope.UserID, reason, s.clock.Now())
		if err != nil {
			return err
		}
		if order.State().Customer != nil {
			if err := r.Customers.VoidSale(ctx, scope.HouseholdID, scope.StoreID, id); err != nil {
				return err
			}
		}
		held, err := giveDepositsBack(ctx, r, scope, order)
		if err != nil {
			return err
		}
		if err := restoreStock(ctx, r, scope, order, reversal, held); err != nil {
			return err
		}
		if err := r.Orders.Cancel(ctx, cancelled, reversal); err != nil {
			return err
		}
		rs := reversal.State()
		if err := r.Audit.Record(ctx, audit.Entry{
			HouseholdID: scope.HouseholdID, StoreID: scope.StoreID, ActorID: scope.UserID,
			Action: "sales_order.cancelled", TargetType: "sales_order", TargetID: id,
			Before: map[string]any{"status": "COMPLETED", "number": order.State().Number, "total": order.State().Total},
			After:  map[string]any{"status": "CANCELLED", "reversalId": rs.ID},
			Reason: rs.Reason,
		}); err != nil {
			return err
		}
		if view, err = r.Orders.Get(ctx, scope.HouseholdID, scope.StoreID, id); err != nil {
			return err
		}
		view.Store = st
		return nil
	})
	return view, err
}

// giveDepositsBack makes the deposits a cancelled order took off active
// again (UC-20, M6 plan Q10): their money is still in the till, so no cash
// entry. It returns the deposit of each unit, which holds it again.
func giveDepositsBack(ctx context.Context, r Repos, scope tenant.Scope, order domain.Order) (map[uuid.UUID]uuid.UUID, error) {
	ids := order.State().DepositIDs()
	if len(ids) == 0 {
		return nil, nil
	}
	deposits, err := r.Deposits.Lock(ctx, scope.HouseholdID, scope.StoreID, ids)
	if err != nil {
		return nil, err
	}
	held := make(map[uuid.UUID]uuid.UUID, len(deposits))
	for _, id := range ids {
		d, ok := deposits[id]
		if !ok {
			return nil, fmt.Errorf("sales: deposit %s of order %s not found", id, order.State().ID)
		}
		if err := d.Unapply(order.State().ID); err != nil {
			return nil, err
		}
		if err := r.Deposits.Update(ctx, d); err != nil {
			return nil, err
		}
		held[d.State().SerialUnitID] = id
	}
	return held, nil
}

// restoreStock puts the QUANTITY lines of the order back into stock and its
// serial units back in stock, or held again by their deposit. Lines do not store how their product tracks
// stock; the catalog says, and a product's tracking never changes (BR-07).
// A serial line names its unit.
func restoreStock(ctx context.Context, r Repos, scope tenant.Scope, order domain.Order, reversal domain.Reversal,
	held map[uuid.UUID]uuid.UUID) error {
	lines := map[int]domain.Line{}
	ids := make([]uuid.UUID, 0, len(order.State().Lines))
	for _, l := range order.State().Lines {
		lines[l.LineNo] = l
		ids = append(ids, l.ProductID)
	}
	products, err := r.Products.Products(ctx, scope.HouseholdID, scope.StoreID, ids)
	if err != nil {
		return err
	}
	var restore []RestoreLine
	var units []UnsoldSerial
	for _, l := range reversal.State().Lines {
		line := lines[l.LineNo]
		switch {
		case line.SerialUnitID != nil:
			// M6 plan Q11: the unit itself, at its cost as sold.
			var deposit *uuid.UUID
			if id, ok := held[*line.SerialUnitID]; ok {
				deposit = &id
			}
			units = append(units, UnsoldSerial{UnitID: *line.SerialUnitID, UnitCost: l.UnitCost, DepositID: deposit})
		case products[line.ProductID].Tracking == domain.TrackingQuantity:
			restore = append(restore, RestoreLine{ProductID: line.ProductID, Quantity: l.Quantity, UnitCost: l.UnitCost})
		}
	}
	if len(restore) > 0 {
		if err := r.Stock.Restore(ctx, scope, reversal.State().ID, restore); err != nil {
			return err
		}
	}
	if len(units) == 0 {
		return nil
	}
	return r.Stock.UnsellSerials(ctx, scope, order.State().ID, reversal.State().ID, units)
}
