package main

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"familyshop-hub/internal/platform/httpapi"
)

func (e *env) posCatalog(p person, st httpapi.Store) httpapi.PosCatalog {
	e.t.Helper()
	r := e.do("GET", storePath(st, "/pos/catalog"), p.token, nil)
	r.want(http.StatusOK, "")
	if body := strings.ToLower(r.Body.String()); strings.Contains(body, "cost") {
		e.t.Errorf("the till sees costs: %s", body)
	}
	return decode[httpapi.PosCatalog](e.t, r)
}

// TestPos_Q17_Catalog: what the till loads, by name, with stock where it is
// counted and no costs.
func TestPos_Q17_Catalog(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	st, bread, ship := e.bakery(boss)
	e.member(staff, boss.household, st.Id, "STAFF")
	r := e.do("POST", storePath(st, "/categories"), boss.token, map[string]any{"name": "Bánh"})
	r.want(http.StatusCreated, "")
	cakes := decode[httpapi.Category](t, r)
	cake := e.newProduct(boss, st, milkInput(map[string]any{"name": "Bánh kem", "unit": "cái", "sellPrice": 200000,
		"isSellable": true, "minStock": nil, "categoryId": cakes.Id})) // never received
	e.newProduct(boss, st, milkInput(map[string]any{"name": "Bột mì", "unit": "kg"})) // not for sale
	gone := e.newProduct(boss, st, milkInput(map[string]any{"name": "Bánh cũ", "unit": "cái", "sellPrice": 1000, "isSellable": true, "minStock": nil}))
	e.do("POST", storePath(st, "/products/"+gone.Id.String()+"/discontinue"), boss.token, nil).want(http.StatusOK, "")
	e.sell(boss, st, orderBody(nil, []map[string]any{cashPaid(30000, 30000)}, orderLine(bread, "2", 15000)))
	e.bankAccount(boss, st, "VCB", "0123456789")
	e.do("PATCH", "/stores/"+st.Id.String(), boss.token, map[string]any{"staffDiscountCapPercent": 10}).want(http.StatusOK, "")

	c := e.posCatalog(staff, st)
	var got []string
	for _, p := range c.Products {
		s := p.Name + " " + string(p.StockTracking)
		if p.OnHand != nil {
			s += " " + *p.OnHand
		}
		if p.CategoryId != nil && *p.CategoryId == cakes.Id {
			s += " Bánh"
		}
		got = append(got, s)
	}
	if strings.Join(got, ", ") != "Bánh kem QUANTITY 0 Bánh, Bánh mì QUANTITY 8, Phí ship NONE" {
		t.Errorf("products = %s", strings.Join(got, ", "))
	}
	if c.Products[0].Id != cake.Id || c.Products[1].Id != bread.Id || c.Products[1].SellPrice != 15000 || c.Products[1].Unit != "cái" ||
		c.Products[2].Id != ship.Id {
		t.Errorf("products = %+v", c.Products)
	}
	// The bakery's starting categories, then the new one, in display order.
	if n := len(c.Categories); n != 6 || c.Categories[0].Name != "Bánh mì" || c.Categories[n-1].Id != cakes.Id || c.Categories[n-1].Name != "Bánh" {
		t.Errorf("categories = %+v", c.Categories)
	}
	if len(c.Accounts) != 1 || c.Accounts[0].Method != httpapi.SalePaymentMethodBANKTRANSFER || c.Accounts[0].Last4 == nil ||
		*c.Accounts[0].Last4 != "6789" {
		t.Errorf("Q4 accounts = %+v", c.Accounts)
	}
	if c.MaxDiscountPercent != 10 || !c.AllowNegativeStock { // F&B stores sell below zero by default
		t.Errorf("Q8 staff: max %d%%, negative %v", c.MaxDiscountPercent, c.AllowNegativeStock)
	}
	e.do("PATCH", "/stores/"+st.Id.String(), boss.token, map[string]any{"allowNegativeStock": false}).want(http.StatusOK, "")
	if c := e.posCatalog(boss, st); c.MaxDiscountPercent != 100 || c.AllowNegativeStock {
		t.Errorf("Q8 owner: max %d%%, negative %v", c.MaxDiscountPercent, c.AllowNegativeStock)
	}

	// M6 plan Q3: serial products are on the till with their units in stock.
	shop := e.newStore(boss, "serial.phone")
	e.newProduct(boss, shop, milkInput(map[string]any{"name": "iPhone", "unit": "cái", "sellPrice": 15000,
		"isSellable": true, "stockTracking": "SERIAL", "minStock": nil}))
	if c := e.posCatalog(boss, shop); len(c.Products) != 1 || c.Products[0].OnHand == nil || *c.Products[0].OnHand != "0" {
		t.Errorf("serial on the till: %+v", c.Products)
	}
	// BR-05: a suspended store still shows its till; selling is what it refuses.
	e.do("POST", storePath(st, "/suspend"), boss.token, nil).want(http.StatusOK, "")
	e.posCatalog(boss, st)
	e.do("GET", storePath(st, "/pos/catalog"), e.person("0904444444").token, nil).want(http.StatusForbidden, "FORBIDDEN")
}

