package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/identity/domain"
	"familyshop-hub/internal/platform/auth"
	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/platform/httpserver"
	setupapp "familyshop-hub/internal/setup/app"
	setupdomain "familyshop-hub/internal/setup/domain"
	"familyshop-hub/internal/setup/storetypes"
)

func decodeStore(t *testing.T, r response) httpapi.Store {
	t.Helper()
	var s httpapi.Store
	if err := json.Unmarshal(r.Body.Bytes(), &s); err != nil {
		t.Fatalf("decode %s: %v", r.Body, err)
	}
	return s
}

// entity creates a business entity through the API and returns its id.
func (e *env) entity(p person) string {
	e.t.Helper()
	return e.createEntity(p, map[string]any{"legalName": "HKD", "ownerName": "Chủ"}).Id.String()
}

func (e *env) createStore(p person, typeCode, entity string, extra map[string]any) response {
	e.t.Helper()
	body := map[string]any{"storeTypeCode": typeCode, "businessEntityId": entity, "name": "Cửa hàng " + typeCode, "color": "blue"}
	for k, v := range extra {
		body[k] = v
	}
	return e.do("POST", "/households/"+p.household+"/stores", p.token, body)
}

func (e *env) newStore(p person, typeCode string) httpapi.Store {
	e.t.Helper()
	r := e.createStore(p, typeCode, e.entity(p), nil)
	r.want(http.StatusCreated, "")
	return decodeStore(e.t, r)
}

// member gives p a role at a store directly in the database.
func (e *env) member(p person, household string, store uuid.UUID, role string) {
	e.t.Helper()
	e.exec("INSERT INTO memberships (id, household_id, user_id, store_id, role, created_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, now())",
		household, p.id, store, role)
}

func TestStoreTypes_UC06(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	r := e.do("GET", "/store-types", boss.token, nil)
	r.want(http.StatusOK, "")
	var types []httpapi.StoreType
	if err := json.Unmarshal(r.Body.Bytes(), &types); err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, st := range types {
		codes = append(codes, st.Code)
		if st.Icon == "" || st.Description == "" || len(st.Capabilities) == 0 {
			t.Errorf("%s is missing details: %+v", st.Code, st)
		}
		for _, c := range st.Capabilities {
			if c.Name == "" || c.Description == "" {
				t.Errorf("%s: capability %s has no everyday name", st.Code, c.Code)
			}
		}
	}
	if !slices.Equal(codes, []string{"fnb.bakery", "fnb.milk_tea", "fnb.restaurant", "serial.motorbike", "serial.phone"}) {
		t.Errorf("types = %v", codes)
	}
}

func TestCreateStore_UC06(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	r := e.createStore(boss, "fnb.milk_tea", e.entity(boss), map[string]any{"address": "1 Lê Lợi", "phone": "+84 901 234 567", "color": "pink"})
	r.want(http.StatusCreated, "")
	st := decodeStore(t, r)
	if st.StoreType.Code != "fnb.milk_tea" || st.StoreType.Version != 1 || !st.AllowNegativeStock || st.Status != httpapi.StoreStatusACTIVE ||
		st.Color != httpapi.Pink || st.Phone == nil || *st.Phone != "0901234567" || st.StaffDiscountCapPercent != 0 ||
		st.CostingMethod != httpapi.WEIGHTEDAVERAGE || st.HasTransactions || st.Role != httpapi.OWNER {
		t.Errorf("store = %+v", st)
	}
	if !slices.Contains(st.Capabilities, "fnb.recipe") || slices.Contains(st.Capabilities, "inv.serial") {
		t.Errorf("capabilities = %v", st.Capabilities)
	}
	// The order is stored, not left to the order rows happen to come back in.
	if got := e.scalar("SELECT string_agg(sort_order || ':' || name, ',' ORDER BY sort_order) FROM categories WHERE store_id = $1::uuid", st.Id); got != "0:Trà sữa,1:Cà phê,2:Topping,3:Nguyên liệu" {
		t.Errorf("UC-06: sample categories = %q", got)
	}
	if got := e.scalar("SELECT concat(action, ' ', store_id = $1::uuid, ' ', after->>'name') FROM audit_logs WHERE target_type = 'store'", st.Id); got != "store.created t Cửa hàng fnb.milk_tea" {
		t.Errorf("BR-26: %s", got)
	}
	// GET returns the same store with its capabilities (UC-06).
	got := decodeStore(t, e.do("GET", "/stores/"+st.Id.String(), boss.token, nil))
	if got.Id != st.Id || !slices.Equal(got.Capabilities, st.Capabilities) || got.Role != httpapi.OWNER {
		t.Errorf("GET = %+v", got)
	}

	phoneStore := e.newStore(boss, "serial.phone")
	if phoneStore.AllowNegativeStock {
		t.Error("BR-13: serial.phone must block selling without stock by default")
	}
}

