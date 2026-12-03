package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/identity/app"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/httpapi"
)

// fakeStores stands in for setup's store directory.
type fakeStores struct {
	mu     sync.Mutex
	stores map[uuid.UUID]app.Store
}

func (f *fakeStores) Store(_ context.Context, _, storeID uuid.UUID) (app.Store, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.stores[storeID]
	if !ok {
		return app.Store{}, app.ErrNotFound
	}
	return s, nil
}

// addStore creates a real store, with its business entity, in household h,
// and makes the fake directory know it. The foreign keys from M2 refuse
// roles in stores that do not exist.
func (e *env) addStore(household, name string, closed bool) uuid.UUID {
	e.t.Helper()
	entity, store := kernel.NewID(), kernel.NewID()
	e.exec(`INSERT INTO business_entities (id, household_id, legal_name, owner_name, created_at, updated_at)
		VALUES ($1, $2, 'HKD', 'Chủ', now(), now())`, entity, household)
	status, closedAt := "ACTIVE", "NULL"
	if closed {
		status, closedAt = "CLOSED", "now()"
	}
	e.exec(`INSERT INTO stores (id, household_id, business_entity_id, name, color, store_type_code, store_type_version,
		allow_negative_stock, status, closed_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'blue', 'fnb.milk_tea', 1, true, $5, `+closedAt+`, now(), now())`,
		store, household, entity, name, status)
	if e.stores != nil {
		e.stores.mu.Lock()
		defer e.stores.mu.Unlock()
		if e.stores.stores == nil {
			e.stores.stores = map[uuid.UUID]app.Store{}
		}
		e.stores.stores[store] = app.Store{Name: name, Closed: closed}
	}
	return store
}

// person is a registered user.
type person struct {
	token, id, household string
}

func (e *env) person(phone string) person {
	e.t.Helper()
	token := e.register(phone)
	id := e.scalar("SELECT id FROM users WHERE phone = $1", phone)
	return person{token, id, e.scalar("SELECT household_id FROM memberships WHERE user_id = $1 AND role = 'OWNER'", id)}
}

func (e *env) invite(by person, household string, body map[string]any) response {
	e.t.Helper()
	return e.do("POST", "/households/"+household+"/invitations", by.token, body)
}

func (e *env) inviteCode(by person, household string, body map[string]any) string {
	e.t.Helper()
	r := e.invite(by, household, body)
	r.want(http.StatusCreated, "")
	var inv httpapi.CreatedInvitation
	if err := json.Unmarshal(r.Body.Bytes(), &inv); err != nil {
		e.t.Fatal(err)
	}
	return inv.Code
}

func (e *env) accept(p person, code string) response {
	e.t.Helper()
	return e.do("POST", "/invitations/accept", p.token, map[string]string{"code": code})
}

