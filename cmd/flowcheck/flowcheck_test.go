package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixture copies testdata/repo to a temporary directory and brings its flow
// to the canonical form with the right lines, as flows-fix would.
func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("testdata/repo")); err != nil {
		t.Fatal(err)
	}
	if rp, err := Run(root, true); err != nil || len(rp.Errors) > 0 {
		t.Fatalf("fixing the fixture: %v %v", err, rp.Errors)
	}
	return root
}

func edit(t *testing.T, root, file, old, replacement string) {
	t.Helper()
	path := filepath.Join(root, file)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(raw), old) != 1 {
		t.Fatalf("%s: %q does not occur exactly once", file, old)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), old, replacement, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, root string, fix bool) Report {
	t.Helper()
	rp, err := Run(root, fix)
	if err != nil {
		t.Fatal(err)
	}
	return rp
}

func wantError(t *testing.T, rp Report, part string) {
	t.Helper()
	for _, e := range rp.Errors {
		if strings.Contains(e, part) {
			return
		}
	}
	t.Errorf("no error containing %q in %q", part, rp.Errors)
}

const flowFile = "docs/flows/tao-hang.flow.json"

func TestRun_FixtureIsClean(t *testing.T) {
	root := fixture(t)
	rp := check(t, root, false)
	if len(rp.Errors) > 0 || len(rp.Warnings) > 0 || rp.Flows != 1 {
		t.Fatalf("report = %+v", rp)
	}
	f, _, err := readFlow(filepath.Join(root, flowFile))
	if err != nil {
		t.Fatal(err)
	}
	// -fix put each symbol on its declaration line.
	lines := map[string]int{}
	for _, n := range f.Nodes {
		lines[n.ID] = n.Line
	}
	want := map[string]int{"actor": 0, "uc.create": 9, "dom.rename": 16, "q.insert": 1, "tbl.items": 2}
	for id, line := range want {
		if lines[id] != line {
			t.Errorf("%s at line %d, want %d", id, lines[id], line)
		}
	}
	idx, err := os.ReadFile(filepath.Join(root, "docs/flows/index.json"))
	if err != nil || !strings.Contains(string(idx), `"slug": "tao-hang"`) || !strings.Contains(string(idx), `"implemented": 5`) {
		t.Errorf("index = %s, %v", idx, err)
	}
}

func TestRun_MovedLineIsFixable(t *testing.T) {
	root := fixture(t)
	edit(t, root, "internal/shop/app/svc.go", "// CreateItem creates", "\n// CreateItem creates")
	wantError(t, check(t, root, false), "internal/shop/app.(*Service).CreateItem đang ở dòng 10, flow ghi 9 → make flows-fix")
	if rp := check(t, root, true); len(rp.Errors) > 0 {
		t.Errorf("after -fix: %v", rp.Errors)
	}
	if rp := check(t, root, false); len(rp.Errors) > 0 {
		t.Errorf("after -fix, check: %v", rp.Errors)
	}
}

func TestRun_CodeChanges(t *testing.T) {
	tests := []struct {
		name, file, old, replacement, want string
	}{
		{"renamed function", "internal/shop/app/svc.go", "CreateItem(", "MakeItem(",
			"không tìm thấy internal/shop/app.(*Service).CreateItem trong internal/shop/app/svc.go"},
		{"value receiver", "internal/shop/domain/item.go", "func (i *Item) Rename", "func (i Item) Rename", "không tìm thấy internal/shop/domain.(*Item).Rename"},
		{"signature", "internal/shop/app/svc.go", "name string,", "name string, price int64,", "signature đã đổi"},
		{"field removed", "internal/shop/domain/item.go", "Price int64", "Cost  int64", "field Price không còn trong internal/shop/domain.Item"},
		{"field type", "internal/shop/domain/item.go", "Price int64", "Price int32", "field Price có kiểu int32, flow ghi int64"},
		{"error code", "internal/shop/domain/item.go", `"NAME_TAKEN"`, `"NAME_USED"`, "có mã NAME_USED, flow ghi NAME_TAKEN"},
		{"column removed", "db/migrations/0001_items.sql", "    price bigint", "    cost  bigint", "field price không còn trong table:items"},
		{"table renamed", "db/migrations/0001_items.sql", "CREATE TABLE items", "CREATE TABLE goods", "không có CREATE TABLE items"},
		{"query renamed", "db/queries/shop/items.sql", "InsertItem", "AddItem", "không có query InsertItem"},
		{"operation renamed", "api/openapi.yaml", "operationId: createItem", "operationId: addItem", "operationId của POST /stores/{storeId}/items là addItem"},
		{"method removed", "api/openapi.yaml", "    post:", "    put:", "không có POST /stores/{storeId}/items"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := fixture(t)
			edit(t, root, tt.file, tt.old, tt.replacement)
			wantError(t, check(t, root, false), tt.want)
			// -fix only moves lines; a real change still fails.
			wantError(t, check(t, root, true), tt.want)
		})
	}
}

