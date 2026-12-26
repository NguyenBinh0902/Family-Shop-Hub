package app

import (
	"context"
	"fmt"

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
