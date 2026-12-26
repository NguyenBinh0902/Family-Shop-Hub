// Package domain holds the cashbook's business rules (domain/cashbook.md):
// the system entries other contexts write (M3) and the manual entries and
// adjustments of UC-26 (M5).
package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// Direction is money in or out. The zero value is invalid.
type Direction int

// Directions.
const (
	DirectionUnknown Direction = iota
	DirectionIncome
	DirectionExpense
)

// Category is the code of a cash entry category (domain/cashbook.md).
type Category string

// Categories a person chooses (UC-26, M5 plan Q11).
const (
	CategorySalary       Category = "SALARY"
	CategoryRent         Category = "RENT"
	CategoryUtilities    Category = "UTILITIES"
	CategoryOtherExpense Category = "OTHER_EXPENSE"
	CategoryOtherIncome  Category = "OTHER_INCOME"
)

var manualCategories = map[Category]Direction{
	CategorySalary:       DirectionExpense,
	CategoryRent:         DirectionExpense,
	CategoryUtilities:    DirectionExpense,
	CategoryOtherExpense: DirectionExpense,
	CategoryOtherIncome:  DirectionIncome,
}

// Categories written by other contexts. Each belongs to one direction.
const (
	CategoryPurchasePayment Category = "PURCHASE_PAYMENT" // UC-12; not an operating expense (BR-32)
	CategoryDepositRefund   Category = "DEPOSIT_REFUND"
	CategoryDebtCollection  Category = "DEBT_COLLECTION"
	CategoryDepositReceived Category = "DEPOSIT_RECEIVED"
)

// Valid reports whether c is a category of the cash book, manual or system.
func (c Category) Valid() bool {
	_, manual := manualCategories[c]
	_, system := systemCategories[c]
	return manual || system
}

var systemCategories = map[Category]Direction{
	CategoryPurchasePayment: DirectionExpense,
	CategoryDepositRefund:   DirectionExpense,
	CategoryDebtCollection:  DirectionIncome,
	CategoryDepositReceived: DirectionIncome,
}

// Method is how the money moved. The zero value is invalid.
type Method int

// Methods.
const (
	MethodUnknown Method = iota
	MethodCash
	MethodBankTransfer
	MethodEWallet
)

// Source says who wrote an entry.
type Source int

// Sources.
const (
	SourceUnknown Source = iota
	SourceManual
	SourceSystem // written by another context; never adjusted by hand
)

// Entry is a cash entry. Entries never change once written (BR-23).
type Entry struct {
	ID          uuid.UUID
	HouseholdID uuid.UUID
	StoreID     uuid.UUID
	Direction   Direction
	Category    Category
	Amount      kernel.Money
	Method      Method
	AccountID   *uuid.UUID
	OccurredOn  kernel.Date // business date in Asia/Ho_Chi_Minh
	Note        string
	Source      Source
	RefType     string
	RefID       *uuid.UUID
	// AdjustsEntryID is the manual entry this one corrects (BR-23).
	AdjustsEntryID *uuid.UUID
	// RequestHash fingerprints a manual entry as sent, so a resend with the
	// same id is recognised (BR-17); system entries have none.
	RequestHash []byte
	CreatedBy   uuid.UUID
	CreatedAt   time.Time
}

// Adjustable reports whether a person may correct the entry: only an
// original manual entry, never a system one or an adjustment (M5 plan Q4).
func (e Entry) Adjustable() bool { return e.Source == SourceManual && e.AdjustsEntryID == nil }

// SystemEntryInput is what another context records: the document it comes
// from, the amount and how it was paid.
type SystemEntryInput struct {
	HouseholdID uuid.UUID
	StoreID     uuid.UUID
	Category    Category
	Amount      kernel.Money
	Method      Method
	AccountID   *uuid.UUID
	RefType     string
	RefID       uuid.UUID
	CreatedBy   uuid.UUID
}

// NewSystemEntry builds the entry of another context's document, dated on
// the business day of now. Its input comes from code, not from a person, so
// a bad one is reported as a plain error.
func NewSystemEntry(id uuid.UUID, in SystemEntryInput, now time.Time) (Entry, error) {
	dir, ok := systemCategories[in.Category]
	switch {
	case !ok:
		return Entry{}, fmt.Errorf("cashbook: %q is not a system category", in.Category)
	case in.Amount <= 0:
		return Entry{}, fmt.Errorf("cashbook: system entry amount %d is not positive", in.Amount)
	case in.Method < MethodCash || in.Method > MethodEWallet:
		return Entry{}, fmt.Errorf("cashbook: unknown method %d", in.Method)
	case in.Method == MethodCash && in.AccountID != nil:
		return Entry{}, fmt.Errorf("cashbook: a cash entry has no account")
	case in.RefType == "" || in.RefID == uuid.Nil:
		return Entry{}, fmt.Errorf("cashbook: a system entry needs its document")
	}
	refID := in.RefID
	return Entry{
		ID: id, HouseholdID: in.HouseholdID, StoreID: in.StoreID, Direction: dir, Category: in.Category,
		Amount: in.Amount, Method: in.Method, AccountID: in.AccountID, OccurredOn: kernel.BusinessDate(now),
		Source: SourceSystem, RefType: in.RefType, RefID: &refID, CreatedBy: in.CreatedBy, CreatedAt: now,
	}, nil
}