func TestRun_FlowMistakes(t *testing.T) {
	tests := []struct {
		name, old, replacement, want string
	}{
		{"unknown field", `"label": "Chủ hộ",`, `"label": "Chủ hộ", "colour": "red",`, "JSON không đúng schema"},
		{"edge to nowhere", `"to": "tbl.items"`, `"to": "tbl.none"`, `trỏ tới node "tbl.none" không có`},
		{"bad kind", `"kind": "usecase"`, `"kind": "service"`, `kind "service" không hợp lệ`},
		{"actor with layer", `"kind": "actor",`, `"kind": "actor", "layer": "domain",`, "actor không thuộc layer nào"},
		{"error path without condition", `"condition": "trùng tên"`, `"condition": ""`, "nhánh error cần condition"},
		{"unknown group", `"group": "tx"
    },
    {
      "id": "e2"`, `"group": "nope"
    },
    {
      "id": "e2"`, `group "nope" không có`},
		{"status", `"status": "implemented"
    },
    {
      "id": "uc.create"`, `"status": "planned"
    },
    {
      "id": "uc.create"`, `là "implemented" nhưng theo các node phải là "partial"`},
		{"slug", `"slug": "tao-hang"`, `"slug": "tao-hang-2"`, "phải trùng tên file"},
		{"relation", `"to": "ItemRow"`, `"to": "Row"`, `quan hệ tới entity "Row" không có`},
		{"error node", `"node": "uc.create"`, `"node": "uc.none"`, `node "uc.none" không có`},
		{"http status", `"status": 409`, `"status": 200`, "status HTTP 200"},
		{"file of another package", `"file": "internal/shop/app/svc.go"`, `"file": "internal/shop/domain/item.go"`,
			"không thuộc package internal/shop/app"},
		{"duplicate id", `"id": "e2"`, `"id": "e1"`, `id "e1" bị trùng`},
		{"formatting", `"schemaVersion": 1,`, `"schemaVersion":1,`, "chưa ở định dạng chuẩn"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := fixture(t)
			edit(t, root, flowFile, tt.old, tt.replacement)
			wantError(t, check(t, root, false), tt.want)
		})
	}
}

func TestRun_StaleIndex(t *testing.T) {
	root := fixture(t)
	edit(t, root, flowFile, `"name": "Tạo hàng"`, `"name": "Tạo mặt hàng"`)
	wantError(t, check(t, root, false), "index.json: chưa khớp")
	if rp := check(t, root, true); len(rp.Errors) > 0 {
		t.Errorf("after -fix: %v", rp.Errors)
	}
}

// TestRun_PlannedFlow: before the code exists a flow may name symbols that
// are not there yet; once one appears the check asks for a sync.
func TestRun_PlannedFlow(t *testing.T) {
	root := fixture(t)
	path := filepath.Join(root, flowFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.ReplaceAll(string(raw), `"status": "implemented"`, `"status": "planned"`)
	s = strings.Replace(s, `"line": 9,`, ``, 1)
	s = strings.ReplaceAll(s, "CreateItem", "NewItem")
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	rp := check(t, root, true)
	for _, e := range rp.Errors {
		if !strings.Contains(e, "index.json") {
			t.Errorf("planned flow: %s", e)
		}
	}
	if len(rp.Warnings) == 0 || !strings.Contains(strings.Join(rp.Warnings, "\n"), "(*Item).Rename đã có trong code, hãy chạy /flow-viz sync") {
		t.Errorf("warnings = %v", rp.Warnings)
	}
}

func TestNormalize(t *testing.T) {
	got := normalize("func (s *Service) Do(\n\tctx context.Context,\n\tx int,\n) error")
	if got != "func (s *Service) Do(ctx context.Context, x int) error" {
		t.Errorf("normalize = %q", got)
	}
}
