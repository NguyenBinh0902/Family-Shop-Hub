package domain

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"familyshop-hub/internal/kernel"
)

var t0 = time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

func badFields(t *testing.T, err error) []string {
	t.Helper()
	if err == nil {
		return nil
	}
	var e *kernel.Error
	if !errors.As(err, &e) || e.Code != kernel.CodeValidation {
		t.Fatalf("err = %v, want a validation error", err)
	}
	var out []string
	for _, f := range e.Fields {
		if f.Message == "" {
			t.Errorf("field %s has no message", f.Field)
		}
		out = append(out, f.Field)
	}
	return out
}

func TestParseEntityInfo_UC05(t *testing.T) {
	r := strings.Repeat
	tests := []struct {
		name                       string
		legal, owner, tax, address string
		want                       []string
	}{
		{"valid without tax code", "HKD Nguyễn", "Nguyễn Văn A", "", "Q1", nil},
		{"tax code of 10 digits", "HKD", "A", "0123456789", "", nil},
		{"tax code of 13 digits", "HKD", "A", "0123456789012", "", nil},
		{"tax code of 9 digits", "HKD", "A", "012345678", "", []string{"taxCode"}},
		{"tax code of 14 digits", "HKD", "A", "01234567890123", "", []string{"taxCode"}},
		{"tax code with a dash", "HKD", "A", "0123456789-001", "", []string{"taxCode"}},
		{"tax code with letters", "HKD", "A", "01234567AB", "", []string{"taxCode"}},
		{"tax code with inner space", "HKD", "A", "01234 56789", "", []string{"taxCode"}},
		{"blank names", " ", "", "", "", []string{"legalName", "ownerName"}},
		{"legal name of 200", r("ộ", 200), "A", "", "", nil},
		{"legal name of 201", r("ộ", 201), "A", "", "", []string{"legalName"}},
		{"owner name of 121", "HKD", r("a", 121), "", "", []string{"ownerName"}},
		{"address of 301", "HKD", "A", "", r("a", 301), []string{"address"}},
		{"control character", "HKD\x00", "A", "", "", []string{"legalName"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseEntityInfo(tt.legal, tt.owner, tt.tax, tt.address)
			if got := badFields(t, err); !slices.Equal(got, tt.want) {
				t.Errorf("bad fields %v, want %v", got, tt.want)
			}
		})
	}
	info, err := ParseEntityInfo("  HKD  ", " A ", " 0123456789 ", " Q1 ")
	if want := (EntityInfo{"HKD", "A", "0123456789", "Q1"}); err != nil || info != want {
		t.Errorf("got %+v, %v", info, err)
	}
}

func TestBusinessEntity(t *testing.T) {
	id, h := kernel.NewID(), kernel.NewID()
	e := NewBusinessEntity(id, h, EntityInfo{LegalName: "HKD", OwnerName: "A"}, t0)
	if s := e.State(); s.ID != id || s.HouseholdID != h || !s.CreatedAt.Equal(t0) || !s.UpdatedAt.Equal(t0) {
		t.Errorf("state = %+v", s)
	}
	if !e.MissingTaxCode() {
		t.Error("UC-05: no reminder for a missing tax code")
	}
	if e.Update(e.State().Info, t0.Add(time.Hour)) || !e.State().UpdatedAt.Equal(t0) {
		t.Error("an update without changes counted as a change")
	}
	later := t0.Add(time.Hour)
	if !e.Update(EntityInfo{LegalName: "HKD", OwnerName: "A", TaxCode: "0123456789"}, later) {
		t.Fatal("the change was not applied")
	}
	if e.MissingTaxCode() || !e.State().UpdatedAt.Equal(later) || !e.State().CreatedAt.Equal(t0) {
		t.Errorf("after update: %+v", e.State())
	}
	if restored := RestoreBusinessEntity(e.State()); restored.State() != e.State() {
		t.Error("restore lost data")
	}
}

func TestCheckCanDelete_UC05(t *testing.T) {
	if CheckCanDelete(0) != nil {
		t.Error("an entity without stores could not be deleted")
	}
	for _, n := range []int{1, 5} {
		if err := CheckCanDelete(n); !errors.Is(err, ErrEntityHasStores) {
			t.Errorf("with %d stores: %v", n, err)
		}
	}
}

