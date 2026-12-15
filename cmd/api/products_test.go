package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/platform/httpapi"
)

func decode[T any](t *testing.T, r response) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(r.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", r.Body, err)
	}
	return v
}

func storePath(st httpapi.Store, rest string) string { return "/stores/" + st.Id.String() + rest }

func milkInput(extra map[string]any) map[string]any {
	body := map[string]any{"stockTracking": "QUANTITY", "name": "Sữa tươi", "unit": "ml", "sellPrice": 0, "isSellable": false, "minStock": "3000"}
	for k, v := range extra {
		body[k] = v
	}
	return body
}

func (e *env) createProduct(p person, st httpapi.Store, body map[string]any) response {
	e.t.Helper()
	return e.do("POST", storePath(st, "/products"), p.token, body)
}

func (e *env) newProduct(p person, st httpapi.Store, body map[string]any) httpapi.Product {
	e.t.Helper()
	r := e.createProduct(p, st, body)
	r.want(http.StatusCreated, "")
	return decode[httpapi.Product](e.t, r)
}

func (e *env) products(p person, st httpapi.Store, query string) []string {
	e.t.Helper()
	r := e.do("GET", storePath(st, "/products"+query), p.token, nil)
	r.want(http.StatusOK, "")
	var names []string
	for _, pr := range decode[[]httpapi.Product](e.t, r) {
		names = append(names, pr.Name)
	}
	return names
}

// wantField fails unless r is a 422 validation error on field.
func wantField(t *testing.T, r response, field string) {
	t.Helper()
	r.want(http.StatusUnprocessableEntity, "VALIDATION")
	if !strings.Contains(r.Body.String(), `"field":"`+field+`"`) {
		t.Errorf("no error on %s: %s", field, r.Body)
	}
}

func TestProducts_UC09_CreateAndRead(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.milk_tea")

	r := e.do("GET", storePath(st, "/product-attributes"), boss.token, nil)
	r.want(http.StatusOK, "")
	if attrs := decode[[]httpapi.AttributeDefinition](t, r); len(attrs) != 1 || attrs[0].Key != "origin" || attrs[0].Options == nil {
		t.Errorf("product attributes = %+v", attrs)
	}

	p := e.newProduct(boss, st, milkInput(map[string]any{"sku": " ST01 ", "attributes": map[string]any{"origin": "Đà Lạt"}}))
	if p.Name != "Sữa tươi" || p.StockTracking != httpapi.StockTrackingQUANTITY || p.MinStock == nil || *p.MinStock != "3000" ||
		p.Sku == nil || *p.Sku != "ST01" || p.Attributes["origin"] != "Đà Lạt" || p.Status != httpapi.ProductStatusACTIVE || p.HasTransactions {
		t.Errorf("created = %+v", p)
	}
	// BR-34: a fraction round-trips exactly.
	half := e.newProduct(boss, st, milkInput(map[string]any{"name": "Đường", "unit": "kg", "minStock": "0.5"}))
	if half.MinStock == nil || *half.MinStock != "0.5" || e.scalar("SELECT min_stock FROM products WHERE id = $1", half.Id) != "500" {
		t.Errorf("BR-34: min stock %v", half.MinStock)
	}

	got := decode[httpapi.Product](t, e.do("GET", storePath(st, "/products/"+p.Id.String()), boss.token, nil))
	if got.Id != p.Id || got.Attributes["origin"] != "Đà Lạt" {
		t.Errorf("GET = %+v", got)
	}
	// A product of another store is not found through this one.
	other := e.newStore(boss, "fnb.bakery")
	e.do("GET", storePath(other, "/products/"+p.Id.String()), boss.token, nil).want(http.StatusNotFound, "PRODUCT_NOT_FOUND")
	if names := e.products(boss, other, ""); len(names) != 0 {
		t.Errorf("other store lists %v", names)
	}
}

