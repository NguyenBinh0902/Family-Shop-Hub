package domain_test

import (
	"errors"
	"slices"
	"testing"

	"familyshop-hub/internal/kernel"
)

// fieldsOf returns the sorted field names of err, which must be a
// *kernel.Error with the given code.
func fieldsOf(t *testing.T, err error, code string) []string {
	t.Helper()
	var e *kernel.Error
	if !errors.As(err, &e) || e.Code != code {
		t.Fatalf("err = %v, want code %s", err, code)
	}
	var fields []string
	for _, f := range e.Fields {
		fields = append(fields, f.Field)
	}
	slices.Sort(fields)
	return fields
}

func ptr[T any](v T) *T { return &v }