func TestParseBankAccount_TAX02(t *testing.T) {
	tests := []struct {
		bank, number, holder string
		want                 []string
	}{
		{"Vietcombank", "0123456789", "NGUYEN VAN A", nil},
		{"VCB", "0123 4567 89", "A", nil}, // printed in groups
		{"VCB", "123", "A", []string{"accountNumber"}},
		{"VCB", strings.Repeat("1", 31), "A", []string{"accountNumber"}},
		{"VCB", "0123-4567", "A", []string{"accountNumber"}},
		{"", "0123456789", "", []string{"bankName", "accountHolder"}},
		// Limits match the database CHECKs, or a long value would be a 500.
		{strings.Repeat("ộ", 120), "0123456789", strings.Repeat("ộ", 120), nil},
		{strings.Repeat("a", 121), "0123456789", strings.Repeat("a", 121), []string{"bankName", "accountHolder"}},
	}
	for _, tt := range tests {
		info, err := ParseBankAccount(tt.bank, tt.number, tt.holder)
		if got := badFields(t, err); !slices.Equal(got, tt.want) {
			t.Errorf("%q: bad fields %v, want %v", tt.number, got, tt.want)
		}
		if err == nil && strings.Contains(info.AccountNumber, " ") {
			t.Errorf("spaces kept in %q", info.AccountNumber)
		}
	}
}

func TestBankAccount_UC05(t *testing.T) {
	id, h, ent := kernel.NewID(), kernel.NewID(), kernel.NewID()
	info := BankAccountInfo{"VCB", "0123456789", "A"}
	a := NewBankAccount(id, h, ent, info, t0)
	want := BankAccountState{id, h, ent, "VCB", "0123456789", "A", AccountStatusActive, t0}
	if a.State() != want {
		t.Errorf("state = %+v", a.State())
	}
	if err := a.Update(BankAccountInfo{"ACB", "999999", "B"}); err != nil || a.State().BankName != "ACB" || a.State().AccountNumber != "999999" || a.State().AccountHolder != "B" {
		t.Errorf("update: %+v, %v", a.State(), err)
	}
	a.Deactivate()
	before := a.State()
	if err := a.Update(info); !errors.Is(err, ErrAccountInactive) || a.State() != before {
		t.Errorf("a retired account was edited: %v", err)
	}
	if restored := RestoreBankAccount(before); before.Status != AccountStatusInactive || restored.State() != before {
		t.Error("deactivate or restore is wrong")
	}
}

func TestWallet(t *testing.T) {
	if got := badFields(t, func() error { _, err := ParseWallet("", " "); return err }()); !slices.Equal(got, []string{"provider", "account"}) {
		t.Errorf("bad fields %v", got)
	}
	if got := badFields(t, func() error { _, err := ParseWallet(strings.Repeat("ộ", 60), strings.Repeat("ộ", 60)); return err }()); got != nil {
		t.Errorf("60 characters refused: %v", got)
	}
	if got := badFields(t, func() error { _, err := ParseWallet(strings.Repeat("a", 61), strings.Repeat("a", 61)); return err }()); !slices.Equal(got, []string{"provider", "account"}) {
		t.Errorf("61 characters: %v", got)
	}
	info, err := ParseWallet(" MoMo ", " 0901234567 ")
	if err != nil || info != (WalletInfo{"MoMo", "0901234567"}) {
		t.Fatalf("%+v, %v", info, err)
	}
	id, h, ent := kernel.NewID(), kernel.NewID(), kernel.NewID()
	w := NewWallet(id, h, ent, info, t0)
	if w.State() != (WalletState{id, h, ent, "MoMo", "0901234567", AccountStatusActive, t0}) {
		t.Errorf("state = %+v", w.State())
	}
	if err := w.Update(WalletInfo{"ZaloPay", "x"}); err != nil || w.State().Provider != "ZaloPay" || w.State().Account != "x" {
		t.Errorf("update: %v", err)
	}
	w.Deactivate()
	before := w.State()
	if err := w.Update(info); !errors.Is(err, ErrAccountInactive) || w.State() != before || before.Status != AccountStatusInactive {
		t.Errorf("a retired wallet was edited: %v", err)
	}
	if restored := RestoreWallet(before); restored.State() != before {
		t.Error("restore lost data")
	}
}

func TestErrors_AreDistinct(t *testing.T) {
	seen := map[string]bool{}
	for _, e := range []*kernel.Error{ErrEntityHasStores, ErrEntityLocked, ErrStoreTypeUnavailable, ErrStoreSuspended,
		ErrStoreClosed, ErrStoreNotSuspended, ErrAccountInactive, ErrEntityNotFound, ErrAccountNotFound, ErrStoreLimit, ErrStoreNotFound} {
		if e.Code == "" || e.Message == "" || e.Kind == kernel.ErrorKindUnknown || seen[e.Code] {
			t.Errorf("error %+v is incomplete or reuses a code", e)
		}
		seen[e.Code] = true
	}
}
