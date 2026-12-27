package main

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/platform/httpapi"
)

func unitLine(p httpapi.Product, unit uuid.UUID) map[string]any {
	return map[string]any{"productId": p.Id, "quantity": "1", "unitPrice": p.SellPrice, "serialUnitId": unit}
}

func transferPaid(amount int64) map[string]any {
	return map[string]any{"method": "BANK_TRANSFER", "amount": amount}
}

func (e *env) units(p person, st httpapi.Store, product httpapi.Product, status string) []httpapi.SerialUnit {
	e.t.Helper()
	q := ""
	if status != "" {
		q = "?status=" + status
	}
	r := e.do("GET", storePath(st, "/products/"+product.Id.String()+"/serial-units"+q), p.token, nil)
	r.want(http.StatusOK, "")
	return decode[[]httpapi.SerialUnit](e.t, r)
}

// phoneShop is a phone shop with two iPhones in stock, at 18.000.000 and
// 18.200.000, and ten cases by quantity.
func (e *env) phoneShop(boss person) (httpapi.Store, httpapi.Product, httpapi.Product, []httpapi.SerialUnit) {
	e.t.Helper()
	shop := e.newStore(boss, "serial.phone")
	iphone := e.newProduct(boss, shop, phoneInput(nil))
	cases := e.newProduct(boss, shop, milkInput(map[string]any{"name": "Ốp lưng", "unit": "cái", "sellPrice": 100000,
		"isSellable": true, "minStock": nil}))
	e.postReceipt(boss, shop, receiptBody(nil, serialLine(iphone, "351234567890123", 18000000, "351234567890124", 18200000),
		map[string]any{"productId": cases.Id, "quantity": "10", "lineTotal": 500000})).want(http.StatusCreated, "")
	return shop, iphone, cases, e.units(boss, shop, iphone, "IN_STOCK")
}