func TestCreateStore_Validation(t *testing.T) {
	e := newEnv(t)
	boss, other := e.person(phone), e.person("0902222222")
	ent := e.entity(boss)
	e.createStore(boss, "retail.grocery", ent, nil).want(http.StatusUnprocessableEntity, "STORE_TYPE_UNAVAILABLE")
	e.createStore(boss, "fnb.milk_tea", e.entity(other), nil).want(http.StatusUnprocessableEntity, "VALIDATION") // BR-03
	e.createStore(boss, "fnb.milk_tea", uuid.NewString(), nil).want(http.StatusUnprocessableEntity, "VALIDATION")
	r := e.createStore(boss, "fnb.milk_tea", ent, map[string]any{"name": " ", "phone": "123", "color": "black"})
	if r.Code != http.StatusBadRequest && r.Code != http.StatusUnprocessableEntity {
		t.Errorf("bad input: %d %s", r.Code, r.Body)
	}
	r = e.createStore(boss, "fnb.milk_tea", ent, map[string]any{"name": " ", "phone": "123"})
	r.want(http.StatusUnprocessableEntity, "VALIDATION")
	for _, f := range []string{"name", "phone"} {
		if !strings.Contains(r.Body.String(), `"field":"`+f+`"`) {
			t.Errorf("no error for %s: %s", f, r.Body)
		}
	}
	if n := e.scalar("SELECT count(*) FROM stores"); n != "0" {
		t.Errorf("%s stores created", n)
	}
}

func TestCreateStore_BR27_Limit(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	ent := e.entity(boss)
	var first string
	for i := range 5 {
		r := e.createStore(boss, "fnb.bakery", ent, map[string]any{"name": fmt.Sprintf("CH %d", i)})
		r.want(http.StatusCreated, "")
		if i == 0 {
			first = decodeStore(t, r).Id.String()
		}
	}
	e.createStore(boss, "fnb.bakery", ent, nil).want(http.StatusConflict, "BR-27")
	// A closed store does not count (UC-06 example: 4 open + 1 closed).
	e.do("POST", "/stores/"+first+"/close", boss.token, map[string]any{"confirmName": "CH 0"}).want(http.StatusOK, "")
	e.createStore(boss, "fnb.bakery", ent, nil).want(http.StatusCreated, "")
	e.createStore(boss, "fnb.bakery", ent, nil).want(http.StatusConflict, "BR-27")
}

func TestCreateStore_BR27_ParallelForLastSeat(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	ent := e.entity(boss)
	e.exec("UPDATE households SET max_stores = 1")
	created := 0
	for _, r := range parallel(6, func(int) response { return e.createStore(boss, "fnb.bakery", ent, nil) }) {
		if r.Code == http.StatusCreated {
			created++
		} else if r.Code != http.StatusConflict {
			t.Errorf("status %d: %s", r.Code, r.Body)
		}
	}
	if created != 1 || e.scalar("SELECT count(*) FROM stores") != "1" {
		t.Errorf("%d stores created for one seat", created)
	}
}

type failingSeeder struct{}

var errSeed = errors.New("seed failed")

func (failingSeeder) SeedCategories(context.Context, uuid.UUID, uuid.UUID, []string) error {
	return errSeed
}

func (failingSeeder) SeedOptionGroups(context.Context, uuid.UUID, uuid.UUID, []setupdomain.OptionGroupSeed) (bool, error) {
	return false, errSeed
}

