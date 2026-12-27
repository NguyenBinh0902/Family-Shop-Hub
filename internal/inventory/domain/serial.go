package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// SerialStatus is where a serial unit is (domain/inventory.md). The zero
// value is invalid.
type SerialStatus int

// Serial unit statuses. RETURNED is for returns after the MVP.
const (
	SerialUnknown SerialStatus = iota
	SerialInStock
	SerialReserved // held by a deposit (UC-19)
	SerialSold
	SerialReturned
)

// SerialUnitState is the stored form of a SerialUnit.
type SerialUnitState struct {
	ID, HouseholdID, StoreID, ProductID uuid.UUID
	Serial                              kernel.Serial
	// UnitCost is what this unit cost: its cost of goods sold (BR-09).
	UnitCost  kernel.Money
	Status    SerialStatus
	ReceiptID uuid.UUID
	// The order line that sold it, while sold.
	SoldOrderID *uuid.UUID
	SoldLineNo  int
	SoldAt      *time.Time
	// WarrantyUntil is the last day of warranty, while sold (BR-12).
	WarrantyUntil     *kernel.Date
	ReservedDepositID *uuid.UUID
	CreatedAt         time.Time
}

// SerialUnit is one phone or motorbike, from the receipt that brought it in
// (UC-13). It is sold once, held by at most one deposit, and back in stock
// when its sale is cancelled. A unit received again after a sale is a new
// unit.
type SerialUnit struct{ s SerialUnitState }

// RestoreSerialUnit rebuilds a stored unit.
func RestoreSerialUnit(s SerialUnitState) SerialUnit { return SerialUnit{s} }

// State returns the stored form.
func (u SerialUnit) State() SerialUnitState { return u.s }

// Reserve holds the unit for a deposit (UC-19). Only a unit in stock can be
// held: a sold or held one is ErrSerialUnavailable (BR-11).
func (u *SerialUnit) Reserve(depositID uuid.UUID) error {
	if u.s.Status != SerialInStock {
		return ErrSerialUnavailable
	}
	u.s.Status, u.s.ReservedDepositID = SerialReserved, &depositID
	return nil
}

// Release lets the unit go back to stock when its deposit is cancelled.
func (u *SerialUnit) Release(depositID uuid.UUID) error {
	if u.s.Status != SerialReserved || *u.s.ReservedDepositID != depositID {
		return fmt.Errorf("inventory: unit %s is not held by deposit %s", u.s.ID, depositID)
	}
	u.s.Status, u.s.ReservedDepositID = SerialInStock, nil
	return nil
}

// CanSell checks that the unit can go on an order: in stock, or held by the
// deposit the order takes off (UC-18, UC-19). Anything else is
// ErrSerialUnavailable (BR-11): sold, or held for someone else.
func (u SerialUnit) CanSell(deposit *uuid.UUID) error {
	switch {
	case u.s.Status == SerialInStock && deposit == nil:
		return nil
	case u.s.Status == SerialReserved && deposit != nil && *u.s.ReservedDepositID == *deposit:
		return nil
	}
	return ErrSerialUnavailable
}

// Sell marks the unit sold on an order line, with its warranty end if any.
func (u *SerialUnit) Sell(orderID uuid.UUID, lineNo int, at time.Time, warranty *kernel.Date, deposit *uuid.UUID) error {
	if err := u.CanSell(deposit); err != nil {
		return err
	}
	if lineNo <= 0 {
		return fmt.Errorf("inventory: sell unit %s on line %d", u.s.ID, lineNo)
	}
	u.s.Status, u.s.ReservedDepositID = SerialSold, nil
	u.s.SoldOrderID, u.s.SoldLineNo, u.s.SoldAt, u.s.WarrantyUntil = &orderID, lineNo, &at, warranty
	return nil
}

// Unsell puts the unit back when its order is cancelled (UC-20): in stock,
// or held again by the deposit the order had taken off.
func (u *SerialUnit) Unsell(orderID uuid.UUID, deposit *uuid.UUID) error {
	if u.s.Status != SerialSold || *u.s.SoldOrderID != orderID {
		return fmt.Errorf("inventory: unit %s is not sold on order %s", u.s.ID, orderID)
	}
	u.s.Status, u.s.ReservedDepositID = SerialInStock, nil
	if deposit != nil {
		u.s.Status, u.s.ReservedDepositID = SerialReserved, deposit
	}
	u.s.SoldOrderID, u.s.SoldLineNo, u.s.SoldAt, u.s.WarrantyUntil = nil, 0, nil, nil
	return nil
}