// TestSerialSales_UC18_BR12: a phone sold at its own cost with a warranty
// from the day of sale; sold once; back in stock when the order is
// cancelled (UC-20).
func TestSerialSales_UC18_BR12(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	shop, iphone, cases, units := e.phoneShop(boss)
	e.member(staff, boss.household, shop.Id, "STAFF")
	if len(units) != 2 || units[0].Serial != "351234567890123" || *units[0].UnitCost != 18000000 || units[0].Status != httpapi.INSTOCK {
		t.Fatalf("units = %+v", units)
	}
	a, b := units[0], units[1]
	// The till counts units in stock (Q3); staff see no cost (M3 Q13).
	stock := func() string {
		for _, p := range e.posCatalog(staff, shop).Products {
			if p.Id == iphone.Id {
				return *p.OnHand
			}
		}
		return "missing"
	}
	if got := stock(); got != "2" {
		t.Errorf("till: %s units", got)
	}
	if su := e.units(staff, shop, iphone, ""); len(su) != 2 || su[0].UnitCost != nil {
		t.Errorf("staff units = %+v", su)
	}

	// UC-18: unit A and a case, by staff.
	order := e.sell(staff, shop, orderBody(nil, []map[string]any{transferPaid(21100000)}, unitLine(iphone, a.Id),
		orderLine(cases, "1", 100000)))
	l := order.Lines[0]
	if l.Serial == nil || *l.Serial != "351234567890123" || l.WarrantyUntil == nil || l.WarrantyUntil.String() != "2027-12-01" ||
		l.SerialUnitId == nil || *l.SerialUnitId != a.Id || order.Lines[1].Serial != nil {
		t.Errorf("line = %+v", l)
	}
	if got := e.scalar(`SELECT concat(status, ' ', sold_order_id = $2, ' ', sold_line_no, ' ', warranty_until) FROM serial_units
		WHERE id = $1`, a.Id, order.Id); got != "SOLD t 1 2027-12-01" {
		t.Errorf("unit = %s", got)
	}
	// BR-09, BR-10: the line's cost is the unit's; BR-37: one movement of −1.
	if got := e.scalar("SELECT concat(unit_cost, ' ', serial, ' ', warranty_until) FROM sales_order_lines WHERE order_id = $1 AND line_no = 1",
		order.Id); got != "18000000 351234567890123 2027-12-01" {
		t.Errorf("order line = %s", got)
	}
	if got := e.scalar(`SELECT concat(type, ' ', quantity_delta, ' ', unit_cost, ' ', ref_id = $2) FROM stock_movements
		WHERE serial_unit_id = $1 AND type = 'SALE'`, a.Id, order.Id); got != "SALE -1000 18000000 t" {
		t.Errorf("movement = %s", got)
	}
	if got := stock(); got != "1" {
		t.Errorf("till after the sale: %s units", got)
	}
	r := e.do("GET", storePath(shop, "/stock"), boss.token, nil)
	seen := 0
	for _, it := range decode[[]httpapi.StockItem](t, r) {
		if it.ProductId == iphone.Id || it.ProductId == cases.Id {
			seen++
		}
		switch it.ProductId {
		case iphone.Id:
			if it.OnHand != "1" || it.Serial == nil || it.Serial.InStock != 1 || it.Serial.Reserved != 0 || *it.Serial.Value != 18200000 ||
				it.Low || it.AvgCost != nil {
				t.Errorf("Q8 serial stock = %+v %+v", it, it.Serial)
			}
		case cases.Id:
			if it.OnHand != "9" || it.Serial != nil {
				t.Errorf("cases = %+v", it)
			}
		}
	}
	if seen != 2 {
		t.Errorf("stock lists %d of the two products", seen)
	}
	// UC-18: the till lists the units in stock; a sold one has its warranty.
	if in := e.units(boss, shop, iphone, "IN_STOCK"); len(in) != 1 || in[0].Id != b.Id {
		t.Errorf("in stock = %+v", in)
	}
	if sold := e.units(boss, shop, iphone, "SOLD"); len(sold) != 1 || sold[0].Id != a.Id || sold[0].WarrantyUntil == nil ||
		sold[0].WarrantyUntil.String() != "2027-12-01" || *sold[0].SoldOrderId != order.Id {
		t.Errorf("sold = %+v", sold)
	}
	e.do("GET", storePath(shop, "/products/"+cases.Id.String()+"/serial-units"), boss.token, nil).
		want(http.StatusNotFound, "PRODUCT_NOT_FOUND")
	e.do("GET", storePath(shop, "/products/"+iphone.Id.String()+"/serial-units?status=LOST"), boss.token, nil).
		want(http.StatusUnprocessableEntity, "VALIDATION")
	for _, it := range decode[[]httpapi.StockItem](t, e.do("GET", storePath(shop, "/stock"), staff.token, nil)) {
		if it.Serial != nil && it.Serial.Value != nil {
			t.Errorf("staff see the value of serial stock: %+v", it.Serial)
		}
	}

	// BR-11: a unit is sold once, of its own product, of this store.
	r = e.postOrder(boss, shop, orderBody(nil, []map[string]any{transferPaid(21000000)}, unitLine(iphone, a.Id)))
	r.want(http.StatusConflict, "BR-11")
	if got := fieldNames(t, r); len(got) != 1 || got[0] != "lines[0].serialUnitId" {
		t.Errorf("sold twice: fields %v", got)
	}
	other := e.newProduct(boss, shop, phoneInput(map[string]any{"name": "Samsung"}))
	e.postOrder(boss, shop, orderBody(nil, []map[string]any{transferPaid(21000000)}, unitLine(other, b.Id))).
		want(http.StatusConflict, "BR-11")
	e.postOrder(boss, shop, orderBody(nil, []map[string]any{transferPaid(21000000)}, unitLine(iphone, uuid.New()))).
		want(http.StatusConflict, "BR-11")
	before := e.scalar("SELECT concat(count(*), ' ', (SELECT on_hand FROM stock_levels WHERE product_id = $1)) FROM sales_orders", cases.Id)
	// Refused on the unit before any case is taken.
	e.postOrder(boss, shop, orderBody(nil, []map[string]any{transferPaid(21100000)}, unitLine(iphone, a.Id),
		orderLine(cases, "1", 100000))).want(http.StatusConflict, "BR-11")
	if after := e.scalar("SELECT concat(count(*), ' ', (SELECT on_hand FROM stock_levels WHERE product_id = $1)) FROM sales_orders", cases.Id); after != before {
		t.Errorf("written anyway: %s → %s", before, after)
	}

	// UC-20: cancelled, the unit is back in stock at the cost it was sold.
	got := decode[httpapi.Order](t, e.do("GET", storePath(shop, "/orders/"+order.Id.String()), boss.token, nil))
	if got.Lines[0].WarrantyUntil == nil || *got.Lines[0].Serial != "351234567890123" {
		t.Errorf("read back: %+v", got.Lines[0])
	}
	e.cancel(boss, shop, order.Id, "Khách đổi máy").want(http.StatusOK, "")
	if got := e.scalar(`SELECT concat(status, ' ', sold_order_id IS NULL, ' ', sold_at IS NULL, ' ', warranty_until IS NULL) FROM serial_units
		WHERE id = $1`, a.Id); got != "IN_STOCK t t t" {
		t.Errorf("unit after cancel = %s", got)
	}
	if got := e.scalar(`SELECT concat(quantity_delta, ' ', unit_cost) FROM stock_movements WHERE serial_unit_id = $1 AND type = 'SALE_REVERSAL'`,
		a.Id); got != "1000 18000000" {
		t.Errorf("reversal movement = %s", got)
	}
	if got := e.scalar("SELECT warranty_until FROM sales_order_lines WHERE order_id = $1 AND line_no = 1", order.Id); got != "2027-12-01" {
		t.Errorf("BR-15: the line changed: %s", got)
	}
	if got := stock(); got != "2" {
		t.Errorf("till after cancel: %s units", got)
	}
	// It sells again, and the warranty runs from the new day.
	// 1 January 2027, in two steps: a session ends after 30 days unused.
	e.clock.advance(20 * 24 * time.Hour)
	stock()
	e.units(boss, shop, iphone, "")
	e.clock.advance(11 * 24 * time.Hour)
	again := e.sell(boss, shop, orderBody(nil, []map[string]any{transferPaid(21000000)}, unitLine(iphone, a.Id)))
	if again.Lines[0].WarrantyUntil.String() != "2028-01-01" {
		t.Errorf("warranty of the second sale = %v", again.Lines[0].WarrantyUntil)
	}
	// BR-37: received +1, sold −1, back +1, sold −1.
	if got := e.scalar("SELECT sum(quantity_delta) FROM stock_movements WHERE serial_unit_id = $1", a.Id); got != "0" {
		t.Errorf("movements of the unit add up to %s", got)
	}
}