func TestProducts_UC09_Validation(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.milk_tea")
	wantField(t, e.createProduct(boss, st, milkInput(map[string]any{"name": " ", "sellPrice": -1})), "sellPrice")
	wantField(t, e.createProduct(boss, st, milkInput(map[string]any{"minStock": "0.0005"})), "minStock")
	wantField(t, e.createProduct(boss, st, milkInput(map[string]any{"attributes": map[string]any{"colour": "x"}})), "attributes.colour")
	wantField(t, e.createProduct(boss, st, milkInput(map[string]any{"stockTracking": "BATCH"})), "stockTracking")
	other := e.newStore(boss, "fnb.bakery")
	otherCategory := decode[[]httpapi.Category](t, e.do("GET", storePath(other, "/categories"), boss.token, nil))[0]
	wantField(t, e.createProduct(boss, st, milkInput(map[string]any{"categoryId": otherCategory.Id})), "categoryId")
}

func TestProducts_UC09_BR07_StockTracking(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	bakery, bike, phoneShop := e.newStore(boss, "fnb.bakery"), e.newStore(boss, "serial.motorbike"), e.newStore(boss, "serial.phone")

	serial := map[string]any{"stockTracking": "SERIAL", "minStock": nil}
	e.createProduct(boss, bakery, milkInput(serial)).want(http.StatusUnprocessableEntity, "BR-07")
	e.createProduct(boss, bike, milkInput(nil)).want(http.StatusUnprocessableEntity, "BR-07")
	e.newProduct(boss, phoneShop, milkInput(map[string]any{"name": "iPhone 16", "unit": "chiếc", "stockTracking": "SERIAL", "minStock": nil}))
	e.newProduct(boss, bike, milkInput(map[string]any{"name": "Rửa xe", "unit": "lần", "stockTracking": "NONE", "minStock": nil}))

	p := e.newProduct(boss, bakery, milkInput(nil))
	e.do("PUT", storePath(bakery, "/products/"+p.Id.String()), boss.token, milkInput(map[string]any{"stockTracking": "NONE", "minStock": nil})).
		want(http.StatusConflict, "BR-07")
}

func TestProducts_UC09_Permissions(t *testing.T) {
	e := newEnv(t)
	boss, staff, manager := e.person(phone), e.person("0902222222"), e.person("0903333333")
	st := e.newStore(boss, "fnb.milk_tea")
	e.member(staff, boss.household, st.Id, "STAFF")
	e.member(manager, boss.household, st.Id, "MANAGER")

	e.createProduct(staff, st, milkInput(nil)).want(http.StatusForbidden, "FORBIDDEN")
	e.do("POST", storePath(st, "/categories"), staff.token, map[string]any{"name": "Bánh"}).want(http.StatusForbidden, "FORBIDDEN")
	p := e.newProduct(manager, st, milkInput(nil))
	if names := e.products(staff, st, ""); !slices.Equal(names, []string{"Sữa tươi"}) {
		t.Errorf("staff sees %v", names)
	}
	// Products carry no cost at all, so staff cannot see one (UC-09).
	if strings.Contains(strings.ToLower(e.do("GET", storePath(st, "/products/"+p.Id.String()), staff.token, nil).Body.String()), "cost") {
		t.Error("a product response mentions a cost")
	}
	e.do("DELETE", storePath(st, "/products/"+p.Id.String()), staff.token, nil).want(http.StatusForbidden, "FORBIDDEN")
	stranger := e.person("0904444444")
	e.do("GET", storePath(st, "/products"), stranger.token, nil).want(http.StatusForbidden, "FORBIDDEN")
}

