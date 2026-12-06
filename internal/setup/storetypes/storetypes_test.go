package storetypes

import (
	"encoding/json"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"familyshop-hub/internal/setup/domain"
)

func TestLoad_EmbeddedFiles(t *testing.T) {
	r, err := Load(Files)
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, st := range r.Available() {
		codes = append(codes, st.Code)
	}
	want := []string{"fnb.bakery", "fnb.milk_tea", "fnb.restaurant", "serial.motorbike", "serial.phone"}
	if !slices.Equal(codes, want) {
		t.Errorf("available = %v, want %v (F&B first, then by code)", codes, want)
	}

	milk, ok := r.Get("fnb.milk_tea", 1)
	if !ok || !slices.Equal(milk.Seed.Categories, []string{"Trà sữa", "Cà phê", "Topping", "Nguyên liệu"}) {
		t.Errorf("UC-06: milk tea seed = %v", milk.Seed.Categories)
	}
	if len(milk.Seed.OptionGroups) != 2 || milk.Seed.OptionGroups[0].Options[1].PriceDelta != 6000 {
		t.Errorf("milk tea option groups = %+v", milk.Seed.OptionGroups)
	}
	if _, ok := r.Get("fnb.milk_tea", 2); ok {
		t.Error("found a version that does not exist")
	}
	if latest, ok := r.Latest("fnb.milk_tea"); !ok || latest.Version != 1 {
		t.Errorf("latest = %d, %v", latest.Version, ok)
	}
	if _, ok := r.Latest("nope.x"); ok {
		t.Error("found an unknown type")
	}
}

// TestLoad_MatchesDocument compares each type with the table "Loại hình MVP"
// of docs/store-types.md: name, group, capabilities and the default for
// selling without stock (BR-13).
func TestLoad_MatchesDocument(t *testing.T) {
	r, err := Load(Files)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile("../../../docs/store-types.md")
	if err != nil {
		t.Fatal(err)
	}
	core := []string{"core.catalog", "core.pos", "core.cashbook", "core.customer"}
	rows := 0
	for line := range strings.Lines(string(doc)) {
		cells := strings.Split(strings.TrimSpace(line), "|")
		// | `code` | name | group | capabilities | negative stock |
		if len(cells) != 7 || !strings.HasPrefix(strings.TrimSpace(cells[1]), "`") || !strings.Contains(cells[3], "&") && !strings.Contains(cells[3], "Serial") {
			continue
		}
		rows++
		code := strings.Trim(strings.TrimSpace(cells[1]), "`")
		st, ok := r.Latest(code)
		if !ok {
			t.Errorf("%s is documented but has no file", code)
			continue
		}
		var want []string
		for _, c := range strings.Split(cells[4], ",") {
			if c = strings.TrimSpace(c); c == "core.*" {
				want = append(want, core...)
			} else {
				want = append(want, c)
			}
		}
		slices.Sort(want)
		var got []string
		for _, c := range st.Capabilities.All() {
			got = append(got, string(c))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s capabilities = %v, document says %v", code, got, want)
		}
		if st.Name != strings.TrimSpace(cells[2]) {
			t.Errorf("%s name = %q, document says %q", code, st.Name, strings.TrimSpace(cells[2]))
		}
		if wantGroup := map[string]domain.StoreGroup{"F&B": domain.GroupFNB, "Serial": domain.GroupSerial}[strings.TrimSpace(cells[3])]; st.Group != wantGroup {
			t.Errorf("%s group = %s", code, st.Group)
		}
		if allow := strings.TrimSpace(cells[5]) == "Cho phép"; st.AllowNegativeStock != allow {
			t.Errorf("BR-13: %s allows negative stock = %v, document says %q", code, st.AllowNegativeStock, cells[5])
		}
	}
	if rows != 5 {
		t.Errorf("parsed %d rows from the document, want 5", rows)
	}
}