func (e *env) salesToday(p person, st httpapi.Store) httpapi.SalesToday {
	e.t.Helper()
	r := e.do("GET", storePath(st, "/sales/today"), p.token, nil)
	r.want(http.StatusOK, "")
	return decode[httpapi.SalesToday](e.t, r)
}

func itoa(n int) string { return strconv.Itoa(n) }

func today(s httpapi.SalesToday) string {
	return string(s.Scope) + " " + s.BusinessDate.String() + " " + itoa(s.OrderCount) + " " + itoa(s.CancelledCount) + " " +
		itoa(int(s.Revenue))
}

// TestReporting_BR29_Q6_SalesToday: today's orders less today's
// cancellations, whichever day their order was sold, in Vietnam's day;
// staff see their own (Q6).
func TestReporting_BR29_Q6_SalesToday(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	st, bread, ship := e.bakery(boss)
	e.member(staff, boss.household, st.Id, "STAFF")
	cash := func(n int64) []map[string]any { return []map[string]any{cashPaid(n, n)} }

	if got := today(e.salesToday(boss, st)); got != "STORE 2026-12-01 0 0 0" {
		t.Errorf("nothing sold = %s", got)
	}
	// 1 December, 08:00 UTC = 15:00 in Vietnam.
	first := e.sell(boss, st, orderBody(nil, cash(30000), orderLine(bread, "2", 15000)))
	e.sell(staff, st, orderBody(nil, cash(10000), orderLine(ship, "1", 10000)))
	if got := today(e.salesToday(boss, st)); got != "STORE 2026-12-01 2 0 40000" {
		t.Errorf("1 December, owner = %s", got)
	}
	if got := today(e.salesToday(staff, st)); got != "MINE 2026-12-01 1 0 10000" {
		t.Errorf("Q6 staff = %s", got)
	}

	// 16:59 UTC is still 1 December in Vietnam; 17:00 UTC is 2 December (BR-25).
	at := func(hh, mm int) { e.clock.advance(time.Date(2026, 12, 1, hh, mm, 0, 0, time.UTC).Sub(e.clock.Now())) }
	at(16, 59)
	e.sell(boss, st, orderBody(nil, cash(15000), orderLine(bread, "1", 15000)))
	if got := today(e.salesToday(boss, st)); got != "STORE 2026-12-01 3 0 55000" {
		t.Errorf("23:59 in Vietnam = %s", got)
	}
	at(17, 0)
	e.cancel(boss, st, first.Id, "Khách trả").want(http.StatusOK, "")
	if got := today(e.salesToday(boss, st)); got != "STORE 2026-12-02 0 1 -30000" {
		t.Errorf("2 December, a cancellation of the 1st = %s", got)
	}
	if got := today(e.salesToday(staff, st)); got != "MINE 2026-12-02 0 0 0" {
		t.Errorf("Q6 staff, the owner's cancellation = %s", got)
	}

	other := e.newStore(boss, "fnb.milk_tea")
	if got := today(e.salesToday(boss, other)); got != "STORE 2026-12-02 0 0 0" {
		t.Errorf("another store = %s", got)
	}
	e.do("GET", storePath(st, "/sales/today"), e.person("0904444444").token, nil).want(http.StatusForbidden, "FORBIDDEN")
}
