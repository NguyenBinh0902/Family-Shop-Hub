package domain_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"familyshop-hub/internal/kernel"
)

var now = time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC)

func money(m kernel.Money) *kernel.Money { return &m }

func fieldsOf(t *testing.T, err error) []string {
	t.Helper()
	if err == nil {
		return nil
	}
	var e *kernel.Error
	if !errors.As(err, &e) || e.Code != kernel.CodeValidation {
		t.Fatalf("err = %v, want a validation error", err)
	}
	var fields []string
	for _, f := range e.Fields {
		fields = append(fields, f.Field)
	}
	slices.Sort(fields)
	return fields
}

func costOf(c *kernel.Money) string {
	if c == nil {
		return "none"
	}
	return c.String()
}
