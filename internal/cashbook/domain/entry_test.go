package domain_test

import (
	"strings"
	"testing"
	"time"

	"familyshop-hub/internal/cashbook/domain"
	"familyshop-hub/internal/kernel"
)

func payment() domain.SystemEntryInput {
	return domain.SystemEntryInput{
		HouseholdID: kernel.NewID(), StoreID: kernel.NewID(), Category: domain.CategoryPurchasePayment, Amount: 1250000,
		Method: domain.MethodCash, RefType: "purchase_receipt", RefID: kernel.NewID(), CreatedBy: kernel.NewID(),
	}
}

func TestNewSystemEntry_BR32(t *testing.T) {
	// 20:00 UTC on 1 December is 03:00 on 2 December in Vietnam.
	now := time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC)
	in := payment()
	id := kernel.NewID()
	e, err := domain.NewSystemEntry(id, in, now)
	if err != nil {
		t.Fatal(err)
	}
	if e.ID != id || e.Direction != domain.DirectionExpense || e.Category != domain.CategoryPurchasePayment || e.Amount != 1250000 ||
		e.Source != domain.SourceSystem || e.OccurredOn != (kernel.Date{Year: 2026, Month: 12, Day: 2}) || e.CreatedAt != now ||
		e.RefType != "purchase_receipt" || e.RefID == nil || *e.RefID != in.RefID || e.CreatedBy != in.CreatedBy ||
		e.HouseholdID != in.HouseholdID || e.StoreID != in.StoreID || e.Method != domain.MethodCash || e.AccountID != nil {
		t.Errorf("entry = %+v", e)
	}
	in.Category = domain.CategoryDebtCollection
	if e, err := domain.NewSystemEntry(id, in, now); err != nil || e.Direction != domain.DirectionIncome {
		t.Errorf("income: %+v %v", e, err)
	}
	account := kernel.NewID()
	in = payment()
	in.Method, in.AccountID = domain.MethodEWallet, &account
	if e, err := domain.NewSystemEntry(id, in, now); err != nil || *e.AccountID != account {
		t.Errorf("wallet: %+v %v", e, err)
	}
}

func TestNewSystemEntry_Refused(t *testing.T) {
	account := kernel.NewID()
	for name, change := range map[string]func(*domain.SystemEntryInput){
		"manual category": func(in *domain.SystemEntryInput) { in.Category = "RENT" },
		"zero amount":     func(in *domain.SystemEntryInput) { in.Amount = 0 },
		"no method":       func(in *domain.SystemEntryInput) { in.Method = domain.MethodUnknown },
		"method too high": func(in *domain.SystemEntryInput) { in.Method = domain.MethodEWallet + 1 },
		"cash account":    func(in *domain.SystemEntryInput) { in.AccountID = &account },
		"no ref type":     func(in *domain.SystemEntryInput) { in.RefType = "" },
		"no ref id":       func(in *domain.SystemEntryInput) { in.RefID = [16]byte{} },
	} {
		in := payment()
		change(&in)
		if _, err := domain.NewSystemEntry(kernel.NewID(), in, time.Now()); err == nil || !strings.HasPrefix(err.Error(), "cashbook:") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