func (e *env) members(by person, household string) []httpapi.Member {
	e.t.Helper()
	r := e.do("GET", "/households/"+household+"/members", by.token, nil)
	r.want(http.StatusOK, "")
	var out []httpapi.Member
	if err := json.Unmarshal(r.Body.Bytes(), &out); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func owner() map[string]any { return map[string]any{"role": "OWNER"} }

func staffAt(store uuid.UUID) map[string]any {
	return map[string]any{"role": "STAFF", "storeId": store}
}

// roleIn stands for "a request to store A" until store routes exist in
// M2: it asks the same resolver the middleware uses.
func (e *env) roleIn(p person, household string) string {
	e.t.Helper()
	scope, err := e.api.identity.ResolveHousehold(context.Background(), uuid.MustParse(p.id), uuid.MustParse(household))
	if err != nil {
		return "none"
	}
	return scope.Role.String()
}

func TestInvitation_UC03_StaffJoinsStore(t *testing.T) {
	e := newEnv(t)
	boss, guest := e.person(phone), e.person("0902222222")
	storeA := e.addStore(boss.household, "Cửa hàng A", false)

	code := e.inviteCode(boss, boss.household, staffAt(storeA))
	if len(code) != 43 || e.scalar("SELECT count(*) FROM invitations WHERE code_hash = sha256($1::text::bytea)", code) != "1" {
		t.Errorf("code %q is not stored as its hash", code)
	}
	r := e.accept(guest, code)
	r.want(http.StatusOK, "")
	if !strings.Contains(r.Body.String(), boss.household) {
		t.Errorf("accept = %s", r.Body)
	}

	var me httpapi.Me
	_ = json.Unmarshal(e.do("GET", "/me", guest.token, nil).Body.Bytes(), &me)
	var found bool
	for _, h := range me.Households {
		for _, m := range h.Memberships {
			found = found || (h.Id.String() == boss.household && m.Role == httpapi.STAFF && m.StoreId != nil && *m.StoreId == storeA)
		}
	}
	if !found {
		t.Errorf("guest does not see STAFF at A: %+v", me)
	}
	if got := e.scalar(`SELECT string_agg(action || ':' || (actor_id = $1)::text, ',' ORDER BY occurred_at, action)
		FROM audit_logs WHERE household_id = $2 AND action <> 'household.created'`, guest.id, boss.household); got != "invitation.created:false,membership.created:true" {
		t.Errorf("BR-26: %s", got)
	}
	if n := e.scalar("SELECT count(*) FROM audit_logs WHERE before::text LIKE $1 OR after::text LIKE $1", "%"+code+"%"); n != "0" {
		t.Error("the invitation code is in the audit log")
	}
}

func TestInvitation_UC03_SingleUse(t *testing.T) {
	e := newEnv(t)
	boss, a, b := e.person(phone), e.person("0902222222"), e.person("0903333333")
	code := e.inviteCode(boss, boss.household, owner())
	e.accept(a, code).want(http.StatusOK, "")
	e.accept(b, code).want(http.StatusConflict, "INVITATION_USED")
	e.do("POST", "/invitations/lookup", "", map[string]string{"code": code}).want(http.StatusConflict, "INVITATION_USED")
	if e.roleIn(b, boss.household) != "none" {
		t.Error("the second person joined")
	}
}

func TestInvitation_UC03_ParallelAccept(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	code := e.inviteCode(boss, boss.household, owner())
	var guests []person
	for i := range 6 {
		guests = append(guests, e.person(fmt.Sprintf("091000000%d", i)))
	}
	ok := 0
	for _, r := range parallel(len(guests), func(i int) response { return e.accept(guests[i], code) }) {
		if r.Code == http.StatusOK {
			ok++
		}
	}
	if n := e.scalar("SELECT count(*) FROM memberships WHERE household_id = $1", boss.household); ok != 1 || n != "2" {
		t.Errorf("accepted %d times, %s memberships", ok, n)
	}
}

func TestInvitation_UC03_ExpiredOrRevoked(t *testing.T) {
	e := newEnv(t)
	boss, guest := e.person(phone), e.person("0902222222")

	expired := e.inviteCode(boss, boss.household, owner())
	e.clock.advance(7 * 24 * time.Hour)
	e.accept(guest, expired).want(http.StatusConflict, "INVITATION_EXPIRED")

	revoked := e.inviteCode(boss, boss.household, owner())
	id := e.scalar("SELECT id FROM invitations WHERE code_hash = sha256($1::text::bytea)", revoked)
	e.do("DELETE", "/households/"+boss.household+"/invitations/"+id, boss.token, nil).want(http.StatusNoContent, "")
	e.accept(guest, revoked).want(http.StatusConflict, "INVITATION_REVOKED")
	e.do("DELETE", "/households/"+boss.household+"/invitations/"+id, boss.token, nil).want(http.StatusConflict, "INVITATION_REVOKED")
	if got := e.scalar("SELECT count(*) FROM audit_logs WHERE action = 'invitation.revoked'"); got != "1" {
		t.Errorf("BR-26: %s revocations logged", got)
	}
	for _, bad := range []string{"", "x", strings.Repeat("a", 43), expired + "x"} {
		e.accept(guest, bad).want(http.StatusNotFound, "INVITATION_NOT_FOUND")
	}
	if e.roleIn(guest, boss.household) != "none" {
		t.Error("guest joined")
	}
}

func TestInvitation_UC03_AlreadyMember(t *testing.T) {
	e := newEnv(t)
	boss, guest := e.person(phone), e.person("0902222222")
	storeA := e.addStore(boss.household, "A", false)
	e.accept(boss, e.inviteCode(boss, boss.household, owner())).want(http.StatusConflict, "ALREADY_MEMBER")
	e.accept(boss, e.inviteCode(boss, boss.household, staffAt(storeA))).want(http.StatusConflict, "ALREADY_MEMBER")

	e.accept(guest, e.inviteCode(boss, boss.household, staffAt(storeA))).want(http.StatusOK, "")
	code := e.inviteCode(boss, boss.household, staffAt(storeA))
	e.accept(guest, code).want(http.StatusConflict, "ALREADY_MEMBER")
	e.accept(guest, e.inviteCode(boss, boss.household, map[string]any{"role": "MANAGER", "storeId": storeA})).
		want(http.StatusConflict, "HAS_ROLE_AT_STORE")
	// A refused acceptance leaves the invitation usable by someone else.
	e.accept(e.person("0903333333"), code).want(http.StatusOK, "")
	// Becoming an owner keeps the store role.
	e.accept(guest, e.inviteCode(boss, boss.household, owner())).want(http.StatusOK, "")
	if e.roleIn(guest, boss.household) != "OWNER" || e.scalar("SELECT count(*) FROM memberships WHERE user_id = $1", guest.id) != "3" {
		t.Error("guest did not become owner while keeping the store role")
	}
}

func TestInvitation_UC03_Stores(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	closed := e.addStore(boss.household, "Đã đóng", true)
	open := e.addStore(boss.household, "Đang mở", false)
	e.invite(boss, boss.household, staffAt(closed)).want(http.StatusConflict, "STORE_CLOSED")
	e.invite(boss, boss.household, staffAt(kernel.NewID())).want(http.StatusUnprocessableEntity, "STORE_NOT_FOUND")
	e.invite(boss, boss.household, map[string]any{"role": "STAFF"}).want(http.StatusUnprocessableEntity, "VALIDATION")
	e.invite(boss, boss.household, map[string]any{"role": "OWNER", "storeId": open}).want(http.StatusUnprocessableEntity, "VALIDATION")
	e.invite(boss, boss.household, map[string]any{"role": "ADMIN"}).want(http.StatusUnprocessableEntity, "VALIDATION")

	code := e.inviteCode(boss, boss.household, staffAt(open))
	lookup := e.do("POST", "/invitations/lookup", "", map[string]string{"code": code})
	lookup.want(http.StatusOK, "")
	if b := lookup.Body.String(); !strings.Contains(b, `"storeName":"Đang mở"`) || !strings.Contains(b, `"householdName":"Hộ A"`) ||
		!strings.Contains(b, `"role":"STAFF"`) || strings.Contains(b, phone) || strings.Contains(b, "Nguyễn") {
		t.Errorf("preview = %s", b)
	}
	// The store closes before the invitation is used.
	e.stores.mu.Lock()
	e.stores.stores[open] = app.Store{Name: "Đang mở", Closed: true}
	e.stores.mu.Unlock()
	e.accept(e.person("0902222222"), code).want(http.StatusConflict, "STORE_CLOSED")
}

func TestInvitation_M1_StoreRolesWaitForM2(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	e.stores = nil // newAPI then wires noStores, as in production until M2
	e.build(slog.New(slog.DiscardHandler), testHasher(), e.sender)
	e.invite(boss, boss.household, staffAt(kernel.NewID())).want(http.StatusUnprocessableEntity, "STORE_NOT_FOUND")
	e.invite(boss, boss.household, owner()).want(http.StatusCreated, "")
}

func TestRegister_UC03_WithInvitation(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	code := e.inviteCode(boss, boss.household, owner())
	body := map[string]any{"phone": "0902222222", "displayName": "Bình", "password": password, "invitationCode": code}
	r := e.do("POST", "/auth/register", "", body)
	r.want(http.StatusCreated, "")
	token := r.cookie().Value
	var me httpapi.Me
	_ = json.Unmarshal(e.do("GET", "/me", token, nil).Body.Bytes(), &me)
	if len(me.Households) != 1 || me.Households[0].Id.String() != boss.household {
		t.Errorf("me = %+v", me)
	}
	if n := e.scalar("SELECT count(*) FROM households"); n != "1" {
		t.Errorf("%s households: registering with an invitation created one", n)
	}

	body["phone"] = "0903333333"
	e.do("POST", "/auth/register", "", body).want(http.StatusConflict, "INVITATION_USED")
	if e.scalar("SELECT count(*) FROM users WHERE phone = '0903333333'") != "0" {
		t.Error("the account was created although the invitation was used")
	}

	// Q6: a number that already has an account is refused, and the
	// invitation stays usable.
	code = e.inviteCode(boss, boss.household, owner())
	body["phone"], body["invitationCode"] = phone, code
	e.do("POST", "/auth/register", "", body).want(http.StatusConflict, "PHONE_TAKEN")
	e.accept(e.person("0904444444"), code).want(http.StatusOK, "")

	for name, b := range map[string]map[string]any{
		"both":    {"phone": "0905555555", "displayName": "x", "password": password, "invitationCode": code, "householdName": "x"},
		"neither": {"phone": "0905555555", "displayName": "x", "password": password},
	} {
		r := e.do("POST", "/auth/register", "", b)
		r.want(http.StatusUnprocessableEntity, "VALIDATION")
		if !strings.Contains(r.Body.String(), "invitationCode") {
			t.Errorf("%s: %s", name, r.Body)
		}
	}
	e.do("POST", "/auth/register", "", map[string]any{"phone": "0905555555", "displayName": "x", "password": password,
		"invitationCode": "nope"}).want(http.StatusNotFound, "INVITATION_NOT_FOUND")
}

func TestMembers_BR27_Limit(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	e.exec("UPDATE households SET max_members = 3")
	staff := e.addStore(boss.household, "A", false)
	second := e.person("0902222222")
	e.accept(second, e.inviteCode(boss, boss.household, staffAt(staff))).want(http.StatusOK, "")

	pending := e.inviteCode(boss, boss.household, owner()) // Q3: pending invitations do not count
	unused := e.inviteCode(boss, boss.household, owner())  // a second one may be created
	e.accept(e.person("0903333333"), pending).want(http.StatusOK, "")
	e.invite(boss, boss.household, owner()).want(http.StatusConflict, "BR-27")
	e.accept(e.person("0904444444"), unused).want(http.StatusConflict, "BR-27")
	// Q4: someone already inside adds nobody, so may still accept.
	e.accept(second, unused).want(http.StatusOK, "")
	if n := len(e.members(boss, boss.household)); n != 3 {
		t.Errorf("%d members, want 3", n)
	}
}

func TestMembers_BR27_ParallelForLastSeat(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	e.exec("UPDATE households SET max_members = 2")
	var codes []string
	var guests []person
	for i := range 5 {
		codes = append(codes, e.inviteCode(boss, boss.household, owner()))
		guests = append(guests, e.person(fmt.Sprintf("091000000%d", i)))
	}
	ok := 0
	for _, r := range parallel(5, func(i int) response { return e.accept(guests[i], codes[i]) }) {
		if r.Code == http.StatusOK {
			ok++
		} else if r.Code != http.StatusConflict {
			t.Errorf("status %d: %s", r.Code, r.Body)
		}
	}
	if ok != 1 || len(e.members(boss, boss.household)) != 2 {
		t.Errorf("%d accepted for the last seat", ok)
	}
}

func TestMembers_UC04_Revoke(t *testing.T) {
	e := newEnv(t)
	boss, guest := e.person(phone), e.person("0902222222")
	storeA, storeB := e.addStore(boss.household, "A", false), e.addStore(boss.household, "B", false)
	e.accept(guest, e.inviteCode(boss, boss.household, staffAt(storeA))).want(http.StatusOK, "")
	add := e.do("POST", "/households/"+boss.household+"/memberships", boss.token,
		map[string]any{"userId": guest.id, "role": "MANAGER", "storeId": storeB})
	add.want(http.StatusCreated, "")

	members := e.members(boss, boss.household)
	if len(members) != 2 {
		t.Fatalf("members = %+v", members)
	}
	var atA string
	for _, m := range members {
		if m.UserId.String() == guest.id {
			if m.Phone != "0902222222" || len(m.Roles) != 2 {
				t.Errorf("guest = %+v", m)
			}
			for _, r := range m.Roles {
				if r.Role == httpapi.STAFF {
					atA = r.Id.String()
				}
			}
		}
	}
	if e.roleIn(guest, boss.household) != "MANAGER" {
		t.Error("guest is not manager")
	}

	e.do("DELETE", "/households/"+boss.household+"/memberships/"+atA, boss.token, nil).want(http.StatusNoContent, "")
	// UC-04: the record stays, with who and when.
	if got := e.scalar("SELECT concat(status, ' ', revoked_by = $2, ' ', revoked_at IS NOT NULL) FROM memberships WHERE id = $1", atA, boss.id); got != "REVOKED t t" {
		t.Errorf("revoked row: %s", got)
	}
	if got := e.scalar("SELECT concat(before->>'status', '>', after->>'status', ' ', store_id = $1) FROM audit_logs WHERE action = 'membership.revoked'", storeA); got != "ACTIVE>REVOKED t" {
		t.Errorf("BR-26: %s", got)
	}
	e.do("DELETE", "/households/"+boss.household+"/memberships/"+atA, boss.token, nil).want(http.StatusConflict, "MEMBERSHIP_REVOKED")
	e.do("DELETE", "/households/"+boss.household+"/memberships/"+kernel.NewID().String(), boss.token, nil).want(http.StatusNotFound, "MEMBER_NOT_FOUND")

	e.do("DELETE", "/households/"+boss.household+"/members/"+guest.id, boss.token, nil).want(http.StatusNoContent, "")
	if e.roleIn(guest, boss.household) != "none" || e.scalar("SELECT display_name FROM users WHERE id = $1", guest.id) != "Nguyễn Văn A" {
		t.Error("removed member still has access, or the account was touched")
	}
	e.do("DELETE", "/households/"+boss.household+"/members/"+guest.id, boss.token, nil).want(http.StatusNotFound, "MEMBER_NOT_FOUND")
	// After removal they can only come back with an invitation.
	e.do("POST", "/households/"+boss.household+"/memberships", boss.token,
		map[string]any{"userId": guest.id, "role": "STAFF", "storeId": storeA}).want(http.StatusNotFound, "MEMBER_NOT_FOUND")
}

func TestMembers_UC04_NextRequestIsRefused(t *testing.T) {
	e := newEnv(t)
	boss, other := e.person(phone), e.person("0902222222")
	e.accept(other, e.inviteCode(boss, boss.household, owner())).want(http.StatusOK, "")
	e.members(other, boss.household) // works while they are an owner
	e.do("DELETE", "/households/"+boss.household+"/members/"+other.id, boss.token, nil).want(http.StatusNoContent, "")
	e.do("GET", "/households/"+boss.household+"/members", other.token, nil).want(http.StatusForbidden, "FORBIDDEN")
}

func TestMembers_BR36_LastOwner(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	own := e.scalar("SELECT id FROM memberships WHERE user_id = $1", boss.id)
	e.do("DELETE", "/households/"+boss.household+"/memberships/"+own, boss.token, nil).want(http.StatusConflict, "BR-36")
	e.do("DELETE", "/households/"+boss.household+"/members/"+boss.id, boss.token, nil).want(http.StatusConflict, "BR-36")
	if e.roleIn(boss, boss.household) != "OWNER" || e.scalar("SELECT count(*) FROM audit_logs WHERE action = 'membership.revoked'") != "0" {
		t.Error("something changed")
	}

	// With a second owner, either may leave, including oneself.
	second := e.person("0902222222")
	e.accept(second, e.inviteCode(boss, boss.household, owner())).want(http.StatusOK, "")
	e.do("DELETE", "/households/"+boss.household+"/members/"+boss.id, boss.token, nil).want(http.StatusNoContent, "")
	e.do("DELETE", "/households/"+boss.household+"/members/"+second.id, second.token, nil).want(http.StatusConflict, "BR-36")
}

func TestMembers_BR36_OwnersRevokeEachOther(t *testing.T) {
	e := newEnv(t)
	a, b := e.person(phone), e.person("0902222222")
	e.accept(b, e.inviteCode(a, a.household, owner())).want(http.StatusOK, "")
	for range 3 {
		rs := parallel(2, func(i int) response {
			by, target := a, b
			if i == 1 {
				by, target = b, a
			}
			return e.do("DELETE", "/households/"+a.household+"/members/"+target.id, by.token, nil)
		})
		if n := e.scalar("SELECT count(*) FROM memberships WHERE household_id = $1 AND role = 'OWNER' AND status = 'ACTIVE'", a.household); n != "1" {
			t.Fatalf("%s owners left after %d and %d", n, rs[0].Code, rs[1].Code)
		}
		// Put the other one back for the next round.
		left := a
		if e.roleIn(a, a.household) == "none" {
			left = b
		}
		gone := a
		if left == a {
			gone = b
		}
		e.accept(gone, e.inviteCode(left, a.household, owner())).want(http.StatusOK, "")
	}
}

func TestMembers_Permissions(t *testing.T) {
	e := newEnv(t)
	boss, staff, outsider := e.person(phone), e.person("0902222222"), e.person("0903333333")
	storeA := e.addStore(boss.household, "A", false)
	e.accept(staff, e.inviteCode(boss, boss.household, staffAt(storeA))).want(http.StatusOK, "")
	own := e.scalar("SELECT id FROM memberships WHERE user_id = $1", boss.id)
	inv := e.scalar("SELECT id FROM invitations LIMIT 1")
	h := "/households/" + boss.household
	calls := []struct {
		method, path string
		body         any
	}{
		{"GET", h + "/members", nil},
		{"GET", h + "/invitations", nil},
		{"POST", h + "/invitations", owner()},
		{"DELETE", h + "/invitations/" + inv, nil},
		{"POST", h + "/memberships", map[string]any{"userId": staff.id, "role": "OWNER"}},
		{"DELETE", h + "/memberships/" + own, nil},
		{"DELETE", h + "/members/" + boss.id, nil},
	}
	for _, c := range calls {
		// UC-03: staff get 403; BR-01: so does someone from another household.
		e.do(c.method, c.path, staff.token, c.body).want(http.StatusForbidden, "FORBIDDEN")
		e.do(c.method, c.path, outsider.token, c.body).want(http.StatusForbidden, "FORBIDDEN")
	}
	// The outsider's own household cannot reach this one's rows either.
	o := "/households/" + outsider.household
	e.do("DELETE", o+"/memberships/"+own, outsider.token, nil).want(http.StatusNotFound, "MEMBER_NOT_FOUND")
	e.do("DELETE", o+"/members/"+boss.id, outsider.token, nil).want(http.StatusNotFound, "MEMBER_NOT_FOUND")
	e.do("DELETE", o+"/invitations/"+inv, outsider.token, nil).want(http.StatusNotFound, "INVITATION_NOT_FOUND")
	e.do("POST", o+"/memberships", outsider.token, map[string]any{"userId": boss.id, "role": "OWNER"}).
		want(http.StatusNotFound, "MEMBER_NOT_FOUND")
	if e.roleIn(boss, boss.household) != "OWNER" || e.roleIn(outsider, boss.household) != "none" {
		t.Error("access changed")
	}
}

func TestMembers_SuspendedHouseholdIsReadOnly(t *testing.T) {
	e := newEnv(t)
	boss, guest := e.person(phone), e.person("0902222222")
	code := e.inviteCode(boss, boss.household, owner())
	e.exec("UPDATE households SET status = 'SUSPENDED'")
	e.members(boss, boss.household)
	e.invite(boss, boss.household, owner()).want(http.StatusForbidden, "HOUSEHOLD_SUSPENDED")
	e.accept(guest, code).want(http.StatusForbidden, "HOUSEHOLD_SUSPENDED")
	e.do("DELETE", "/households/"+boss.household+"/members/"+boss.id, boss.token, nil).want(http.StatusForbidden, "HOUSEHOLD_SUSPENDED")
}

func TestInvitations_PendingList(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	used := e.inviteCode(boss, boss.household, owner())
	e.accept(e.person("0902222222"), used)
	e.inviteCode(boss, boss.household, owner())
	e.clock.advance(7*24*time.Hour - time.Minute)
	fresh := e.inviteCode(boss, boss.household, owner())
	e.clock.advance(time.Minute) // the first two expire now
	r := e.do("GET", "/households/"+boss.household+"/invitations", boss.token, nil)
	r.want(http.StatusOK, "")
	var list []httpapi.Invitation
	_ = json.Unmarshal(r.Body.Bytes(), &list)
	if len(list) != 1 || strings.Contains(r.Body.String(), fresh) || strings.Contains(r.Body.String(), "code") {
		t.Errorf("pending = %s", r.Body)
	}
}

// The tests below close gaps found by mutation testing of step 7.

func TestMembers_AddMembership_Rules(t *testing.T) {
	e := newEnv(t)
	boss, guest := e.person(phone), e.person("0902222222")
	storeA, storeB := e.addStore(boss.household, "A", false), e.addStore(boss.household, "B", false)
	closed := e.addStore(boss.household, "Đã đóng", true)
	e.accept(guest, e.inviteCode(boss, boss.household, staffAt(storeA))).want(http.StatusOK, "")
	add := func(body map[string]any) response {
		body["userId"] = guest.id
		return e.do("POST", "/households/"+boss.household+"/memberships", boss.token, body)
	}
	add(staffAt(storeA)).want(http.StatusConflict, "ALREADY_MEMBER")
	add(map[string]any{"role": "MANAGER", "storeId": storeA}).want(http.StatusConflict, "HAS_ROLE_AT_STORE")
	add(staffAt(closed)).want(http.StatusConflict, "STORE_CLOSED")
	add(staffAt(kernel.NewID())).want(http.StatusUnprocessableEntity, "STORE_NOT_FOUND")

	r := add(staffAt(storeB))
	r.want(http.StatusCreated, "")
	if got := e.scalar(`SELECT concat(after->>'role', ' ', after->>'storeId' = $1::text, ' ', actor_id = $2::uuid, ' ', store_id = $1::uuid)
		FROM audit_logs WHERE action = 'membership.created' AND actor_id = $2`, storeB, boss.id); got != "STAFF t t t" {
		t.Errorf("BR-26: %s", got)
	}
	var created httpapi.MemberRole
	_ = json.Unmarshal(r.Body.Bytes(), &created)
	if created.StoreId == nil || *created.StoreId != storeB || created.Role != httpapi.STAFF {
		t.Errorf("created = %s", r.Body)
	}
	// An owner has no store, in members, invitations and new roles alike.
	r = add(owner())
	r.want(http.StatusCreated, "")
	if strings.Contains(r.Body.String(), "storeId") {
		t.Errorf("owner role has a store: %s", r.Body)
	}
	for _, m := range e.members(boss, boss.household) {
		for _, role := range m.Roles {
			if (role.Role == httpapi.OWNER) != (role.StoreId == nil) {
				t.Errorf("role %s with store %v", role.Role, role.StoreId)
			}
		}
	}
	e.inviteCode(boss, boss.household, owner())
	if b := e.do("GET", "/households/"+boss.household+"/invitations", boss.token, nil).Body.String(); strings.Contains(b, "storeId") {
		t.Errorf("owner invitation has a store: %s", b)
	}
}

func TestMembers_RevokedRolesAreNotListed(t *testing.T) {
	e := newEnv(t)
	boss, guest := e.person(phone), e.person("0902222222")
	storeA, storeB := e.addStore(boss.household, "A", false), e.addStore(boss.household, "B", false)
	e.accept(guest, e.inviteCode(boss, boss.household, staffAt(storeA))).want(http.StatusOK, "")
	e.do("POST", "/households/"+boss.household+"/memberships", boss.token,
		map[string]any{"userId": guest.id, "role": "STAFF", "storeId": storeB}).want(http.StatusCreated, "")
	atA := e.scalar("SELECT id FROM memberships WHERE user_id = $1 AND store_id = $2", guest.id, storeA)
	e.do("DELETE", "/households/"+boss.household+"/memberships/"+atA, boss.token, nil).want(http.StatusNoContent, "")
	for _, m := range e.members(boss, boss.household) {
		if m.UserId.String() == guest.id && (len(m.Roles) != 1 || *m.Roles[0].StoreId != storeB) {
			t.Errorf("guest roles = %+v", m.Roles)
		}
	}
}

func TestMembers_BR27_OnePersonManyRolesCountsOnce(t *testing.T) {
	e := newEnv(t)
	boss, guest := e.person(phone), e.person("0902222222")
	storeA, storeB := e.addStore(boss.household, "A", false), e.addStore(boss.household, "B", false)
	e.exec("UPDATE households SET max_members = 3")
	e.accept(guest, e.inviteCode(boss, boss.household, staffAt(storeA))).want(http.StatusOK, "")
	e.do("POST", "/households/"+boss.household+"/memberships", boss.token,
		map[string]any{"userId": guest.id, "role": "STAFF", "storeId": storeB}).want(http.StatusCreated, "")
	// Two people, three memberships: a third person still fits.
	e.accept(e.person("0903333333"), e.inviteCode(boss, boss.household, owner())).want(http.StatusOK, "")
}

func TestMembers_BR36_OwnersRevokeEachOthersRole(t *testing.T) {
	e := newEnv(t)
	a, b := e.person(phone), e.person("0902222222")
	e.accept(b, e.inviteCode(a, a.household, owner())).want(http.StatusOK, "")
	roleOf := func(p person) string {
		return e.scalar("SELECT id FROM memberships WHERE user_id = $1 AND household_id = $2 AND status = 'ACTIVE'", p.id, a.household)
	}
	// Many rounds: a race shows only when both requests overlap.
	for round := range 10 {
		ra, rb := roleOf(a), roleOf(b)
		rs := parallel(2, func(i int) response {
			if i == 0 {
				return e.do("DELETE", "/households/"+a.household+"/memberships/"+rb, a.token, nil)
			}
			return e.do("DELETE", "/households/"+a.household+"/memberships/"+ra, b.token, nil)
		})
		if n := e.scalar("SELECT count(*) FROM memberships WHERE household_id = $1 AND role = 'OWNER' AND status = 'ACTIVE'", a.household); n != "1" {
			t.Fatalf("round %d: %s owners left after %d and %d", round, n, rs[0].Code, rs[1].Code)
		}
		left, gone := a, b
		if e.roleIn(a, a.household) == "none" {
			left, gone = b, a
		}
		e.accept(gone, e.inviteCode(left, a.household, owner())).want(http.StatusOK, "")
	}
}

func TestInvitation_AuditKeepsNoSecret(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	store := e.addStore(boss.household, "A", false)
	e.inviteCode(boss, boss.household, owner())
	e.inviteCode(boss, boss.household, staffAt(store))
	got := e.scalar(`SELECT string_agg((SELECT string_agg(k, ',' ORDER BY k) FROM jsonb_object_keys(after) k), ' | ' ORDER BY occurred_at, id)
		FROM audit_logs WHERE action = 'invitation.created'`)
	if got != "expiresAt,role | expiresAt,role,storeId" {
		t.Errorf("audit keys = %s", got)
	}
}
