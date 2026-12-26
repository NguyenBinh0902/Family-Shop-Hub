package domain_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"familyshop-hub/internal/cashbook/domain"
	"familyshop-hub/internal/kernel"
)

func fields(err error) []string {
	var ke *kernel.Error
	if !errors.As(err, &ke) {
		return nil
	}
	var out []string
	for _, f := range ke.Fields {
		out = append(out, f.Field)
	}
	slices.Sort(out)
	return out
}

// 17:30 UTC on 1 December is 00:30 on 2 December in Vietnam.
var author = domain.Author{
	HouseholdID: kernel.NewID(), StoreID: kernel.NewID(), UserID: kernel.NewID(),
	Now: time.Date(2026, 12, 1, 17, 30, 0, 0, time.UTC),
}

func rent() domain.ManualEntryInput {
	return domain.ManualEntryInput{Direction: domain.DirectionExpense, Category: domain.CategoryRent, Amount: 5000000,
		Method: domain.MethodCash, OccurredOn: "2026-12-01", Note: "Tháng 12"}
}

func TestNewManualEntry_UC26(t *testing.T) {
	id := kernel.NewID()
	e, err := domain.NewManualEntry(id, rent(), author)
	if err != nil {
		t.Fatal(err)
	}
	if e.ID != id || e.HouseholdID != author.HouseholdID || e.StoreID != author.StoreID || e.Direction != domain.DirectionExpense ||
		e.Category != domain.CategoryRent || e.Amount != 5000000 || e.Method != domain.MethodCash || e.AccountID != nil ||
		e.OccurredOn != (kernel.Date{Year: 2026, Month: 12, Day: 1}) || e.Note != "Tháng 12" || e.Source != domain.SourceManual ||
		e.RefID != nil || e.AdjustsEntryID != nil || e.CreatedBy != author.UserID || e.CreatedAt != author.Now ||
		len(e.RequestHash) != 32 || !e.Adjustable() {
		t.Errorf("entry = %+v", e)
	}
	// Today in Vietnam is 2 December, already tomorrow in UTC.
	in := rent()
	in.OccurredOn = "2026-12-02"
	if _, err := domain.NewManualEntry(id, in, author); err != nil {
		t.Errorf("today in Vietnam: %v", err)
	}
	in = domain.ManualEntryInput{Direction: domain.DirectionIncome, Category: domain.CategoryOtherIncome, Amount: 1,
		Method: domain.MethodEWallet, OccurredOn: "2000-01-01"}
	if _, err := domain.NewManualEntry(id, in, author); err != nil {
		t.Errorf("other income long ago: %v", err)
	}

	account := kernel.NewID()
	for name, c := range map[string]struct {
		edit func(*domain.ManualEntryInput)
		want []string
	}{
		"future":               {func(in *domain.ManualEntryInput) { in.OccurredOn = "2026-12-03" }, []string{"occurredOn"}},
		"bad date":             {func(in *domain.ManualEntryInput) { in.OccurredOn = "01/12/2026" }, []string{"occurredOn"}},
		"zero":                 {func(in *domain.ManualEntryInput) { in.Amount = 0 }, []string{"amount"}},
		"negative":             {func(in *domain.ManualEntryInput) { in.Amount = -1 }, []string{"amount"}},
		"too large":            {func(in *domain.ManualEntryInput) { in.Amount = 100_000_000_001 }, []string{"amount"}},
		"system category":      {func(in *domain.ManualEntryInput) { in.Category = domain.CategoryDebtCollection }, []string{"category"}},
		"income category":      {func(in *domain.ManualEntryInput) { in.Category = domain.CategoryOtherIncome }, []string{"category"}},
		"no direction":         {func(in *domain.ManualEntryInput) { in.Direction = 0 }, []string{"direction"}},
		"unknown method":       {func(in *domain.ManualEntryInput) { in.Method = 9 }, []string{"method"}},
		"account paid in cash": {func(in *domain.ManualEntryInput) { in.AccountID = &account }, []string{"accountId"}},
		"note over 500":        {func(in *domain.ManualEntryInput) { in.Note = string(make([]byte, 501)) }, []string{"note"}},
		"several at once": {func(in *domain.ManualEntryInput) { in.Amount, in.OccurredOn = 0, "2027-01-01" },
			[]string{"amount", "occurredOn"}},
	} {
		in := rent()
		c.edit(&in)
		_, err := domain.NewManualEntry(id, in, author)
		if got := fields(err); !slices.Equal(got, c.want) {
			t.Errorf("%s: fields %v, want %v (%v)", name, got, c.want, err)
		}
	}
	in = rent()
	in.Method, in.AccountID = domain.MethodBankTransfer, &account
	if e, err := domain.NewManualEntry(id, in, author); err != nil || e.AccountID != &account {
		t.Errorf("bank transfer: %+v %v", e, err)
	}
}

