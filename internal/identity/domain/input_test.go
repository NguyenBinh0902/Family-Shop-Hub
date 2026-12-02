package domain

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"familyshop-hub/internal/kernel"
)

func fieldsOf(t *testing.T, err error) []string {
	t.Helper()
	if err == nil {
		return nil
	}
	var e *kernel.Error
	if !errors.As(err, &e) || e.Code != kernel.CodeValidation {
		t.Fatalf("err = %v, want a validation error", err)
	}
	var names []string
	for _, f := range e.Fields {
		if f.Message == "" {
			t.Errorf("field %s has no message", f.Field)
		}
		names = append(names, f.Field)
	}
	return names
}

func TestParseRegistration_UC01(t *testing.T) {
	const phone, name, pass, house = "+84 901 234 567", "Nguyễn Văn A", "matkhau1", "Hộ A"
	r := strings.Repeat
	tests := []struct {
		name                     string
		phone, display, password string
		household                string
		want                     []string
	}{
		{"valid", phone, name, pass, house, nil},
		{"bad phone", "12345", name, pass, house, []string{"phone"}},
		{"blank name", phone, " \t ", pass, house, []string{"displayName"}},
		{"name of 80 characters, not bytes", phone, r("ễ", 80), pass, house, nil},
		{"name of 81", phone, r("ễ", 81), pass, house, []string{"displayName"}},
		{"NUL in name", phone, "a\x00b", pass, house, []string{"displayName"}},
		{"newline in name", phone, "a\nb", pass, house, []string{"displayName"}},
		{"invalid UTF-8", phone, "a\xffb", pass, house, []string{"displayName"}},
		{"password of 7", phone, name, r("a", 7), house, []string{"password"}},
		{"password of 7 characters but 21 bytes", phone, name, r("ễ", 7), house, []string{"password"}},
		{"password of 8", phone, name, r("a", 8), house, nil},
		{"password of 128", phone, name, r("ễ", 128), house, nil},
		{"password of 129", phone, name, r("a", 129), house, []string{"password"}},
		{"blank household", phone, name, pass, " ", []string{"householdName"}},
		{"household of 120", phone, name, pass, r("ộ", 120), nil},
		{"household of 121", phone, name, pass, r("ộ", 121), []string{"householdName"}},
		{"every problem at once", "x", "", "x", "", []string{"phone", "displayName", "password", "householdName"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseRegistration(tt.phone, tt.display, tt.password, &tt.household)
			if got := fieldsOf(t, err); !slices.Equal(got, tt.want) {
				t.Errorf("bad fields = %v, want %v", got, tt.want)
			}
		})
	}

	house2 := "  Hộ A "
	got, err := ParseRegistration(phone, "  Nguyễn Văn A ", pass, &house2)
	if want := (Registration{"0901234567", "Nguyễn Văn A", "Hộ A"}); err != nil || got != want {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
	if got, err := ParseRegistration(phone, name, pass, nil); err != nil || got.HouseholdName != "" {
		t.Errorf("UC-03: without household: %+v, %v", got, err)
	}
}

func TestCheckNewPassword(t *testing.T) {
	if err := CheckNewPassword("12345678"); err != nil {
		t.Error(err)
	}
	if got := fieldsOf(t, CheckNewPassword("1234567")); !slices.Equal(got, []string{"newPassword"}) {
		t.Errorf("fields = %v", got)
	}
}

func TestErrors_AreDistinctAndComplete(t *testing.T) {
	all := []*kernel.Error{
		ErrInvalidCredentials, ErrLoginLocked, ErrPhoneTaken, ErrOTPInvalid, ErrTooManyOTPRequests, ErrPasswordResetUnavailable, ErrMemberLimit,
		ErrLastOwner, ErrHouseholdSuspended, ErrAlreadyMember, ErrHasRoleAtStore, ErrMembershipRevoked,
		ErrInvitationExpired, ErrInvitationUsed, ErrInvitationRevoked, ErrInvitationNotFound, ErrMemberNotFound,
		ErrStoreNotFound, ErrStoreClosed,
	}
	seen := map[string]bool{}
	for _, e := range all {
		if e.Code == "" || e.Message == "" || e.Kind == kernel.ErrorKindUnknown {
			t.Errorf("incomplete error %+v", e)
		}
		if seen[e.Code] {
			t.Errorf("code %s is used twice, so errors.Is cannot tell them apart", e.Code)
		}
		seen[e.Code] = true
	}
}
