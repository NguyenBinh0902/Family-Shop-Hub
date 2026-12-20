package domain

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// maxAmount keeps amounts far from int64 limits, as for orders.
const maxAmount kernel.Money = 100_000_000_000

// Method is how a debt was paid. The zero value is invalid.
type Method int

// Methods. A debt is not paid with another debt.
const (
	MethodUnknown Method = iota
	MethodCash
	MethodBankTransfer
	MethodEWallet
)

// NeedsAccount reports whether the money went into a bank account or a
// wallet of the business entity (M4 plan Q4).
func (m Method) NeedsAccount() bool { return m == MethodBankTransfer || m == MethodEWallet }

// CollectionInput is a debt collection as the form sends it.
type CollectionInput struct {
	CustomerID uuid.UUID
	Amount     int64
	Method     Method
	AccountID  *uuid.UUID
	Note       string
}

// CollectionDraft is a collection form whose shape is valid; Collect
// checks it against the customer's debts.
type CollectionDraft struct {
	id         uuid.UUID
	customerID uuid.UUID
	amount     kernel.Money
	method     Method
	accountID  *uuid.UUID
	note       string
	hash       [sha256.Size]byte
}

// NewCollectionDraft checks the form (UC-24). id is the client's UUID v7,
// so a resend is recognised (BR-17).
func NewCollectionDraft(id uuid.UUID, in CollectionInput) (CollectionDraft, error) {
	var f fieldErrors
	d := CollectionDraft{id: id, customerID: in.CustomerID, amount: kernel.Money(in.Amount), method: in.Method,
		accountID: in.AccountID, note: f.text("note", in.Note, 0, 500)}
	if in.CustomerID == uuid.Nil {
		f.add("customerId", "Hãy chọn khách hàng")
	}
	if d.amount <= 0 || d.amount > maxAmount {
		f.add("amount", "Số tiền thu phải lớn hơn 0")
	}
	if in.Method < MethodCash || in.Method > MethodEWallet {
		f.add("method", "Hình thức thu không hợp lệ")
	}
	if in.AccountID != nil && !in.Method.NeedsAccount() {
		f.add("accountId", "Chỉ chọn tài khoản khi chuyển khoản hoặc ví điện tử")
	}
	if err := f.err(); err != nil {
		return CollectionDraft{}, err
	}
	b, err := json.Marshal(struct {
		CustomerID uuid.UUID
		Amount     kernel.Money
		Method     Method
		AccountID  *uuid.UUID
		Note       string
	}{d.customerID, d.amount, d.method, d.accountID, d.note})
	if err != nil {
		panic(fmt.Sprintf("customer: hash collection: %v", err)) // plain values always marshal
	}
	d.hash = sha256.Sum256(b)
	return d, nil
}

// ID returns the client's id of the collection.
func (d CollectionDraft) ID() uuid.UUID { return d.id }

// CustomerID returns whose debts are paid.
func (d CollectionDraft) CustomerID() uuid.UUID { return d.customerID }

// Method returns how the debt was paid.
func (d CollectionDraft) Method() Method { return d.method }

// AccountID returns the account the money went into, if any.
func (d CollectionDraft) AccountID() *uuid.UUID { return d.accountID }

// Hash returns the fingerprint of the form's content.
func (d CollectionDraft) Hash() []byte { return d.hash[:] }

// Allocation is the part of a collection that paid one debt.
type Allocation struct {
	ReceivableID uuid.UUID
	OrderID      uuid.UUID
	OrderNumber  string
	Amount       kernel.Money
}

// Collection is money a customer paid towards their debts at one store.
// It never changes once written (BR-23).
type Collection struct {
	ID          uuid.UUID
	HouseholdID uuid.UUID
	StoreID     uuid.UUID
	CustomerID  uuid.UUID
	Amount      kernel.Money
	Method      Method
	AccountID   *uuid.UUID
	Note        string
	DebtAfter   kernel.Money // what the customer still owes at the store afterwards
	Hash        []byte
	CreatedBy   uuid.UUID
	CreatedAt   time.Time
	Allocations []Allocation
}

// Collect pays the customer's open debts at the store, oldest first (BR-22):
// open must be every open debt of the customer at the store, oldest first,
// and is updated in place. More than they owe is refused, with what they
// owe in the message.
func (d CollectionDraft) Collect(open []Receivable, householdID, storeID, userID uuid.UUID, now time.Time) (Collection, error) {
	var owed kernel.Money
	for _, r := range open {
		owed += r.Remaining
	}
	if d.amount > owed {
		msg := "Khách chỉ còn nợ " + owed.Text() + " tại cửa hàng này."
		return Collection{}, ErrOverCollection.WithMessage(msg).WithFields(kernel.FieldError{Field: "amount", Message: msg})
	}
	c := Collection{
		ID: d.id, HouseholdID: householdID, StoreID: storeID, CustomerID: d.customerID, Amount: d.amount,
		Method: d.method, AccountID: d.accountID, Note: d.note, DebtAfter: owed - d.amount, Hash: d.hash[:],
		CreatedBy: userID, CreatedAt: now,
	}
	left := d.amount
	for i := range open {
		if left == 0 {
			break
		}
		r := &open[i]
		part := min(left, r.Remaining)
		r.pay(part, now)
		left -= part
		c.Allocations = append(c.Allocations, Allocation{
			ReceivableID: r.ID, OrderID: r.OrderID, OrderNumber: r.OrderNumber, Amount: part,
		})
	}
	return c, nil
}
