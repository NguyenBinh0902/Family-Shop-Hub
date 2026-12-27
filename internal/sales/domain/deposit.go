package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// DepositStatus is where a deposit is (domain/sales.md). The zero value is
// invalid.
type DepositStatus int

// Deposit statuses.
const (
	DepositUnknown DepositStatus = iota
	DepositActive                // holds its unit
	DepositApplied               // taken off an order
	DepositCancelled
)

// CancelMode is what happens to the money of a cancelled deposit (UC-19).
type CancelMode int

// Cancel modes. The zero value is invalid.
const (
	CancelUnknown CancelMode = iota
	CancelRefund             // given back in full (M6 plan Q5)
	CancelForfeit            // kept; reported as other income (domain/reporting.md)
)

// DepositInput is the deposit form: who leaves money to hold which unit,
// how much and how they paid (UC-19).
type DepositInput struct {
	CustomerID   uuid.UUID
	SerialUnitID uuid.UUID
	Amount       int64
	Method       PaymentMethod // cash, transfer or e-wallet
	AccountID    *uuid.UUID
}

// DepositDraft is a deposit form whose shape is valid; Open checks it
// against the unit's price.
type DepositDraft struct {
	id   uuid.UUID
	in   DepositInput
	hash [sha256.Size]byte
}

// NewDepositDraft checks the form (UC-19, M6 plan Q10). id is the client's
// UUID v7 (BR-17).
func NewDepositDraft(id uuid.UUID, in DepositInput) (DepositDraft, error) {
	var f fieldErrors
	if in.Amount <= 0 || kernel.Money(in.Amount) > maxAmount {
		f.add("amount", "Tiền cọc phải lớn hơn 0")
	}
	switch in.Method {
	case PaymentCash, PaymentBankTransfer, PaymentEWallet:
	default:
		f.add("method", "Nhận cọc bằng tiền mặt, chuyển khoản hoặc ví điện tử")
	}
	if in.AccountID != nil && !in.Method.NeedsAccount() {
		f.add("accountId", "Chỉ chọn tài khoản khi chuyển khoản hoặc ví điện tử")
	}
	if in.CustomerID == uuid.Nil {
		f.add("customerId", "Nhận cọc phải chọn khách hàng")
	}
	if err := f.err(); err != nil {
		return DepositDraft{}, err
	}
	b, err := json.Marshal(in) // fields marshal in declaration order: stable
	if err != nil {
		panic(fmt.Sprintf("sales: hash deposit: %v", err)) // plain values always marshal
	}
	return DepositDraft{id: id, in: in, hash: sha256.Sum256(b)}, nil
}

// ID returns the client's id of the deposit.
func (d DepositDraft) ID() uuid.UUID { return d.id }

// Hash returns the fingerprint of the deposit's content.
func (d DepositDraft) Hash() []byte { return d.hash[:] }

// Input returns the checked form.
func (d DepositDraft) Input() DepositInput { return d.in }

// DepositOpening is what opening a deposit adds to the form.
type DepositOpening struct {
	HouseholdID, StoreID, By uuid.UUID
	At                       time.Time
	// SellPrice is what the unit's product sells for now: a deposit is at
	// most the price (UC-19).
	SellPrice kernel.Money
}

// Open turns the draft into an active deposit.
func (d DepositDraft) Open(o DepositOpening) (Deposit, error) {
	if kernel.Money(d.in.Amount) > o.SellPrice {
		return Deposit{}, kernel.NewValidationError(kernel.FieldError{Field: "amount",
			Message: "Tiền cọc không quá giá bán " + o.SellPrice.String() + " đ"})
	}
	return Deposit{DepositState{
		ID: d.id, HouseholdID: o.HouseholdID, StoreID: o.StoreID, CustomerID: d.in.CustomerID,
		SerialUnitID: d.in.SerialUnitID, Amount: kernel.Money(d.in.Amount), Method: d.in.Method,
		AccountID: d.in.AccountID, Status: DepositActive, RequestHash: d.Hash(),
		CreatedBy: o.By, CreatedAt: o.At,
	}}, nil
}

// DepositCancel is how a deposit ended without a sale.
type DepositCancel struct {
	Mode   CancelMode
	Reason string
	// How a refund went back; nil when the money was kept.
	RefundMethod    PaymentMethod
	RefundAccountID *uuid.UUID
	At              time.Time
	By              uuid.UUID
}

