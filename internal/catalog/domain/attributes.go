package domain

import (
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// AttributeType is the kind of a dynamic product attribute (store-types.md).
type AttributeType string

// Attribute types.
const (
	AttrText        AttributeType = "text"
	AttrNumber      AttributeType = "number"
	AttrSelect      AttributeType = "select"
	AttrMultiselect AttributeType = "multiselect"
	AttrDate        AttributeType = "date"
)

// AttributeDef declares a dynamic product field of the store's type. The
// catalog keeps its own copy of the definition, filled from setup, so that
// this package does not depend on another context.
type AttributeDef struct {
	Key        string
	Label      string
	Type       AttributeType
	Required   bool
	Options    []string // select and multiselect
	Deprecated bool     // kept readable, no longer required
}

// Attributes are the values of a product's dynamic fields, keyed by
// AttributeDef.Key, as they come from JSON: text, select and date are
// strings, number is float64, multiselect is a list of strings.
type Attributes map[string]any

const maxAttributeText = 500

// ValidateAttributes checks values against the store type's definitions and
// returns a clean copy: text trimmed, empty values dropped. Problems are
// reported per field as "attributes.<key>". A key the type does not define
// is an error rather than silently kept, so a typo in a client is noticed.
func ValidateAttributes(defs []AttributeDef, values Attributes) (Attributes, error) {
	var f fieldErrors
	clean := Attributes{}
	known := make(map[string]AttributeDef, len(defs))
	for _, d := range defs {
		known[d.Key] = d
	}
	for key := range values {
		if _, ok := known[key]; !ok {
			f.add("attributes."+key, "Trường này không có trong loại hình của cửa hàng")
		}
	}
	for _, d := range defs {
		field := "attributes." + d.Key
		raw, present := values[d.Key]
		if !present || isEmptyAttribute(raw) {
			if d.Required && !d.Deprecated {
				f.add(field, "Không được để trống")
			}
			continue
		}
		v, msg := d.check(raw)
		if msg != "" {
			f.add(field, msg)
			continue
		}
		clean[d.Key] = v
	}
	if err := f.err(); err != nil {
		return nil, err
	}
	return clean, nil
}

func isEmptyAttribute(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case []string:
		return len(x) == 0
	}
	return false
}

// check returns the cleaned value of raw, or a message saying why it does
// not fit the definition.
func (d AttributeDef) check(raw any) (any, string) {
	switch d.Type {
	case AttrText:
		s, ok := raw.(string)
		if !ok {
			return nil, "Phải là chữ"
		}
		var f fieldErrors
		v := f.text("", s, 0, maxAttributeText)
		if len(f) > 0 {
			return nil, f[0].Message
		}
		return v, ""
	case AttrNumber:
		n, ok := raw.(float64)
		if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, "Phải là số"
		}
		return n, ""
	case AttrSelect:
		s, ok := raw.(string)
		if !ok || !slices.Contains(d.Options, s) {
			return nil, "Hãy chọn một giá trị trong danh sách"
		}
		return s, ""
	case AttrMultiselect:
		list, ok := stringList(raw)
		if !ok {
			return nil, "Hãy chọn các giá trị trong danh sách"
		}
		seen := map[string]bool{}
		for _, s := range list {
			if !slices.Contains(d.Options, s) || seen[s] {
				return nil, "Hãy chọn các giá trị trong danh sách, mỗi giá trị một lần"
			}
			seen[s] = true
		}
		return list, ""
	case AttrDate:
		s, ok := raw.(string)
		if !ok {
			return nil, "Ngày phải có dạng YYYY-MM-DD"
		}
		if _, err := time.Parse(time.DateOnly, s); err != nil {
			return nil, "Ngày phải có dạng YYYY-MM-DD"
		}
		return s, ""
	}
	// Definitions are validated when the API starts, so this means a new
	// type was added to store-types.md without code here.
	return nil, "Kiểu trường chưa được hỗ trợ"
}

// stringList accepts a JSON array of strings, as decoded into []any.
func stringList(raw any) ([]string, bool) {
	switch x := raw.(type) {
	case []string:
		return slices.Clone(x), true
	case []any:
		out := make([]string, 0, len(x))
		for _, v := range x {
			s, ok := v.(string)
			if !ok || !utf8.ValidString(s) {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	}
	return nil, false
}