func TestProducts_UC09_NamesAndSKU(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.milk_tea")
	tea := e.newProduct(boss, st, milkInput(map[string]any{"name": "Trà sữa", "sku": "TS01", "stockTracking": "NONE", "minStock": nil}))

	wantField(t, e.createProduct(boss, st, milkInput(map[string]any{"name": "TRÀ SỮA"})), "name")
	wantField(t, e.createProduct(boss, st, milkInput(map[string]any{"sku": "TS01"})), "sku")
	e.newProduct(boss, st, milkInput(map[string]any{"name": "Tra sua"})) // accents make a different name

	r := e.do("POST", storePath(st, "/products/"+tea.Id.String()+"/discontinue"), boss.token, nil)
	r.want(http.StatusOK, "")
	first := decode[httpapi.Product](t, r)
	e.clock.advance(time.Minute)
	// Discontinuing twice is not an error and changes nothing.
	r = e.do("POST", storePath(st, "/products/"+tea.Id.String()+"/discontinue"), boss.token, nil)
	r.want(http.StatusOK, "")
	if second := decode[httpapi.Product](t, r); !second.UpdatedAt.Equal(first.UpdatedAt) || second.Status != httpapi.ProductStatusDISCONTINUED {
		t.Errorf("second discontinue: %+v, first at %s", second, first.UpdatedAt)
	}
	again := e.newProduct(boss, st, milkInput(map[string]any{"name": "Trà sữa"}))
	// Q12: back on sale while another product on sale has the name.
	wantField(t, e.do("POST", storePath(st, "/products/"+tea.Id.String()+"/reactivate"), boss.token, nil), "name")
	e.do("POST", storePath(st, "/products/"+again.Id.String()+"/discontinue"), boss.token, nil).want(http.StatusOK, "")
	r = e.do("POST", storePath(st, "/products/"+tea.Id.String()+"/reactivate"), boss.token, nil)
	r.want(http.StatusOK, "")
	if decode[httpapi.Product](t, r).Status != httpapi.ProductStatusACTIVE {
		t.Errorf("reactivated = %s", r.Body)
	}
}

func TestProducts_UC09_SearchAndFilters(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.milk_tea")
	categories := decode[[]httpapi.Category](t, e.do("GET", storePath(st, "/categories"), boss.token, nil))
	tea := e.newProduct(boss, st, map[string]any{"stockTracking": "NONE", "name": "Trà sữa trân châu", "unit": "ly", "sellPrice": 25000,
		"isSellable": true, "categoryId": categories[0].Id})
	e.newProduct(boss, st, milkInput(map[string]any{"name": "Đá viên", "sku": "DA-01"}))
	e.newProduct(boss, st, map[string]any{"stockTracking": "NONE", "name": "Cà phê sữa đá", "unit": "ly", "sellPrice": 20000, "isSellable": true})

	for q, want := range map[string][]string{
		"tra sua":   {"Trà sữa trân châu"},
		"TRÀ SỮA":   {"Trà sữa trân châu"},
		"da":        {"Cà phê sữa đá", "Đá viên"},
		"da-0":      {"Đá viên"},
		"khong co":  nil,
		"sua":       {"Cà phê sữa đá", "Trà sữa trân châu"},
		"trân châu": {"Trà sữa trân châu"},
	} {
		if got := e.products(boss, st, "?q="+url.QueryEscape(q)); !slices.Equal(got, want) {
			t.Errorf("q=%q: %v, want %v", q, got, want)
		}
	}
	if got := e.products(boss, st, "?categoryId="+categories[0].Id.String()); !slices.Equal(got, []string{"Trà sữa trân châu"}) {
		t.Errorf("by category: %v", got)
	}
	if got := e.products(boss, st, "?uncategorised=true"); !slices.Equal(got, []string{"Cà phê sữa đá", "Đá viên"}) {
		t.Errorf("uncategorised: %v", got)
	}
	if got := e.products(boss, st, "?stockTracking=QUANTITY"); !slices.Equal(got, []string{"Đá viên"}) {
		t.Errorf("QUANTITY: %v", got)
	}
	// What the POS will list: products on sale that are sold directly.
	e.do("POST", storePath(st, "/products/"+tea.Id.String()+"/discontinue"), boss.token, nil).want(http.StatusOK, "")
	if got := e.products(boss, st, "?status=ACTIVE&sellable=true"); !slices.Equal(got, []string{"Cà phê sữa đá"}) {
		t.Errorf("UC-09: POS list after discontinuing = %v", got)
	}
	if got := e.products(boss, st, "?status=DISCONTINUED"); !slices.Equal(got, []string{"Trà sữa trân châu"}) {
		t.Errorf("discontinued: %v", got)
	}
	wantField(t, e.do("GET", storePath(st, "/products?status=GONE"), boss.token, nil), "status")
}

