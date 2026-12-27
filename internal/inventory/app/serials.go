package app

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
)

// maxSerialCheck is how many serials one check takes: a receipt line's.
const maxSerialCheck = 200

// SerialResult is what a typed serial would be on a receipt.
type SerialResult int

// Serial results.
const (
	SerialResultUnknown SerialResult = iota
	SerialFree                       // nothing holds it: receive it
	SerialInvalid                    // not 4-40 letters and digits (M6 plan Q6)
	SerialTaken                      // in stock or held somewhere in the household (BR-11)
	SerialSoldBefore                 // sold before: may come in again, with a warning (UC-13)
)

// SerialCheck is the answer for one typed serial.
type SerialCheck struct {
	Input  string
	Serial kernel.Serial // normalized; empty when invalid
	Result SerialResult
	// HereNow: the unit that takes it is at this store (TAKEN only).
	HereNow bool
}

// CheckSerials tells the receipt form, as serials are typed or scanned,
// which would be refused and which were sold before (UC-13, M6 plan Q7).
// The receipt itself checks again.
func (s *Service) CheckSerials(ctx context.Context, scope tenant.Scope, inputs []string) ([]SerialCheck, error) {
	if err := require(scope, permission.StockReceive); err != nil {
		return nil, err
	}
	if len(inputs) == 0 || len(inputs) > maxSerialCheck {
		return nil, kernel.NewValidationError(kernel.FieldError{Field: "serials",
			Message: fmt.Sprintf("Kiểm tra từ 1 đến %d IMEI/số khung một lần", maxSerialCheck)})
	}
	out := make([]SerialCheck, len(inputs))
	var valid []kernel.Serial
	for i, in := range inputs {
		out[i].Input = in
		serial, err := kernel.ParseSerial(in)
		if err != nil {
			out[i].Result = SerialInvalid
			continue
		}
		out[i].Serial, out[i].Result = serial, SerialFree
		valid = append(valid, serial)
	}
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := stockStore(ctx, r, scope); err != nil {
			return err
		}
		if len(valid) == 0 {
			return nil
		}
		matches, err := r.Serials.Find(ctx, scope.HouseholdID, valid)
		if err != nil {
			return err
		}
		for i := range out {
			for _, m := range matches {
				if m.Serial != out[i].Serial {
					continue
				}
				switch m.Status {
				case domain.SerialInStock, domain.SerialReserved:
					out[i].Result, out[i].HereNow = SerialTaken, m.StoreID == scope.StoreID
				case domain.SerialSold:
					if out[i].Result == SerialFree {
						out[i].Result = SerialSoldBefore
					}
				}
			}
		}
		return nil
	})
	return out, err
}

// maxUnitList is how many units of one product a list shows.
const maxUnitList = 500

// SerialUnits returns the units of a serial product of the store by serial,
// those with the given status only unless it is nil (UC-18): the till
// lists the units in stock. The handler leaves costs out without cost.view
// (M3 Q13).
func (s *Service) SerialUnits(ctx context.Context, scope tenant.Scope, productID uuid.UUID, status *domain.SerialStatus) ([]domain.SerialUnitState, error) {
	if err := require(scope, permission.StockView); err != nil {
		return nil, err
	}
	var out []domain.SerialUnitState
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := capableStore(ctx, r, scope, func(st Store) bool { return st.SerialStock }); err != nil {
			return err
		}
		products, err := r.Products.Products(ctx, scope.HouseholdID, scope.StoreID, []uuid.UUID{productID})
		if err != nil {
			return err
		}
		if !products[productID].SerialStock {
			return domain.ErrProductNotFound
		}
		units, err := r.Serials.ListProduct(ctx, scope.HouseholdID, scope.StoreID, productID, status, maxUnitList)
		for _, u := range units {
			out = append(out, u.State())
		}
		return err
	})
	return out, err
}

// WarrantyLookup is one unit found by serial (UC-25): what it is, where,
// and its warranty when sold.
type WarrantyLookup struct {
	LookupUnit
	Order *SoldOrder // while sold
	Hold  *Hold      // while held by a deposit
	// UnderWarranty: sold, with a warranty end on or after today in
	// Vietnam (BR-12). The last day still counts.
	UnderWarranty bool
}

// LookupSerial finds every unit that held a serial (UC-25, M6 plan Q12),
// newest first: at the scope's store, or in the whole household for its
// owner (household true). A serial sold and received again has two units.
func (s *Service) LookupSerial(ctx context.Context, scope tenant.Scope, input string, household bool) ([]WarrantyLookup, error) {
	switch {
	case household && !permission.Can(scope, permission.ReportHousehold): // a household scope has no store
		return nil, tenant.ErrForbidden
	case !household:
		if err := require(scope, permission.StockView); err != nil {
			return nil, err
		}
	}
	serial, err := kernel.ParseSerial(input)
	if err != nil {
		return nil, kernel.NewValidationError(kernel.FieldError{Field: "serial", Message: "IMEI/số khung gồm 4–40 chữ và số"})
	}
	today := kernel.BusinessDate(s.clock.Now())
	var out []WarrantyLookup
	err = s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		var storeID *uuid.UUID
		if !household {
			if _, err := capableStore(ctx, r, scope, func(st Store) bool { return st.SerialStock }); err != nil {
				return err
			}
			storeID = &scope.StoreID
		}
		units, err := r.Serials.Lookup(ctx, scope.HouseholdID, serial, storeID)
		if err != nil || len(units) == 0 {
			return err
		}
		var orderIDs, held []uuid.UUID
		for _, u := range units {
			if u.SoldOrderID != nil {
				orderIDs = append(orderIDs, *u.SoldOrderID)
			}
			if u.Status == domain.SerialReserved {
				held = append(held, u.ID)
			}
		}
		orders, err := r.Sales.Orders(ctx, scope.HouseholdID, orderIDs)
		if err != nil {
			return err
		}
		holds, err := r.Sales.Holds(ctx, scope.HouseholdID, held)
		if err != nil {
			return err
		}
		for _, u := range units {
			w := WarrantyLookup{LookupUnit: u}
			if u.SoldOrderID != nil {
				if o, ok := orders[*u.SoldOrderID]; ok {
					w.Order = &o
				}
			}
			if h, ok := holds[u.ID]; ok {
				w.Hold = &h
			}
			// Only a sold unit has a warranty end (a check of serial_units).
			w.UnderWarranty = u.WarrantyUntil != nil && u.WarrantyUntil.Compare(today) >= 0
			out = append(out, w)
		}
		return nil
	})
	return out, err
}
