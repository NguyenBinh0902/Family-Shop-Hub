package domain_test

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/kernel"
)

var phoneAttrs = []domain.AttributeDef{
	{Key: "color", Label: "Màu", Type: domain.AttrText, Required: true},
	{Key: "storage_gb", Label: "Dung lượng", Type: domain.AttrNumber},
	{Key: "condition", Label: "Tình trạng", Type: domain.AttrSelect, Options: []string{"Mới", "Cũ"}},
	{Key: "features", Label: "Tính năng", Type: domain.AttrMultiselect, Options: []string{"5G", "NFC", "Sạc nhanh"}},
	{Key: "released_on", Label: "Ngày ra mắt", Type: domain.AttrDate},
	{Key: "old_code", Label: "Mã cũ", Type: domain.AttrText, Required: true, Deprecated: true},
}

// fieldsOf returns the fields of a validation error, failing the test for
// any other error.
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

func TestValidateAttributes_UC09(t *testing.T) {
	tests := []struct {
		name       string
		values     domain.Attributes
		wantFields []string
		want       domain.Attributes
	}{
		{
			name:   "all types valid, text trimmed, JSON array accepted",
			values: domain.Attributes{"color": "  Đen ", "storage_gb": 128.0, "condition": "Mới", "features": []any{"5G", "NFC"}, "released_on": "2026-09-01"},
			want:   domain.Attributes{"color": "Đen", "storage_gb": 128.0, "condition": "Mới", "features": []string{"5G", "NFC"}, "released_on": "2026-09-01"},
		},
		{
			name:   "empty optional values are dropped",
			values: domain.Attributes{"color": "Đen", "storage_gb": nil, "condition": "", "features": []any{}},
			want:   domain.Attributes{"color": "Đen"},
		},
		{name: "required missing", values: domain.Attributes{}, wantFields: []string{"attributes.color"}},
		{name: "required blank", values: domain.Attributes{"color": "   "}, wantFields: []string{"attributes.color"}},
		{
			name:   "deprecated required field is optional but kept",
			values: domain.Attributes{"color": "Đen", "old_code": "A1"},
			want:   domain.Attributes{"color": "Đen", "old_code": "A1"},
		},
		{name: "unknown key", values: domain.Attributes{"color": "Đen", "colour": "x"}, wantFields: []string{"attributes.colour"}},
		{
			name: "wrong types",
			values: domain.Attributes{
				"color": 5.0, "storage_gb": "128", "condition": "Hỏng", "features": []any{"5G", 1.0}, "released_on": "01/09/2026",
			},
			wantFields: []string{"attributes.color", "attributes.condition", "attributes.features", "attributes.released_on", "attributes.storage_gb"},
		},
		{name: "infinite number", values: domain.Attributes{"color": "Đen", "storage_gb": math.Inf(1)}, wantFields: []string{"attributes.storage_gb"}},
		{name: "not a number", values: domain.Attributes{"color": "Đen", "storage_gb": math.NaN()}, wantFields: []string{"attributes.storage_gb"}},
		{name: "repeated multiselect value", values: domain.Attributes{"color": "Đen", "features": []any{"5G", "5G"}}, wantFields: []string{"attributes.features"}},
		{name: "text too long", values: domain.Attributes{"color": strings.Repeat("ữ", 501)}, wantFields: []string{"attributes.color"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := domain.ValidateAttributes(phoneAttrs, tt.values)
			if fields := fieldsOf(t, err); !slices.Equal(fields, tt.wantFields) {
				t.Fatalf("fields = %v, want %v", fields, tt.wantFields)
			}
			if tt.wantFields == nil && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %#v, want %#v", got, tt.want)
			}
		})
	}
}