// TestSerialSales_UC18_ParallelSameUnit: five sellers ring up the same
// phone at once; one order goes through, the others are BR-11. The test
// holds the unit's lock until all of them wait, on it or behind it.
func TestSerialSales_UC18_ParallelSameUnit(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	shop, iphone, _, units := e.phoneShop(boss)
	a := units[0]

	ctx := context.Background()
	hold, err := e.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hold.Rollback(ctx) }()
	if _, err := hold.Exec(ctx, "SELECT 1 FROM serial_units WHERE id = $1 FOR UPDATE", a.Id); err != nil {
		t.Fatal(err)
	}
	done := make(chan []response)
	go func() {
		done <- parallel(5, func(int) response {
			return e.postOrder(boss, shop, orderBody(nil, []map[string]any{transferPaid(21000000)}, unitLine(iphone, a.Id)))
		})
	}()
	// The first waits on the unit, holding the day's order number; the
	// others wait on that number (M4 Q11).
	e.waitForLockWaiters(ctx, 1, "FROM serial_units")
	e.waitForLockWaiters(ctx, min(5, int(e.d.App.Config().MaxConns))-1, "sales_order_counters")
	if err := hold.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	codes := map[int]int{}
	for _, r := range <-done {
		codes[r.Code]++
	}
	if codes[http.StatusCreated] != 1 || codes[http.StatusConflict] != 4 {
		t.Errorf("parallel sales: %v", codes)
	}
	if got := e.scalar("SELECT concat(count(*), ' ', (SELECT count(*) FROM stock_movements WHERE serial_unit_id = $1 AND type = 'SALE')) FROM sales_orders",
		a.Id); got != "1 1" {
		t.Errorf("orders, sale movements = %s", got)
	}
}