func TestNewManualEntry_BR17_Hash(t *testing.T) {
	a, _ := domain.NewManualEntry(kernel.NewID(), rent(), author)
	b, _ := domain.NewManualEntry(kernel.NewID(), rent(), author)
	if !slices.Equal(a.RequestHash, b.RequestHash) {
		t.Error("same content, different hash")
	}
	for name, edit := range map[string]func(*domain.ManualEntryInput){
		"amount":   func(in *domain.ManualEntryInput) { in.Amount++ },
		"date":     func(in *domain.ManualEntryInput) { in.OccurredOn = "2026-11-30" },
		"note":     func(in *domain.ManualEntryInput) { in.Note = "x" },
		"category": func(in *domain.ManualEntryInput) { in.Category = domain.CategorySalary },
		"method":   func(in *domain.ManualEntryInput) { in.Method = domain.MethodEWallet },
	} {
		in := rent()
		edit(&in)
		c, err := domain.NewManualEntry(kernel.NewID(), in, author)
		if err != nil || slices.Equal(a.RequestHash, c.RequestHash) {
			t.Errorf("%s: hash unchanged (%v)", name, err)
		}
	}
}

func TestAdjust_BR23_Q4(t *testing.T) {
	account := kernel.NewID()
	in := rent()
	in.Method, in.AccountID = domain.MethodBankTransfer, &account
	original, err := domain.NewManualEntry(kernel.NewID(), in, author)
	if err != nil {
		t.Fatal(err)
	}
	later := author
	later.UserID, later.Now = kernel.NewID(), author.Now.Add(48*time.Hour)
	id := kernel.NewID()
	a, err := domain.Adjust(id, original, nil, domain.AdjustmentInput{Amount: -500000, Reason: " Ghi nhầm "}, later)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != id || a.Amount != -500000 || a.Note != "Ghi nhầm" || a.AdjustsEntryID == nil || *a.AdjustsEntryID != original.ID ||
		a.Direction != original.Direction || a.Category != original.Category || a.Method != original.Method ||
		a.AccountID != original.AccountID || a.OccurredOn != (kernel.Date{Year: 2026, Month: 12, Day: 4}) ||
		a.Source != domain.SourceManual || a.CreatedBy != later.UserID || a.CreatedAt != later.Now || a.Adjustable() ||
		len(a.RequestHash) != 32 || original.Amount != 5000000 {
		t.Errorf("adjustment = %+v", a)
	}

	// Many times, down to zero and no further.
	earlier := []domain.Entry{a}
	b, err := domain.Adjust(kernel.NewID(), original, earlier, domain.AdjustmentInput{Amount: -4500000, Reason: "Hủy"}, later)
	if err != nil {
		t.Fatalf("down to zero: %v", err)
	}
	_, err = domain.Adjust(kernel.NewID(), original, earlier, domain.AdjustmentInput{Amount: -4500001, Reason: "x"}, later)
	var ke *kernel.Error
	if !slices.Equal(fields(err), []string{"amount"}) || !errors.As(err, &ke) ||
		ke.Fields[0].Message != "Sau điều chỉnh phiếu không được âm (hiện là 4.500.000 đ)" {
		t.Errorf("below zero: %v", err)
	}
	earlier = append(earlier, b)
	if _, err := domain.Adjust(kernel.NewID(), original, earlier, domain.AdjustmentInput{Amount: 100, Reason: "Thêm"}, later); err != nil {
		t.Errorf("back up from zero: %v", err)
	}

	_, err = domain.Adjust(kernel.NewID(), original, nil, domain.AdjustmentInput{Amount: 0, Reason: ""}, later)
	if got := fields(err); !slices.Equal(got, []string{"amount", "reason"}) {
		t.Errorf("fields = %v", got)
	}
	for _, amount := range []int64{100_000_000_001, -100_000_000_001} {
		if _, err := domain.Adjust(kernel.NewID(), original, nil, domain.AdjustmentInput{Amount: amount, Reason: "x"}, later); !slices.Equal(fields(err), []string{"amount"}) {
			t.Errorf("%d: %v", amount, err)
		}
	}
	if _, err := domain.Adjust(kernel.NewID(), a, nil, domain.AdjustmentInput{Amount: 1, Reason: "x"}, later); !errors.Is(err, domain.ErrNotAdjustable) {
		t.Errorf("adjusting an adjustment: %v", err)
	}
	system, _ := domain.NewSystemEntry(kernel.NewID(), payment(), author.Now)
	if _, err := domain.Adjust(kernel.NewID(), system, nil, domain.AdjustmentInput{Amount: 1, Reason: "x"}, later); !errors.Is(err, domain.ErrNotAdjustable) {
		t.Errorf("adjusting a system entry: %v", err)
	}
}