func TestProducts_UC09_BR26_PriceChangeIsAudited(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.milk_tea")
	body := map[string]any{"stockTracking": "NONE", "name": "Trà sữa", "unit": "ly", "sellPrice": 25000, "isSellable": true}
	p := e.newProduct(boss, st, body)
	path := storePath(st, "/products/"+p.Id.String())

	e.do("PUT", path, boss.token, body).want(http.StatusOK, "")
	body["name"] = "Trà sữa truyền thống"
	e.do("PUT", path, boss.token, body).want(http.StatusOK, "")
	if n := e.scalar("SELECT count(*) FROM audit_logs WHERE target_type = 'product'"); n != "0" {
		t.Errorf("edits without a price change wrote %s audit rows", n)
	}

	body["sellPrice"] = 28000
	r := e.do("PUT", path, boss.token, body)
	r.want(http.StatusOK, "")
	if got := decode[httpapi.Product](t, r); got.SellPrice != 28000 || got.Name != "Trà sữa truyền thống" {
		t.Errorf("updated = %+v", got)
	}
	got := e.scalar(`SELECT concat(action, ' ', before->>'sellPrice', '→', after->>'sellPrice', ' ', target_id = $1::uuid,
		' ', store_id = $2::uuid, ' ', actor_id = $3::uuid) FROM audit_logs WHERE target_type = 'product'`, p.Id, st.Id, boss.id)
	if got != "product.price_changed 25000→28000 t t t" {
		t.Errorf("BR-26: %s", got)
	}
}

func TestProducts_UC09_BR06_Delete(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.milk_tea")
	fresh, used := e.newProduct(boss, st, milkInput(nil)), e.newProduct(boss, st, milkInput(map[string]any{"name": "Trân châu"}))

	e.do("DELETE", storePath(st, "/products/"+fresh.Id.String()), boss.token, nil).want(http.StatusNoContent, "")
	e.do("GET", storePath(st, "/products/"+fresh.Id.String()), boss.token, nil).want(http.StatusNotFound, "PRODUCT_NOT_FOUND")

	// Inventory marks products when it records stock (M3 step 5); here the
	// flag is set directly.
	e.exec("UPDATE products SET has_transactions = true WHERE id = $1", used.Id)
	e.do("DELETE", storePath(st, "/products/"+used.Id.String()), boss.token, nil).want(http.StatusConflict, "BR-06")

	// Q9: the unit is locked once there are transactions.
	path := storePath(st, "/products/"+used.Id.String())
	wantField(t, e.do("PUT", path, boss.token, milkInput(map[string]any{"name": "Trân châu", "unit": "kg"})), "unit")
	e.do("PUT", path, boss.token, milkInput(map[string]any{"name": "Trân châu đen"})).want(http.StatusOK, "")
}

