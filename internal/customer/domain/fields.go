package domain

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"familyshop-hub/internal/kernel"
)

// fieldErrors collects validation problems so a form shows all of them.
type fieldErrors []kernel.FieldError

func (f *fieldErrors) add(field, message string) {
	*f = append(*f, kernel.FieldError{Field: field, Message: message})
}

func (f fieldErrors) err() error {
	if len(f) == 0 {
		return nil
	}
	return kernel.NewValidationError(f...)
}

// text trims raw and checks its length in characters. Control characters and
// invalid UTF-8 are refused because PostgreSQL rejects some of them with an
// error a person could not understand.
func (f *fieldErrors) text(field, raw string, minLen, maxLen int) string {
	v := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(v)
	switch {
	case minLen > 0 && v == "":
		f.add(field, "Không được để trống")
	case n > maxLen:
		f.add(field, fmt.Sprintf("Dài tối đa %d ký tự", maxLen))
	case !utf8.ValidString(v) || strings.ContainsFunc(v, unicode.IsControl):
		f.add(field, "Có ký tự không hợp lệ")
	}
	return v
}

func isBlank(s string) bool { return strings.TrimSpace(s) == "" }
