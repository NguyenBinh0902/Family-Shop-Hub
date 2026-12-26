package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// maxAmount keeps amounts far from int64 limits, as for orders.
const maxAmount kernel.Money = 100_000_000_000

// ManualEntryInput is a cash entry as a person fills it in (UC-26).
// OccurredOn is a yyyy-mm-dd business date.
type ManualEntryInput struct {
	Direction  Direction
	Category   Category
	Amount     int64
	Method     Method
	AccountID  *uuid.UUID
	OccurredOn string
	Note       string
}

// Author says who writes an entry, where and when.
type Author struct {
	HouseholdID uuid.UUID
	StoreID     uuid.UUID
	UserID      uuid.UUID
	Now         time.Time
}

// NewManualEntry checks a manual entry and reports every problem at once
// (UC-26, M5 plan Q11). id is the client's UUID v7 (BR-17).
func NewManualEntry(id uuid.UUID, in ManualEntryInput, by Author) (Entry, error) {
	var f fieldErrors
	e := Entry{
		ID: id, HouseholdID: by.HouseholdID, StoreID: by.StoreID, Direction: in.Direction, Category: in.Category,
		Amount: kernel.Money(in.Amount), Method: in.Method, AccountID: in.AccountID, Note: f.text("note", in.Note, 0, 500),
		Source: SourceManual, CreatedBy: by.UserID, CreatedAt: by.Now,
	}
	if in.Direction != DirectionIncome && in.Direction != DirectionExpense {
		f.add("direction", "Hãy chọn Thu hoặc Chi")
	} else if dir, ok := manualCategories[in.Category]; !ok || dir != in.Direction {
		f.add("category", "Danh mục không hợp lệ")
	}
	if e.Amount <= 0 || e.Amount > maxAmount {
		f.add("amount", "Số tiền phải lớn hơn 0")
	}
	f.method(in.Method, in.AccountID)
	today := kernel.BusinessDate(by.Now)
	if d, err := kernel.ParseDate(in.OccurredOn); err != nil {
		f.add("occurredOn", "Ngày không hợp lệ")
	} else if d.Compare(today) > 0 {
		f.add("occurredOn", "Không chọn ngày trong tương lai")
	} else {
		e.OccurredOn = d
	}
	if err := f.err(); err != nil {
		return Entry{}, err
	}
	e.RequestHash = hash(in.Direction, in.Category, e.Amount, in.Method, in.AccountID, e.OccurredOn, e.Note, nil)
	return e, nil
}

// AdjustmentInput corrects a manual entry by a signed amount, for a reason
// (UC-26).
type AdjustmentInput struct {
	Amount int64
	Reason string
}

// Adjust writes the adjustment of original, whose earlier adjustments are
// given (M5 plan Q4): the original keeps its amount (BR-23), the
// adjustment carries the difference, the reason and today's date, and the
// entry with all its adjustments never goes below zero. id is the client's
// UUID v7 (BR-17).
func Adjust(id uuid.UUID, original Entry, earlier []Entry, in AdjustmentInput, by Author) (Entry, error) {
	if !original.Adjustable() {
		return Entry{}, ErrNotAdjustable
	}
	var f fieldErrors
	reason := f.text("reason", in.Reason, 1, 500)
	amount := kernel.Money(in.Amount)
	total := original.Amount
	for _, a := range earlier {
		total += a.Amount
	}
	switch {
	case amount == 0 || amount > maxAmount || amount < -maxAmount:
		f.add("amount", "Số tiền điều chỉnh phải khác 0")
	case total+amount < 0:
		f.add("amount", "Sau điều chỉnh phiếu không được âm (hiện là "+total.Text()+")")
	}
	if err := f.err(); err != nil {
		return Entry{}, err
	}
	originalID := original.ID
	e := Entry{
		ID: id, HouseholdID: by.HouseholdID, StoreID: by.StoreID, Direction: original.Direction,
		Category: original.Category, Amount: amount, Method: original.Method, AccountID: original.AccountID,
		OccurredOn: kernel.BusinessDate(by.Now), Note: reason, Source: SourceManual, AdjustsEntryID: &originalID,
		CreatedBy: by.UserID, CreatedAt: by.Now,
	}
	e.RequestHash = adjustmentHash(original, amount, reason)
	return e, nil
}

// adjustmentHash fingerprints an adjustment of original. Today's date is
// left out: a resend the next day is still the same adjustment.
func adjustmentHash(original Entry, amount kernel.Money, reason string) []byte {
	id := original.ID
	return hash(original.Direction, original.Category, amount, original.Method, original.AccountID, kernel.Date{}, reason, &id)
}

// CheckResend decides what a manual entry sent again with stored's id means
// (BR-17): the same entry of the same store is answered with stored (nil);
// anything else, a system entry or an adjustment included, is
// ErrDocumentIDTaken.
func (stored Entry) CheckResend(sent Entry) error {
	if stored.StoreID != sent.StoreID || stored.AdjustsEntryID != nil || !bytes.Equal(stored.RequestHash, sent.RequestHash) {
		return ErrDocumentIDTaken
	}
	return nil
}

// CheckAdjustmentResend decides what an adjustment sent again with stored's
// id means (BR-17): the same adjustment of original is answered with stored
// (nil); anything else is ErrDocumentIDTaken.
func CheckAdjustmentResend(stored, original Entry, in AdjustmentInput) error {
	// The fingerprint holds the original's id, and a manual entry's holds
	// none, so equal fingerprints mean the same adjustment of original.
	h := adjustmentHash(original, kernel.Money(in.Amount), strings.TrimSpace(in.Reason))
	if !bytes.Equal(stored.RequestHash, h) {
		return ErrDocumentIDTaken
	}
	return nil
}

func (f *fieldErrors) method(m Method, account *uuid.UUID) {
	if m < MethodCash || m > MethodEWallet {
		f.add("method", "Hình thức không hợp lệ")
	}
	if account != nil && m == MethodCash {
		f.add("accountId", "Chỉ chọn tài khoản khi chuyển khoản hoặc ví điện tử")
	}
}

func hash(dir Direction, cat Category, amount kernel.Money, m Method, account *uuid.UUID, on kernel.Date, note string,
	adjusts *uuid.UUID,
) []byte {
	b, err := json.Marshal(struct {
		Direction  Direction
		Category   Category
		Amount     kernel.Money
		Method     Method
		AccountID  *uuid.UUID
		OccurredOn kernel.Date
		Note       string
		Adjusts    *uuid.UUID
	}{dir, cat, amount, m, account, on, note, adjusts})
	if err != nil {
		panic(fmt.Sprintf("cashbook: hash entry: %v", err)) // plain values always marshal
	}
	sum := sha256.Sum256(b)
	return sum[:]
}