func TestAdjust_BR17_Hash(t *testing.T) {
	original, _ := domain.NewManualEntry(kernel.NewID(), rent(), author)
	other, _ := domain.NewManualEntry(kernel.NewID(), rent(), author)
	in := domain.AdjustmentInput{Amount: -500000, Reason: "Ghi nhầm"}
	next := author
	next.Now = author.Now.Add(24 * time.Hour)
	a, _ := domain.Adjust(kernel.NewID(), original, nil, in, author)
	b, _ := domain.Adjust(kernel.NewID(), original, nil, in, next)
	c, _ := domain.Adjust(kernel.NewID(), other, nil, in, author)
	in.Amount = -400000
	d, _ := domain.Adjust(kernel.NewID(), original, nil, in, author)
	if !slices.Equal(a.RequestHash, b.RequestHash) || slices.Equal(a.RequestHash, c.RequestHash) || slices.Equal(a.RequestHash, d.RequestHash) {
		t.Error("an adjustment's hash follows its entry, amount and reason, not the day it is resent")
	}
}

// TestCheckResend_BR17: a manual entry sent again is the stored one only
// when it is the same entry of the same store, never a system entry or an
// adjustment that happens to have the id.
func TestCheckResend_BR17(t *testing.T) {
	stored, _ := domain.NewManualEntry(kernel.NewID(), rent(), author)
	sent, _ := domain.NewManualEntry(stored.ID, rent(), author)
	if err := stored.CheckResend(sent); err != nil {
		t.Errorf("same entry: %v", err)
	}
	elsewhere := author
	elsewhere.StoreID = kernel.NewID()
	moved, _ := domain.NewManualEntry(stored.ID, rent(), elsewhere)
	changed := rent()
	changed.Amount = 4500000
	other, _ := domain.NewManualEntry(stored.ID, changed, author)
	adjustment, _ := domain.Adjust(stored.ID, stored, nil, domain.AdjustmentInput{Amount: -1, Reason: "x"}, author)
	adjustment.RequestHash = sent.RequestHash
	for name, c := range map[string][2]domain.Entry{
		"another store": {stored, moved}, "other content": {stored, other}, "an adjustment": {adjustment, sent},
	} {
		if err := c[0].CheckResend(c[1]); !errors.Is(err, domain.ErrDocumentIDTaken) {
			t.Errorf("%s: %v", name, err)
		}
	}

	in := domain.AdjustmentInput{Amount: -500000, Reason: "Ghi nhầm"}
	a, _ := domain.Adjust(kernel.NewID(), stored, nil, in, author)
	another, _ := domain.NewManualEntry(kernel.NewID(), rent(), author)
	if err := domain.CheckAdjustmentResend(a, stored, domain.AdjustmentInput{Amount: -500000, Reason: "  Ghi nhầm "}); err != nil {
		t.Errorf("same adjustment: %v", err)
	}
	for name, c := range map[string]struct {
		stored, original domain.Entry
		in               domain.AdjustmentInput
	}{
		"other amount":   {a, stored, domain.AdjustmentInput{Amount: -400000, Reason: "Ghi nhầm"}},
		"other reason":   {a, stored, domain.AdjustmentInput{Amount: -500000, Reason: "Khác"}},
		"other entry":    {a, another, in},
		"not adjustment": {stored, stored, in},
	} {
		if err := domain.CheckAdjustmentResend(c.stored, c.original, c.in); !errors.Is(err, domain.ErrDocumentIDTaken) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