// valid is a correct file to start each broken variant from.
func valid() map[string]any {
	var m map[string]any
	raw := `{"code":"fnb.test","version":1,"name":"Thử","description":"Mô tả","group":"FNB","icon":"cup-soda",
	"available":true,"capabilities":["core.catalog","core.pos","core.cashbook","fnb.options"],
	"defaults":{"allowNegativeStock":true},
	"productAttributes":[{"key":"origin","label":"Xuất xứ","type":"text","required":false},
	                     {"key":"size","label":"Cỡ","type":"select","options":["S","M"]}],
	"seed":{"categories":["A","B"],"optionGroups":[{"name":"Size","selection":"MULTI","maxSelect":2,
	"options":[{"name":"M","priceDelta":0},{"name":"L","priceDelta":5000}]}]}}`
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		panic(err)
	}
	return m
}

func fsOf(t *testing.T, files map[string]any) fs.FS {
	t.Helper()
	m := fstest.MapFS{}
	for name, content := range files {
		data, ok := content.([]byte)
		if !ok {
			var err error
			if data, err = json.Marshal(content); err != nil {
				t.Fatal(err)
			}
		}
		m[name] = &fstest.MapFile{Data: data}
	}
	return m
}

func TestLoad_ValidVariant(t *testing.T) {
	one := valid()
	one["seed"].(map[string]any)["optionGroups"].([]any)[0].(map[string]any)["maxSelect"] = 1
	if _, err := Load(fsOf(t, map[string]any{"fnb.test/v1.json": one})); err != nil {
		t.Errorf("maxSelect 1 is valid: %v", err)
	}
	r, err := Load(fsOf(t, map[string]any{"fnb.test/v1.json": valid()}))
	if err != nil {
		t.Fatal(err)
	}
	st, _ := r.Get("fnb.test", 1)
	if st.Icon != "cup-soda" || len(st.ProductAttributes) != 2 || st.ProductAttributes[1].Type != domain.AttrSelect {
		t.Errorf("loaded %+v", st)
	}
}

