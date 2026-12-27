package main

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/platform/httpapi"
)

func (e *env) lookup(p person, path, serial string) []httpapi.WarrantyLookup {
	e.t.Helper()
	r := e.do("GET", path+"/serial-units/lookup?serial="+url.QueryEscape(serial), p.token, nil)
	r.want(http.StatusOK, "")
	return decode[[]httpapi.WarrantyLookup](e.t, r)
}

// TestWarranty_UC25_BR12: a phone sold with 12 months of warranty is found
// by its IMEI however typed, with its order, customer and warranty; under
// warranty up to and including its last day.
func TestWarranty_UC25_BR12(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	shop, iphone, _, units := e.phoneShop(boss)
	e.member(staff, boss.household, shop.Id, "STAFF")
	lan := e.newCustomer(boss, shop, "Chị Lan", "0912345678")
	a, b := units[0], units[1]
	order := e.sell(boss, shop, orderBody(map[string]any{"customerId": lan.Id}, []map[string]any{transferPaid(21000000)}, unitLine(iphone, a.Id)))
	here := storePath(shop, "")

	got := e.lookup(staff, here, "35 1234 5678 90123")
	if len(got) != 1 {
		t.Fatalf("lookup = %+v", got)
	}
	w := got[0]
	if w.Unit.Id != a.Id || w.Unit.Status != httpapi.SOLD || w.ProductName != "iPhone 15" || w.StoreName != shop.Name ||
		w.OrderNumber == nil || *w.OrderNumber != order.Number || w.Customer == nil || w.Customer.Name != "Chị Lan" ||
		*w.Customer.Phone != "0912345678" || w.Unit.WarrantyUntil.String() != "2027-12-01" || !w.UnderWarranty ||
		w.Unit.UnitCost != nil || w.DepositId != nil {
		t.Errorf("sold phone = %+v %+v", w, w.Unit)
	}
	if got := e.lookup(boss, here, "351234567890123"); *got[0].Unit.UnitCost != 18000000 {
		t.Errorf("owner sees cost %v", got[0].Unit.UnitCost)
	}
	// BR-12: the last day still counts (today is 1 December 2026).
	setWarranty(e, a.Id, "2026-12-01")
	if got := e.lookup(staff, here, a.Serial); !got[0].UnderWarranty {
		t.Error("not under warranty on its last day")
	}
	setWarranty(e, a.Id, "2026-11-30")
	if got := e.lookup(staff, here, a.Serial); got[0].UnderWarranty {
		t.Error("under warranty the day after")
	}

	// Not sold: in stock, then held by a deposit.
	if got := e.lookup(staff, here, b.Serial); len(got) != 1 || got[0].Unit.Status != httpapi.INSTOCK || got[0].UnderWarranty ||
		got[0].OrderNumber != nil || got[0].Customer != nil {
		t.Errorf("in stock = %+v", got)
	}
	d := e.takeDeposit(staff, shop, depositBody(lan, b.Id, 2000000, nil))
	if got := e.lookup(staff, here, b.Serial); got[0].Unit.Status != httpapi.RESERVED || got[0].DepositId == nil || *got[0].DepositId != d.Id ||
		*got[0].DepositAmount != 2000000 || got[0].Customer == nil || got[0].Customer.Name != "Chị Lan" {
		t.Errorf("held = %+v", got[0])
	}
	if got := e.lookup(staff, here, "UNKNOWN1234"); len(got) != 0 {
		t.Errorf("unknown serial = %+v", got)
	}
	wantField(t, e.do("GET", here+"/serial-units/lookup?serial=35.12", staff.token, nil), "serial")
	e.do("GET", here+"/serial-units/lookup?serial=AB12", e.person("0904444444").token, nil).want(http.StatusForbidden, "FORBIDDEN")
	bakery := e.newStore(boss, "fnb.bakery")
	e.do("GET", storePath(bakery, "/serial-units/lookup?serial=AB12"), boss.token, nil).want(http.StatusNotFound, "CAPABILITY_MISSING")
}

// TestWarranty_UC25_Household: a phone sold at another store of the
// household is not found by staff here; the owner finds it everywhere,
// every unit that held the serial, newest first (M6 plan Q12).
func TestWarranty_UC25_Household(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	shop, iphone, _, units := e.phoneShop(boss)
	other := e.newStore(boss, "serial.phone")
	e.member(staff, boss.household, other.Id, "STAFF")
	a := units[0]
	e.sell(boss, shop, orderBody(nil, []map[string]any{transferPaid(21000000)}, unitLine(iphone, a.Id)))

	if got := e.lookup(staff, storePath(other, ""), a.Serial); len(got) != 0 {
		t.Errorf("staff of another store find %+v", got)
	}
	// The phone comes back and is received at the other store.
	iphone2 := e.newProduct(boss, other, phoneInput(nil))
	e.clock.advance(time.Hour)
	e.postReceipt(boss, other, receiptBody(nil, serialLine(iphone2, a.Serial, 15000000))).want(http.StatusCreated, "")

	household := "/households/" + boss.household
	got := e.lookup(boss, household, a.Serial)
	if len(got) != 2 || got[0].StoreId != other.Id || got[0].Unit.Status != httpapi.INSTOCK || got[1].StoreId != shop.Id ||
		got[1].Unit.Status != httpapi.SOLD || got[1].OrderNumber == nil || got[1].UnderWarranty != true {
		t.Errorf("household lookup = %+v", got)
	}
	if here := e.lookup(staff, storePath(other, ""), a.Serial); len(here) != 1 || here[0].StoreId != other.Id {
		t.Errorf("staff here = %+v", here)
	}
	e.do("GET", household+"/serial-units/lookup?serial="+a.Serial, staff.token, nil).want(http.StatusForbidden, "FORBIDDEN")
}

// setWarranty moves a sold unit's warranty end, lifting the guard that lets
// a unit change only in where it is (M6 plan Q13).
func setWarranty(e *env, unit uuid.UUID, day string) {
	e.t.Helper()
	e.exec("ALTER TABLE serial_units DISABLE TRIGGER serial_units_guard")
	e.exec("UPDATE serial_units SET warranty_until = $2 WHERE id = $1", unit, day)
	e.exec("ALTER TABLE serial_units ENABLE TRIGGER serial_units_guard")
}