func TestCategories_UC09_Q14(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.milk_tea")
	list := func() []httpapi.Category {
		r := e.do("GET", storePath(st, "/categories"), boss.token, nil)
		r.want(http.StatusOK, "")
		return decode[[]httpapi.Category](t, r)
	}
	names := func(cs []httpapi.Category) []string {
		var out []string
		for _, c := range cs {
			out = append(out, c.Name)
		}
		return out
	}
	if got := names(list()); !slices.Equal(got, []string{"Trà sữa", "Cà phê", "Topping", "Nguyên liệu"}) {
		t.Fatalf("seeded = %v", got)
	}

	r := e.do("POST", storePath(st, "/categories"), boss.token, map[string]any{"name": " Bánh ngọt "})
	r.want(http.StatusCreated, "")
	cake := decode[httpapi.Category](t, r)
	if cake.Name != "Bánh ngọt" || cake.SortOrder != 4 {
		t.Errorf("created = %+v", cake)
	}
	wantField(t, e.do("POST", storePath(st, "/categories"), boss.token, map[string]any{"name": "TOPPING"}), "name")
	wantField(t, e.do("POST", storePath(st, "/categories"), boss.token, map[string]any{"name": ""}), "name")

	r = e.do("PATCH", storePath(st, "/categories/"+cake.Id.String()), boss.token, map[string]any{"name": "Bánh"})
	r.want(http.StatusOK, "")
	if decode[httpapi.Category](t, r).Name != "Bánh" {
		t.Errorf("renamed = %s", r.Body)
	}
	wantField(t, e.do("PATCH", storePath(st, "/categories/"+cake.Id.String()), boss.token, map[string]any{"name": "cà phê"}), "name")
	e.do("PATCH", storePath(st, "/categories/"+uuid.NewString()), boss.token, map[string]any{"name": "X"}).
		want(http.StatusNotFound, "CATEGORY_NOT_FOUND")

	cs := list()
	ids := []uuid.UUID{cs[4].Id, cs[3].Id, cs[2].Id, cs[1].Id, cs[0].Id}
	wantField(t, e.do("PUT", storePath(st, "/categories/order"), boss.token, map[string]any{"ids": ids[:4]}), "ids")
	wantField(t, e.do("PUT", storePath(st, "/categories/order"), boss.token, map[string]any{"ids": append(ids[:4:4], ids[0])}), "ids")
	r = e.do("PUT", storePath(st, "/categories/order"), boss.token, map[string]any{"ids": ids})
	r.want(http.StatusOK, "")
	if got := names(decode[[]httpapi.Category](t, r)); !slices.Equal(got, []string{"Bánh", "Nguyên liệu", "Topping", "Cà phê", "Trà sữa"}) {
		t.Errorf("reordered = %v", got)
	}

	p := e.newProduct(boss, st, milkInput(map[string]any{"categoryId": cake.Id}))
	e.do("DELETE", storePath(st, "/categories/"+cake.Id.String()), boss.token, nil).want(http.StatusNoContent, "")
	got := decode[httpapi.Product](t, e.do("GET", storePath(st, "/products/"+p.Id.String()), boss.token, nil))
	if got.CategoryId != nil {
		t.Errorf("Q14: product still in deleted category %v", got.CategoryId)
	}
	e.do("DELETE", storePath(st, "/categories/"+cake.Id.String()), boss.token, nil).want(http.StatusNotFound, "CATEGORY_NOT_FOUND")
}

func TestProducts_SuspendedStoreIsReadOnly(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.milk_tea")
	p := e.newProduct(boss, st, milkInput(nil))
	e.do("POST", storePath(st, "/suspend"), boss.token, nil).want(http.StatusOK, "")

	e.createProduct(boss, st, milkInput(map[string]any{"name": "Trân châu"})).want(http.StatusConflict, "STORE_SUSPENDED")
	e.do("POST", storePath(st, "/products/"+p.Id.String()+"/discontinue"), boss.token, nil).want(http.StatusConflict, "STORE_SUSPENDED")
	e.do("DELETE", storePath(st, "/products/"+p.Id.String()), boss.token, nil).want(http.StatusConflict, "STORE_SUSPENDED")
	e.do("POST", storePath(st, "/categories"), boss.token, map[string]any{"name": "Bánh"}).want(http.StatusConflict, "STORE_SUSPENDED")
	if names := e.products(boss, st, ""); !slices.Equal(names, []string{"Sữa tươi"}) {
		t.Errorf("reading a suspended store: %v", names)
	}
}

// TestProducts_SortedWithoutAccents: lists sort by the name without
// accents (backend-go.md §7), so "Đường" sits with the d's rather than
// after "Z" as in byte order; names differing only in accents keep a
// fixed order.
func TestProducts_SortedWithoutAccents(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.milk_tea")
	for _, name := range []string{"Sữa tươi", "Đường", "Ống hút", "Dầu ăn", "Duong"} {
		e.newProduct(boss, st, milkInput(map[string]any{"name": name}))
	}
	want := []string{"Dầu ăn", "Duong", "Đường", "Ống hút", "Sữa tươi"}
	if got := e.products(boss, st, ""); !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}
