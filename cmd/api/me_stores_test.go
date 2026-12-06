package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"familyshop-hub/internal/platform/httpapi"
)

func (e *env) me(p person) httpapi.Me {
	e.t.Helper()
	r := e.do("GET", "/me", p.token, nil)
	r.want(http.StatusOK, "")
	var me httpapi.Me
	if err := json.Unmarshal(r.Body.Bytes(), &me); err != nil {
		e.t.Fatal(err)
	}
	return me
}

// storesOf returns "name:ROLE:STATUS" for each store of the household in /me.
func storesOf(me httpapi.Me, household string) []string {
	var out []string
	for _, h := range me.Households {
		if h.Id.String() != household {
			continue
		}
		for _, s := range h.Stores {
			out = append(out, s.Name+":"+string(s.Role)+":"+string(s.Status))
		}
	}
	return out
}

func ownsHousehold(me httpapi.Me, household string) bool {
	for _, h := range me.Households {
		for _, m := range h.Memberships {
			if h.Id.String() == household && m.Role == httpapi.OWNER {
				return true
			}
		}
	}
	return false
}

func TestMe_UC07_StaffHereManagerThere(t *testing.T) {
	e := newEnv(t)
	boss, worker := e.person(phone), e.person("0902222222")
	a := e.newStore(boss, "fnb.milk_tea")
	b := e.newStore(boss, "fnb.bakery")
	e.newStore(boss, "serial.phone") // C: not theirs
	e.member(worker, boss.household, a.Id, "STAFF")
	e.member(worker, boss.household, b.Id, "MANAGER")

	me := e.me(worker)
	want := []string{"Cửa hàng fnb.milk_tea:STAFF:ACTIVE", "Cửa hàng fnb.bakery:MANAGER:ACTIVE"}
	if got := storesOf(me, boss.household); !slices.Equal(got, want) {
		t.Errorf("stores = %v, want %v", got, want)
	}
	// UC-07: no "Toàn hộ" for them; the switcher shows it to owners only.
	if ownsHousehold(me, boss.household) {
		t.Error("worker appears as an owner")
	}
	// Their own household (from registering) is listed apart, with no stores:
	// an empty list, not null, so the frontend can iterate without checks.
	if got := storesOf(me, worker.household); len(got) != 0 {
		t.Errorf("own household stores = %v", got)
	}
	if body := e.do("GET", "/me", worker.token, nil).Body.String(); !strings.Contains(body, `"stores":[]`) {
		t.Errorf("a household without stores must list []: %s", body)
	}
}

func TestMe_OwnerSeesEveryStoreWithItsStatus(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	a := decodeStore(t, e.createStore(boss, "fnb.milk_tea", e.entity(boss), map[string]any{"color": "violet"}))
	b, c := e.newStore(boss, "fnb.bakery"), e.newStore(boss, "serial.phone")
	e.do("POST", "/stores/"+b.Id.String()+"/suspend", boss.token, nil).want(http.StatusOK, "")
	e.do("POST", "/stores/"+c.Id.String()+"/close", boss.token, map[string]any{"confirmName": c.Name}).want(http.StatusOK, "")
	e.member(boss, boss.household, a.Id, "STAFF") // still OWNER there, listed once

	me := e.me(boss)
	want := []string{"Cửa hàng fnb.milk_tea:OWNER:ACTIVE", "Cửa hàng fnb.bakery:OWNER:SUSPENDED", "Cửa hàng serial.phone:OWNER:CLOSED"}
	if got := storesOf(me, boss.household); !slices.Equal(got, want) {
		t.Errorf("UC-07: stores = %v, want %v", got, want)
	}
	for _, h := range me.Households {
		for _, s := range h.Stores {
			if s.Id == a.Id && s.Color != httpapi.Violet {
				t.Errorf("color = %s, want %s", s.Color, a.Color)
			}
		}
	}
}

func TestMe_UC03_InvitedStaffSeesTheStore(t *testing.T) {
	e := newEnv(t)
	boss, guest := e.person(phone), e.person("0902222222")
	a := e.newStore(boss, "fnb.milk_tea")
	e.newStore(boss, "fnb.bakery")
	e.accept(guest, e.inviteCode(boss, boss.household, staffAt(a.Id))).want(http.StatusOK, "")

	if got := storesOf(e.me(guest), boss.household); !slices.Equal(got, []string{"Cửa hàng fnb.milk_tea:STAFF:ACTIVE"}) {
		t.Errorf("UC-03: stores = %v, want only A", got)
	}
	// Revoking removes it at once, from /me and from the store itself (UC-04).
	e.do("DELETE", "/households/"+boss.household+"/members/"+guest.id, boss.token, nil).want(http.StatusNoContent, "")
	if got := storesOf(e.me(guest), boss.household); len(got) != 0 {
		t.Errorf("after removal: %v", got)
	}
	e.do("GET", "/stores/"+a.Id.String(), guest.token, nil).want(http.StatusForbidden, "FORBIDDEN")
}

func TestMe_StoresStayInTheirHousehold(t *testing.T) {
	e := newEnv(t)
	a, b := e.person(phone), e.person("0902222222")
	storeA := e.newStore(a, "fnb.milk_tea")
	storeB := e.newStore(b, "fnb.bakery")
	e.newStore(b, "serial.phone")
	e.member(a, b.household, storeB.Id, "STAFF")

	me := e.me(a)
	if got := storesOf(me, a.household); !slices.Equal(got, []string{"Cửa hàng fnb.milk_tea:OWNER:ACTIVE"}) {
		t.Errorf("own household: %v", got)
	}
	if got := storesOf(me, b.household); !slices.Equal(got, []string{"Cửa hàng fnb.bakery:STAFF:ACTIVE"}) {
		t.Errorf("other household: %v (BR-01: only the store they work at)", got)
	}
	if body := e.do("GET", "/me", b.token, nil).Body.String(); strings.Contains(body, storeA.Id.String()) {
		t.Error("b sees a store of a's household")
	}
}

// TestMe_StaffWhoBecomesOwner: the store role came first, but an owner acts
// as owner everywhere in the household.
func TestMe_StaffWhoBecomesOwner(t *testing.T) {
	e := newEnv(t)
	boss, worker := e.person(phone), e.person("0902222222")
	a := e.newStore(boss, "fnb.milk_tea")
	e.member(worker, boss.household, a.Id, "STAFF")
	// Memberships are listed oldest first: make the store role clearly older.
	e.exec("UPDATE memberships SET created_at = '2020-01-01' WHERE user_id = $1 AND store_id IS NOT NULL", worker.id)
	e.accept(worker, e.inviteCode(boss, boss.household, owner())).want(http.StatusOK, "")
	if got := storesOf(e.me(worker), boss.household); !slices.Equal(got, []string{"Cửa hàng fnb.milk_tea:OWNER:ACTIVE"}) {
		t.Errorf("stores = %v", got)
	}
}