// DepositState is the stored form of a Deposit.
type DepositState struct {
	ID, HouseholdID, StoreID uuid.UUID
	CustomerID, SerialUnitID uuid.UUID
	Amount                   kernel.Money
	Method                   PaymentMethod
	AccountID                *uuid.UUID
	Status                   DepositStatus
	AppliedOrderID           *uuid.UUID
	Cancel                   *DepositCancel
	RequestHash              []byte
	CreatedBy                uuid.UUID
	CreatedAt                time.Time
}

// Deposit is money a customer left to hold one unit (UC-19). It is not
// revenue (BR-30) until an order takes it off as a DEPOSIT payment.
type Deposit struct{ s DepositState }

// RestoreDeposit rebuilds a stored deposit.
func RestoreDeposit(s DepositState) Deposit { return Deposit{s} }

// State returns the stored form.
func (d Deposit) State() DepositState { return d.s }

// Ref is what an order needs of the deposit.
func (d Deposit) Ref() DepositRef {
	return DepositRef{ID: d.s.ID, CustomerID: d.s.CustomerID, SerialUnitID: d.s.SerialUnitID, Amount: d.s.Amount,
		Active: d.s.Status == DepositActive}
}

// CheckResend decides what a resent id means (BR-17): the same deposit of
// the same store is answered with the stored one (nil); anything else is
// ErrDocumentIDTaken.
func (d Deposit) CheckResend(storeID uuid.UUID, draft DepositDraft) error {
	if d.s.StoreID != storeID || !bytes.Equal(d.s.RequestHash, draft.Hash()) {
		return ErrDocumentIDTaken
	}
	return nil
}

// Apply takes the deposit off an order (UC-19).
func (d *Deposit) Apply(orderID uuid.UUID) error {
	if d.s.Status != DepositActive {
		return ErrDepositNotActive
	}
	d.s.Status, d.s.AppliedOrderID = DepositApplied, &orderID
	return nil
}

// Unapply gives the deposit back when its order is cancelled (UC-20): it
// holds its unit again, and the money is still in the till.
func (d *Deposit) Unapply(orderID uuid.UUID) error {
	if d.s.Status != DepositApplied || *d.s.AppliedOrderID != orderID {
		return fmt.Errorf("sales: deposit %s is not applied to order %s", d.s.ID, orderID)
	}
	d.s.Status, d.s.AppliedOrderID = DepositActive, nil
	return nil
}

// CancelInput is the cancel form (UC-19). A refund goes back as the money
// came in unless RefundMethod says otherwise (M6 plan Q5).
type CancelInput struct {
	Mode            CancelMode
	Reason          string
	RefundMethod    PaymentMethod // zero: as received
	RefundAccountID *uuid.UUID
}

// Cancel ends an active deposit: the money is given back in full or kept.
func (d *Deposit) Cancel(in CancelInput, by uuid.UUID, at time.Time) error {
	if d.s.Status != DepositActive {
		return ErrDepositNotActive
	}
	var f fieldErrors
	c := DepositCancel{Mode: in.Mode, Reason: f.text("reason", in.Reason, 1, 500), At: at, By: by}
	switch in.Mode {
	case CancelRefund:
		c.RefundMethod, c.RefundAccountID = in.RefundMethod, in.RefundAccountID
		if in.RefundMethod == PaymentUnknown {
			c.RefundMethod, c.RefundAccountID = d.s.Method, d.s.AccountID
			if in.RefundAccountID != nil {
				f.add("refundAccountId", "Chọn hình thức hoàn tiền trước")
			}
		}
		switch c.RefundMethod {
		case PaymentCash, PaymentBankTransfer, PaymentEWallet:
		default:
			f.add("refundMethod", "Hoàn bằng tiền mặt, chuyển khoản hoặc ví điện tử")
		}
		if c.RefundAccountID != nil && !c.RefundMethod.NeedsAccount() {
			f.add("refundAccountId", "Chỉ chọn tài khoản khi chuyển khoản hoặc ví điện tử")
		}
	case CancelForfeit:
		if in.RefundMethod != PaymentUnknown || in.RefundAccountID != nil {
			f.add("refundMethod", "Giữ tiền cọc thì không hoàn")
		}
	default:
		f.add("mode", "Chọn hoàn tiền hoặc giữ tiền cọc")
	}
	if err := f.err(); err != nil {
		return err
	}
	d.s.Status, d.s.Cancel = DepositCancelled, &c
	return nil
}