func TestLoad_RejectsBrokenFiles(t *testing.T) {
	set := func(path string, v any) func(map[string]any) {
		return func(m map[string]any) {
			keys := strings.Split(path, ".")
			cur := m
			for _, k := range keys[:len(keys)-1] {
				switch next := cur[k].(type) {
				case map[string]any:
					cur = next
				case []any:
					cur = next[0].(map[string]any)
				}
			}
			if v == nil {
				delete(cur, keys[len(keys)-1])
			} else {
				cur[keys[len(keys)-1]] = v
			}
		}
	}
	attr := func(a map[string]any) func(map[string]any) {
		return func(m map[string]any) { m["productAttributes"] = append(m["productAttributes"].([]any), a) }
	}
	tests := []struct {
		name   string
		change func(map[string]any)
		want   string
	}{
		{"code differs from folder", set("code", "fnb.other"), "do not match the file name"},
		{"version differs from name", set("version", 2), "do not match the file name"},
		{"no name", set("name", " "), "name and description are required"},
		{"unknown group", set("group", "RETAIL"), "group must be FNB or SERIAL"},
		{"bad icon", set("icon", "Cup Soda"), "icon must be a lucide icon name"},
		{"no available", set("available", nil), "available is required"},
		{"no negative stock default", set("defaults.allowNegativeStock", nil), "allowNegativeStock is required"},
		{"unknown capability", set("capabilities", []string{"core.catalog", "core.cashbook", "magic"}), "unknown capability"},
		{"missing dependency", set("capabilities", []string{"core.catalog", "core.cashbook", "core.customer"}), "needs"},
		{"camelCase key", set("productAttributes.key", "shelfLife"), "snake_case"},
		{"key twice", attr(map[string]any{"key": "origin", "label": "x", "type": "text"}), "key used twice"},
		{"no label", attr(map[string]any{"key": "x", "label": "", "type": "text"}), "label is required"},
		{"select without options", attr(map[string]any{"key": "x", "label": "x", "type": "select"}), "needs options"},
		{"repeated options", attr(map[string]any{"key": "x", "label": "x", "type": "multiselect", "options": []string{"a", "A"}}), "options repeat"},
		{"text with options", attr(map[string]any{"key": "x", "label": "x", "type": "text", "options": []string{"a"}}), "only select and multiselect"},
		{"unknown type", attr(map[string]any{"key": "x", "label": "x", "type": "color"}), "unknown type"},
		{"repeated category", set("seed.categories", []string{"A", " a "}), "category names repeat"},
		{"empty category", set("seed.categories", []string{"A", ""}), "empty category"},
		{"options without capability", set("capabilities", []string{"core.catalog", "core.pos", "core.cashbook"}), "option groups need"},
		{"bad selection", set("seed.optionGroups.selection", "SOME"), "SINGLE or MULTI"},
		{"maxSelect on single", func(m map[string]any) { set("seed.optionGroups.selection", "SINGLE")(m) }, "maxSelect only for MULTI"},
		{"maxSelect too large", set("seed.optionGroups.maxSelect", 3), "maxSelect only for MULTI"},
		{"maxSelect negative", set("seed.optionGroups.maxSelect", -1), "maxSelect only for MULTI"},
		{"option group without options", set("seed.optionGroups.options", []any{}), "needs a name and options"},
		{"option group without name", set("seed.optionGroups.name", " "), "needs a name and options"},
		{"negative price", set("seed.optionGroups.options", []map[string]any{{"name": "M", "priceDelta": -1}}), "price delta"},
		{"repeated option", set("seed.optionGroups.options", []map[string]any{{"name": "M"}, {"name": "m"}}), "option names repeat"},
		{"unknown field", set("visible", true), "unknown field"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := valid()
			tt.change(m)
			_, err := Load(fsOf(t, map[string]any{"fnb.test/v1.json": m}))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestLoad_NoMisleadingFollowUpErrors(t *testing.T) {
	m := valid()
	m["capabilities"] = []string{"core.catalog", "core.cashbook", "core.pos", "fnb.options", "pos.magic"}
	_, err := Load(fsOf(t, map[string]any{"fnb.test/v1.json": m}))
	if err == nil || !strings.Contains(err.Error(), "unknown capability") || strings.Contains(err.Error(), "option groups need") {
		t.Errorf("err = %v, want only the capability problem", err)
	}
}

func TestLoad_ReportsEveryFile(t *testing.T) {
	bad := valid()
	bad["icon"] = "X"
	_, err := Load(fsOf(t, map[string]any{
		"fnb.test/v1.json":  bad,
		"fnb.other/v1.json": []byte("{"),
		"fnb.test/v2.json":  valid(), // version mismatch with its name
		"readme.txt":        []byte("x"),
	}))
	if err == nil {
		t.Fatal("no error")
	}
	for _, f := range []string{"fnb.test/v1.json", "fnb.other/v1.json", "fnb.test/v2.json", "readme.txt"} {
		if !strings.Contains(err.Error(), f) {
			t.Errorf("error does not name %s:\n%v", f, err)
		}
	}
	if _, err := Load(fstest.MapFS{}); err == nil {
		t.Error("an empty directory was accepted")
	}
}

func TestLoad_LatestVersionWins(t *testing.T) {
	v2 := valid()
	v2["version"], v2["name"] = 2, "Thử v2"
	hidden := valid()
	hidden["code"], hidden["available"] = "fnb.hidden", false
	r, err := Load(fsOf(t, map[string]any{"fnb.test/v1.json": valid(), "fnb.test/v2.json": v2, "fnb.hidden/v1.json": hidden}))
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := r.Latest("fnb.test"); st.Version != 2 {
		t.Errorf("latest = %d", st.Version)
	}
	if st, ok := r.Get("fnb.test", 1); !ok || st.Name != "Thử" {
		t.Error("older version is gone: stores pinned to it would break (BR-03)")
	}
	if a := r.Available(); len(a) != 1 || a[0].Version != 2 {
		t.Errorf("available = %+v, want only the latest visible type", a)
	}
}