func TestCreateStore_UC06_SeedFailureRollsBack(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	ent := e.entity(boss)
	logger := slog.New(slog.DiscardHandler)
	a, err := newAPI(context.Background(), e.d.App, logger, deps{
		clock: e.clock, hasher: testHasher(), types: testTypes(t), cookies: auth.Cookies{Secure: true, TTL: domain.SessionTTL},
		seeder: func(pgx.Tx) setupapp.CatalogSeeder { return failingSeeder{} },
	})
	if err != nil {
		t.Fatal(err)
	}
	e.engine = httpserver.NewEngine(logger, a.routes)
	e.createStore(boss, "fnb.milk_tea", ent, nil).want(http.StatusInternalServerError, "")
	if got := e.scalar("SELECT concat((SELECT count(*) FROM stores), (SELECT count(*) FROM categories), (SELECT count(*) FROM audit_logs WHERE target_type = 'store'))"); got != "000" {
		t.Errorf("stores, categories, audit after a failed seed = %s", got)
	}
}

func TestStores_Access_BR02_UC07(t *testing.T) {
	e := newEnv(t)
	boss, staff, outsider := e.person(phone), e.person("0902222222"), e.person("0903333333")
	a, c := e.newStore(boss, "fnb.milk_tea"), e.newStore(boss, "fnb.bakery")
	e.member(staff, boss.household, a.Id, "STAFF")
	get := func(p person, s httpapi.Store) response { return e.do("GET", "/stores/"+s.Id.String(), p.token, nil) }

	if r := get(staff, a); r.Code != http.StatusOK || decodeStore(t, r).Role != httpapi.STAFF {
		t.Errorf("staff at A: %d %s", r.Code, r.Body)
	}
	get(staff, c).want(http.StatusForbidden, "FORBIDDEN") // UC-07: staff of A opening C
	get(outsider, a).want(http.StatusForbidden, "FORBIDDEN")
	e.do("GET", "/stores/"+uuid.NewString(), boss.token, nil).want(http.StatusForbidden, "FORBIDDEN")
	e.do("GET", "/stores/not-a-uuid", boss.token, nil).want(http.StatusForbidden, "FORBIDDEN")

	// UC-04, with a real store: revoked access ends at the next request.
	e.exec("UPDATE memberships SET status = 'REVOKED', revoked_at = now(), revoked_by = $1 WHERE user_id = $1 AND store_id IS NOT NULL", staff.id)
	get(staff, a).want(http.StatusForbidden, "FORBIDDEN")
}

func TestUpdateStore_UC08(t *testing.T) {
	e := newEnv(t)
	boss, manager := e.person(phone), e.person("0902222222")
	st := e.newStore(boss, "serial.phone")
	path := "/stores/" + st.Id.String()
	e.member(manager, boss.household, st.Id, "MANAGER")

	r := e.do("PATCH", path, boss.token, map[string]any{"name": "Điện thoại Q3", "color": "green", "staffDiscountCapPercent": 10, "allowNegativeStock": true})
	r.want(http.StatusOK, "")
	got := decodeStore(t, r)
	if got.Name != "Điện thoại Q3" || got.Color != httpapi.Green || got.StaffDiscountCapPercent != 10 || !got.AllowNegativeStock || got.Address != "" {
		t.Errorf("after update: %+v", got)
	}
	if got := e.scalar(`SELECT concat(before->>'staffDiscountCapPercent', '>', after->>'staffDiscountCapPercent', ' ', before->>'name', '>', after->>'name')
		FROM audit_logs WHERE action = 'store.updated'`); got != "0>10 Cửa hàng serial.phone>Điện thoại Q3" {
		t.Errorf("BR-26: %s", got)
	}
	// Removing the phone, keeping the rest.
	e.do("PATCH", path, boss.token, map[string]any{"phone": "0901234567"}).want(http.StatusOK, "")
	if got := decodeStore(t, e.do("PATCH", path, boss.token, map[string]any{"phone": ""})); got.Phone != nil || got.Name != "Điện thoại Q3" {
		t.Errorf("phone not removed: %+v", got)
	}
	e.do("PATCH", path, boss.token, map[string]any{"staffDiscountCapPercent": 101}).want(http.StatusUnprocessableEntity, "VALIDATION")
	e.do("PATCH", path, manager.token, map[string]any{"name": "x"}).want(http.StatusForbidden, "FORBIDDEN")
	if n := e.scalar("SELECT count(*) FROM audit_logs WHERE action = 'store.updated'"); n != "3" {
		t.Errorf("%s update entries, want 3", n)
	}
	e.do("PATCH", path, boss.token, map[string]any{"name": "Điện thoại Q3"}).want(http.StatusOK, "") // no change, no entry
	if n := e.scalar("SELECT count(*) FROM audit_logs WHERE action = 'store.updated'"); n != "3" {
		t.Errorf("an unchanged save was audited (%s entries)", n)
	}
}

