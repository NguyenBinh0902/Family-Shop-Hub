package domain

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"familyshop-hub/internal/kernel"
)

// Password length limits, in characters. The maximum bounds the work an
// anonymous request can cause in argon2id.
const (
	MinPasswordLength = 8
	MaxPasswordLength = 128
)

const (
	maxDisplayName   = 80
	maxHouseholdName = 120
)

// Registration is validated registration input (UC-01).
type Registration struct {
	Phone         kernel.Phone
	DisplayName   string
	HouseholdName string // empty when registering through an invitation
}

// ParseRegistration validates every field and reports all problems at once.
// householdName is nil when registering through an invitation (UC-03). The
// password is only checked: the caller hashes it, it is never kept here.
func ParseRegistration(phone, displayName, password string, householdName *string) (Registration, error) {
	var (
		r      Registration
		fields []kernel.FieldError
		err    error
	)
	if r.Phone, err = kernel.ParsePhone(phone); err != nil {
		fields = append(fields, kernel.FieldError{Field: "phone", Message: "Số điện thoại không đúng định dạng"})
	}
	if f := parseName("displayName", displayName, maxDisplayName, &r.DisplayName); f != nil {
		fields = append(fields, *f)
	}
	if f := checkPassword("password", password); f != nil {
		fields = append(fields, *f)
	}
	if householdName != nil {
		if f := parseName("householdName", *householdName, maxHouseholdName, &r.HouseholdName); f != nil {
			fields = append(fields, *f)
		}
	}
	if fields != nil {
		return Registration{}, kernel.NewValidationError(fields...)
	}
	return r, nil
}

// CheckNewPassword validates the new password of a reset (UC-02).
func CheckNewPassword(password string) error {
	if f := checkPassword("newPassword", password); f != nil {
		return kernel.NewValidationError(*f)
	}
	return nil
}

func checkPassword(field, password string) *kernel.FieldError {
	switch n := utf8.RuneCountInString(password); {
	case n < MinPasswordLength:
		return &kernel.FieldError{Field: field, Message: fmt.Sprintf("Mật khẩu cần ít nhất %d ký tự", MinPasswordLength)}
	case n > MaxPasswordLength:
		return &kernel.FieldError{Field: field, Message: fmt.Sprintf("Mật khẩu dài tối đa %d ký tự", MaxPasswordLength)}
	}
	return nil
}

// parseName trims raw into dst. Control characters and invalid UTF-8 are
// rejected here because PostgreSQL would refuse some of them with an error
// the user could not understand.
func parseName(field, raw string, maxLen int, dst *string) *kernel.FieldError {
	name := strings.TrimSpace(raw)
	switch {
	case name == "":
		return &kernel.FieldError{Field: field, Message: "Không được để trống"}
	case utf8.RuneCountInString(name) > maxLen:
		return &kernel.FieldError{Field: field, Message: fmt.Sprintf("Dài tối đa %d ký tự", maxLen)}
	case !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl):
		return &kernel.FieldError{Field: field, Message: "Có ký tự không hợp lệ"}
	}
	*dst = name
	return nil
}