func TestUpdateStore_BR04_EntityLockedAfterTransactions(t *testing.T) {
	e := newEnv(t)
	boss, other := e.person(phone), e.person("0902222222")
	st := e.newStore(boss, "fnb.bakery")
	path := "/stores/" + st.Id.String()
	second := e.entity(boss)
	e.do("PATCH", path, boss.token, map[string]any{"businessEntityId": e.entity(other)}).want(http.StatusUnprocessableEntity, "VALIDATION")
	e.do("PATCH", path, boss.token, map[string]any{"businessEntityId": second}).want(http.StatusOK, "")

	e.exec("UPDATE stores SET has_transactions = true")
	e.do("PATCH", path, boss.token, map[string]any{"businessEntityId": e.entity(boss)}).want(http.StatusConflict, "BR-04")
	if got := e.scalar("SELECT business_entity_id FROM stores"); got != second {
		t.Errorf("entity = %s, want %s", got, second)
	}
	e.do("PATCH", path, boss.token, map[string]any{"name": "Vẫn sửa được"}).want(http.StatusOK, "")
}

func TestStoreLifecycle_UC08_BR05(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	st := e.newStore(boss, "fnb.milk_tea")
	path := "/stores/" + st.Id.String()
	e.member(staff, boss.household, st.Id, "STAFF")
	status := func() string { return e.scalar("SELECT status FROM stores") }

	e.do("POST", path+"/resume", boss.token, nil).want(http.StatusConflict, "STORE_NOT_SUSPENDED")
	e.do("POST", path+"/suspend", staff.token, nil).want(http.StatusForbidden, "FORBIDDEN")
	e.do("POST", path+"/suspend", boss.token, nil).want(http.StatusOK, "")
	// Suspended: read-only for everyone, owner included.
	e.do("GET", path, staff.token, nil).want(http.StatusOK, "")
	e.do("PATCH", path, boss.token, map[string]any{"name": "x"}).want(http.StatusConflict, "STORE_SUSPENDED")
	e.do("POST", path+"/resume", boss.token, nil).want(http.StatusOK, "")
	if status() != "ACTIVE" {
		t.Fatal("not resumed")
	}

	e.do("POST", path+"/close", boss.token, map[string]any{"confirmName": "sai tên"}).want(http.StatusUnprocessableEntity, "VALIDATION")
	if status() != "ACTIVE" {
		t.Fatal("closed with a wrong name")
	}
	r := e.do("POST", path+"/close", boss.token, map[string]any{"confirmName": "Cửa hàng fnb.milk_tea"})
	r.want(http.StatusOK, "")
	if decodeStore(t, r).Status != httpapi.StoreStatusCLOSED || e.scalar("SELECT closed_at IS NOT NULL FROM stores") != "true" {
		t.Errorf("after close: %s", r.Body)
	}
	e.do("POST", path+"/resume", boss.token, nil).want(http.StatusConflict, "BR-05")
	e.do("POST", path+"/suspend", boss.token, nil).want(http.StatusConflict, "BR-05")
	e.do("PATCH", path, boss.token, map[string]any{"name": "x"}).want(http.StatusConflict, "BR-05")
	e.do("GET", path, staff.token, nil).want(http.StatusOK, "") // still readable
	if got := e.scalar("SELECT string_agg(action, ',' ORDER BY id) FROM audit_logs WHERE target_type = 'store'"); got != "store.created,store.suspended,store.resumed,store.closed" {
		t.Errorf("BR-26: %s", got)
	}
}

func TestStores_SuspendedHousehold(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	ent := e.entity(boss)
	e.exec("UPDATE households SET status = 'SUSPENDED'")
	e.createStore(boss, "fnb.bakery", ent, nil).want(http.StatusForbidden, "HOUSEHOLD_SUSPENDED")
}

func TestStores_ManagersCannotCreate(t *testing.T) {
	e := newEnv(t)
	boss, manager := e.person(phone), e.person("0902222222")
	st := e.newStore(boss, "fnb.bakery")
	e.member(manager, boss.household, st.Id, "MANAGER")
	e.do("POST", "/households/"+boss.household+"/stores", manager.token,
		map[string]any{"storeTypeCode": "fnb.bakery", "businessEntityId": st.BusinessEntityId, "name": "x", "color": "red"}).
		want(http.StatusForbidden, "FORBIDDEN")
}

// The tests below close gaps found by mutation testing of step 5.

// TestStore_BR03_KeepsItsPinnedVersion releases a v2 of a type after a store
// was created: the store keeps v1 and v1's capabilities.
func TestStore_BR03_KeepsItsPinnedVersion(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.bakery")

	v1, err := fs.ReadFile(storetypes.Files, "fnb.bakery/v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var v2 map[string]any
	if err := json.Unmarshal(v1, &v2); err != nil {
		t.Fatal(err)
	}
	v2["version"], v2["name"] = 2, "Tiệm bánh v2"
	v2["capabilities"] = append(v2["capabilities"].([]any), "fnb.table")
	v2Data, err := json.Marshal(v2)
	if err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{"fnb.bakery/v1.json": {Data: v1}, "fnb.bakery/v2.json": {Data: v2Data}}
	types, err := storetypes.Load(files)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.DiscardHandler)
	a, err := newAPI(context.Background(), e.d.App, logger, deps{
		clock: e.clock, hasher: testHasher(), types: types, cookies: auth.Cookies{Secure: true, TTL: domain.SessionTTL},
	})
	if err != nil {
		t.Fatal(err)
	}
	e.engine = httpserver.NewEngine(logger, a.routes)

	got := decodeStore(t, e.do("GET", "/stores/"+st.Id.String(), boss.token, nil))
	if got.StoreType.Version != 1 || got.StoreType.Name != "Tiệm bánh" || slices.Contains(got.Capabilities, "fnb.table") {
		t.Errorf("old store after v2: %+v", got)
	}
	created := decodeStore(t, e.createStore(boss, "fnb.bakery", e.entity(boss), nil))
	if created.StoreType.Version != 2 || !slices.Contains(created.Capabilities, "fnb.table") {
		t.Errorf("new store: %+v", created)
	}
}

func TestStores_OwnerWhoIsAlsoStaffActsAsOwner(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.bakery")
	e.member(boss, boss.household, st.Id, "STAFF")
	if got := decodeStore(t, e.do("GET", "/stores/"+st.Id.String(), boss.token, nil)); got.Role != httpapi.OWNER {
		t.Errorf("role = %s, want the highest role", got.Role)
	}
	e.do("PATCH", "/stores/"+st.Id.String(), boss.token, map[string]any{"name": "Vẫn là chủ"}).want(http.StatusOK, "")
}

// TestUpdateStore_ParallelEditsKeepBoth: two owners change different settings
// at once; neither change may be lost.
func TestUpdateStore_ParallelEditsKeepBoth(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.bakery")
	path := "/stores/" + st.Id.String()
	for round := range 10 {
		name, cap := fmt.Sprintf("Tên %d", round), round+1
		parallel(2, func(i int) response {
			if i == 0 {
				return e.do("PATCH", path, boss.token, map[string]any{"name": name})
			}
			return e.do("PATCH", path, boss.token, map[string]any{"staffDiscountCapPercent": cap})
		})
		if got := e.scalar("SELECT concat(name, '|', staff_discount_cap_percent) FROM stores"); got != fmt.Sprintf("%s|%d", name, cap) {
			t.Fatalf("round %d: %s, a change was lost", round, got)
		}
	}
}
