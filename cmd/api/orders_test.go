package main

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/httpapi"
)

// orderLine is one line of the till: a product, a decimal quantity and the
// price the till shows.
func orderLine(p httpapi.Product, quantity string, price int64) map[string]any {
	return map[string]any{"productId": p.Id, "quantity": quantity, "unitPrice": price}
}

func cashPaid(amount, tendered int64) map[string]any {
	return map[string]any{"method": "CASH", "amount": amount, "tendered": tendered}
}

func orderBody(extra map[string]any, payments []map[string]any, lines ...map[string]any) map[string]any {
	body := map[string]any{"id": kernel.NewID(), "lines": lines, "payments": payments}
	for k, v := range extra {
		body[k] = v
	}
	return body
}

func (e *env) postOrder(p person, st httpapi.Store, body map[string]any) response {
	e.t.Helper()
	return e.do("POST", storePath(st, "/orders"), p.token, body)
}

func (e *env) sell(p person, st httpapi.Store, body map[string]any) httpapi.Order {
	e.t.Helper()
	r := e.postOrder(p, st, body)
	r.want(http.StatusCreated, "")
	return decode[httpapi.Order](e.t, r)
}

func (e *env) getOrder(p person, st httpapi.Store, id uuid.UUID) response {
	e.t.Helper()
	return e.do("GET", storePath(st, "/orders/"+id.String()), p.token, nil)
}

// bakery returns a bakery with "Bánh mì" at 15.000, 10 received at 9.000
// each, and "Phí ship" at 10.000 that keeps no stock.
func (e *env) bakery(boss person) (httpapi.Store, httpapi.Product, httpapi.Product) {
	e.t.Helper()
	st := e.newStore(boss, "fnb.bakery")
	bread := e.newProduct(boss, st, milkInput(map[string]any{"name": "Bánh mì", "unit": "cái", "sellPrice": 15000,
		"isSellable": true, "minStock": nil}))
	ship := e.newProduct(boss, st, milkInput(map[string]any{"name": "Phí ship", "unit": "lần", "sellPrice": 10000,
		"isSellable": true, "stockTracking": "NONE", "minStock": nil}))
	e.receive(boss, st, receiptBody(nil, receiptLine(bread, "10", 90000)))
	return st, bread, ship
}

// nothingSold fails if any order, stock sale or order number was recorded.
func (e *env) nothingSold() {
	e.t.Helper()
	if got := e.scalar(`SELECT concat((SELECT count(*) FROM sales_orders), (SELECT count(*) FROM sales_order_lines),
		(SELECT count(*) FROM sales_payments), (SELECT count(*) FROM stock_movements WHERE type = 'SALE'),
		(SELECT count(*) FROM sales_order_counters))`); got != "00000" {
		e.t.Errorf("refused orders left rows: %s", got)
	}
}

func TestOrders_UC16_CashSale(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, bread, _ := e.bakery(boss)
	e.exec("UPDATE stores SET address = 'Số 1 Hàng Bông', phone = '0912345678' WHERE id = $1", st.Id)

	o := e.sell(boss, st, orderBody(map[string]any{"note": " ít bơ "}, []map[string]any{cashPaid(30000, 50000)},
		orderLine(bread, "2", 15000)))
	if o.Status != httpapi.OrderStatusCOMPLETED || o.Number != "261201-001" || o.BusinessDate.String() != "2026-12-01" ||
		o.Subtotal != 30000 || o.Total != 30000 || o.DiscountAmount != 0 || o.Discount.Type != httpapi.DiscountTypeNONE ||
		o.Note != "ít bơ" || o.SellerName != "Nguyễn Văn A" || o.CreatedBy.String() != boss.id || o.Reversal != nil ||
		o.CompletedAt == nil || !o.CompletedAt.Equal(e.clock.t) {
		t.Fatalf("order = %+v", o)
	}
	if o.Store != (httpapi.OrderStore{Name: st.Name, Address: "Số 1 Hàng Bông", Phone: "0912345678"}) {
		t.Errorf("store header = %+v", o.Store)
	}
	want := httpapi.OrderLine{LineNo: 1, ProductId: bread.Id, ProductName: "Bánh mì", Unit: "cái", Quantity: "2",
		UnitPrice: 15000, LineTotal: 30000, Options: []httpapi.OrderLineOption{}}
	if len(o.Lines) != 1 || !reflect.DeepEqual(o.Lines[0], want) {
		t.Errorf("lines = %+v", o.Lines)
	}
	if len(o.Payments) != 1 || o.Payments[0].Method != httpapi.SalePaymentMethodCASH || o.Payments[0].Amount != 30000 ||
		*o.Payments[0].Tendered != 50000 || o.Payments[0].Change != 20000 || o.Payments[0].AccountName != nil {
		t.Errorf("payments = %+v", o.Payments)
	}
	// The response carries no cost (UC-16: the till never shows it).
	if strings.Contains(e.getOrder(boss, st, o.Id).Body.String(), "ost") {
		t.Error("order shows a cost")
	}

	// BR-10, BR-37: stock 8, one SALE movement at the average cost.
	if got := e.stockOf(bread); got != "8000 9000" {
		t.Errorf("stock = %s", got)
	}
	if got := e.scalar(`SELECT string_agg(concat(type, ' ', quantity_delta, ' ', unit_cost, ' ', ref_type, ' ', ref_id = $2::uuid), ',')
		FROM stock_movements WHERE product_id = $1 AND type = 'SALE'`, bread.Id, o.Id); got != "SALE -2000 9000 sales_order t" {
		t.Errorf("movement = %s", got)
	}
	if got := e.scalar(`SELECT concat(unit_cost, ' ', cost_missing) FROM sales_order_lines WHERE order_id = $1`, o.Id); got != "9000 f" {
		t.Errorf("BR-10 cost snapshot = %s", got)
	}
	if got := e.scalar("SELECT has_transactions FROM products WHERE id = $1", bread.Id) + e.scalar(
		"SELECT has_transactions FROM stores WHERE id = $1", st.Id); got != "truetrue" {
		t.Errorf("BR-04/06 marks = %s", got)
	}

	// The detail returns the same order.
	r := e.getOrder(boss, st, o.Id)
	r.want(http.StatusOK, "")
	if got := decode[httpapi.Order](t, r); got.Number != o.Number || got.Payments[0].Change != 20000 || !reflect.DeepEqual(got.Lines[0], want) {
		t.Errorf("detail = %+v", got)
	}
}

// TestOrders_BR25_Q11_Numbers: numbers follow the Vietnam business day and
// count again each day.
func TestOrders_BR25_Q11_Numbers(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, _, ship := e.bakery(boss)
	sell := func() httpapi.Order {
		return e.sell(boss, st, orderBody(nil, []map[string]any{cashPaid(10000, 10000)}, orderLine(ship, "1", 10000)))
	}
	e.clock.advance(8*time.Hour + 30*time.Minute) // 16:30 UTC, 23:30 in Vietnam
	if a, b := sell(), sell(); a.Number != "261201-001" || b.Number != "261201-002" || a.BusinessDate.String() != "2026-12-01" {
		t.Errorf("numbers %s %s on %s", a.Number, b.Number, a.BusinessDate)
	}
	// A refused order gives no number away.
	e.postOrder(boss, st, orderBody(nil, []map[string]any{cashPaid(1, 1)}, orderLine(ship, "1", 10000))).
		want(http.StatusUnprocessableEntity, "BR-18")
	e.clock.advance(30 * time.Minute) // 17:00 UTC is 2 December in Vietnam
	if c := sell(); c.Number != "261202-001" || c.BusinessDate.String() != "2026-12-02" {
		t.Errorf("next day: %s on %s", c.Number, c.BusinessDate)
	}
	other := e.newStore(boss, "fnb.milk_tea")
	tea := e.newProduct(boss, other, milkInput(map[string]any{"name": "Trà", "unit": "ly", "sellPrice": 1, "isSellable": true,
		"stockTracking": "NONE", "minStock": nil}))
	if o := e.sell(boss, other, orderBody(nil, []map[string]any{cashPaid(1, 1)}, orderLine(tea, "1", 1))); o.Number != "261202-001" {
		t.Errorf("other store: %s", o.Number)
	}
}

// TestOrders_BR17_Resend: the same order sent again, or many times at once,
// is recorded once.
func TestOrders_BR17_Resend(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, bread, _ := e.bakery(boss)
	body := orderBody(nil, []map[string]any{cashPaid(15000, 20000)}, orderLine(bread, "1", 15000))
	first := e.postOrder(boss, st, body)
	first.want(http.StatusCreated, "")
	again := e.postOrder(boss, st, body)
	again.want(http.StatusOK, "")
	if again.Body.String() != first.Body.String() {
		t.Errorf("resend = %s, want %s", again.Body, first.Body)
	}
	// "1.000" is the same quantity: still the same order.
	body["lines"] = []map[string]any{orderLine(bread, "1.000", 15000)}
	e.postOrder(boss, st, body).want(http.StatusOK, "")
	// Other content under the same id is refused (Q7).
	body["payments"] = []map[string]any{cashPaid(15000, 15000)}
	e.postOrder(boss, st, body).want(http.StatusConflict, "DOCUMENT_ID_TAKEN")
	if got := e.stockOf(bread) + " " + e.scalar("SELECT count(*) FROM sales_orders"); got != "9000 9000 1" {
		t.Errorf("stock and orders %s", got)
	}

	// 20 copies at once, as a flaky network might send (BR-17). The order
	// takes all the stock left, so a copy that reached the stock after the
	// first committed would be refused with BR-13 instead of answered.
	e.blockNegativeStock(boss, st)
	body = orderBody(nil, []map[string]any{cashPaid(135000, 135000)}, orderLine(bread, "9", 15000))
	codes := map[int]int{}
	var created string
	for _, r := range parallel(20, func(int) response { return e.postOrder(boss, st, body) }) {
		codes[r.Code]++
		if r.Code == http.StatusCreated {
			created = r.Body.String()
		}
	}
	if codes[http.StatusCreated] != 1 || codes[http.StatusOK] != 19 {
		t.Errorf("parallel: %v", codes)
	}
	if got := e.stockOf(bread) + " " + e.scalar("SELECT count(*) FROM sales_orders") + " " +
		e.scalar("SELECT last_no FROM sales_order_counters"); got != "0 9000 2 2" {
		t.Errorf("parallel: stock, orders, last number %s", got)
	}
	if again := e.postOrder(boss, st, body); again.Body.String() != created {
		t.Errorf("resend after the race = %s, want %s", again.Body, created)
	}

	// The id of another store's order is not reused.
	other := e.newStore(boss, "fnb.milk_tea")
	tea := e.newProduct(boss, other, milkInput(map[string]any{"name": "Trà", "unit": "ly", "sellPrice": 15000, "isSellable": true,
		"stockTracking": "NONE", "minStock": nil}))
	body["lines"] = []map[string]any{orderLine(tea, "9", 15000)}
	e.postOrder(boss, other, body).want(http.StatusConflict, "DOCUMENT_ID_TAKEN")
}

// TestOrders_BR13_Blocked: a store that refuses to sell without stock
// records nothing and names the short line.
func TestOrders_BR13_Blocked(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, bread, ship := e.bakery(boss)
	e.blockNegativeStock(boss, st)
	r := e.postOrder(boss, st, orderBody(nil, []map[string]any{cashPaid(175000, 175000)},
		orderLine(ship, "1", 10000), orderLine(bread, "11", 15000)))
	r.want(http.StatusConflict, "BR-13")
	if !strings.Contains(r.Body.String(), `"field":"lines[1].quantity"`) || !strings.Contains(r.Body.String(), "Tồn còn: 10") {
		t.Errorf("BR-13 fields: %s", r.Body)
	}
	if got := e.stockOf(bread); got != "10000 9000" {
		t.Errorf("stock = %s", got)
	}
	e.nothingSold()
}

// TestOrders_BR28_Q3_Costs: a product never received sells at cost 0,
// flagged; a product without stock costs 0 unflagged and moves no stock.
func TestOrders_BR28_Q3_Costs(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, _, ship := e.bakery(boss)
	cake := e.newProduct(boss, st, milkInput(map[string]any{"name": "Bánh kem", "unit": "cái", "sellPrice": 200000,
		"isSellable": true, "minStock": nil}))
	o := e.sell(boss, st, orderBody(nil, []map[string]any{cashPaid(210000, 210000)}, orderLine(cake, "1", 200000),
		orderLine(ship, "1", 10000)))
	if got := e.scalar(`SELECT string_agg(concat(product_name, ' ', unit_cost, ' ', cost_missing), ',' ORDER BY line_no)
		FROM sales_order_lines WHERE order_id = $1`, o.Id); got != "Bánh kem 0 t,Phí ship 0 f" {
		t.Errorf("costs = %s", got)
	}
	if got := e.scalar("SELECT count(*) FROM stock_movements WHERE product_id = $1", ship.Id); got != "0" {
		t.Errorf("Q3: %s movements for a NONE product", got)
	}
	if got := e.stockOf(cake); got != "-1000 none" {
		t.Errorf("cake stock = %s", got)
	}
}

// TestOrders_BR10_BR16_Snapshots: renaming or repricing a product leaves
// sold orders as they were.
func TestOrders_BR10_BR16_Snapshots(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, bread, _ := e.bakery(boss)
	o := e.sell(boss, st, orderBody(nil, []map[string]any{cashPaid(15000, 15000)}, orderLine(bread, "1", 15000)))
	e.do("PUT", storePath(st, "/products/"+bread.Id.String()), boss.token, milkInput(map[string]any{"name": "Bánh mì que",
		"unit": "cái", "sellPrice": 18000, "isSellable": true, "minStock": nil})).want(http.StatusOK, "")
	e.receive(boss, st, receiptBody(nil, receiptLine(bread, "9", 135000)))
	got := decode[httpapi.Order](t, e.getOrder(boss, st, o.Id))
	if got.Lines[0].ProductName != "Bánh mì" || got.Lines[0].UnitPrice != 15000 || got.Total != 15000 {
		t.Errorf("BR-16 snapshot = %+v", got.Lines[0])
	}
	if c := e.scalar("SELECT unit_cost FROM sales_order_lines WHERE order_id = $1", o.Id); c != "9000" {
		t.Errorf("BR-10 cost snapshot = %s", c)
	}
}

// TestOrders_Q1_PriceChanged: a price that moved since the till loaded is
// refused with the new price, and nothing is recorded.
func TestOrders_Q1_PriceChanged(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, bread, ship := e.bakery(boss)
	r := e.postOrder(boss, st, orderBody(nil, []map[string]any{cashPaid(24000, 30000)}, orderLine(ship, "1", 10000),
		orderLine(bread, "1", 14000)))
	r.want(http.StatusConflict, "PRICE_CHANGED")
	if !strings.Contains(r.Body.String(), `{"field":"lines[1].unitPrice","message":"Giá mới: 15000"}`) {
		t.Errorf("fields: %s", r.Body)
	}
	e.nothingSold()
}

// TestOrders_Q8_DiscountCap: staff discount up to the store's cap,
// managers up to the subtotal; percentages round half up (BR-33).
func TestOrders_Q8_DiscountCap(t *testing.T) {
	e := newEnv(t)
	boss, staff, manager := e.person(phone), e.person("0902222222"), e.person("0903333333")
	st, bread, _ := e.bakery(boss)
	e.member(staff, boss.household, st.Id, "STAFF")
	e.member(manager, boss.household, st.Id, "MANAGER")
	discounted := func(d map[string]any, total int64) map[string]any {
		return orderBody(map[string]any{"discount": d}, []map[string]any{cashPaid(total, total)}, orderLine(bread, "2", 15000))
	}
	amount := func(v int64) map[string]any { return map[string]any{"type": "AMOUNT", "value": v} }
	percent := func(v int64) map[string]any { return map[string]any{"type": "PERCENT", "value": v} }

	// The default cap is 0 %.
	r := e.postOrder(staff, st, discounted(amount(5000), 25000))
	r.want(http.StatusForbidden, "DISCOUNT_CAP")
	if !strings.Contains(r.Body.String(), "0%") {
		t.Errorf("cap not named: %s", r.Body)
	}
	e.do("PATCH", "/stores/"+st.Id.String(), boss.token, map[string]any{"staffDiscountCapPercent": 10}).want(http.StatusOK, "")
	if o := e.sell(staff, st, discounted(percent(10), 27000)); o.DiscountAmount != 3000 || o.Total != 27000 {
		t.Errorf("staff 10%% = %+v", o)
	}
	e.postOrder(staff, st, discounted(amount(3001), 26999)).want(http.StatusForbidden, "DISCOUNT_CAP")
	if o := e.sell(manager, st, discounted(amount(29000), 1000)); o.Total != 1000 {
		t.Errorf("manager = %+v", o)
	}
	// BR-33: 2 × 15.000 less 15 % is 25.500.
	if o := e.sell(boss, st, discounted(percent(15), 25500)); o.DiscountAmount != 4500 {
		t.Errorf("owner 15%% = %+v", o)
	}
}

// TestOrders_TAX02_Q4_SplitPayments: transfer plus cash, and where a
// transfer must say which account it went to.
func TestOrders_TAX02_Q4_SplitPayments(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, bread, ship := e.bakery(boss)
	lines := []map[string]any{orderLine(bread, "5", 15000), orderLine(ship, "1", 10000)}
	transfer := func(account any, amount int64) map[string]any {
		p := map[string]any{"method": "BANK_TRANSFER", "amount": amount}
		if account != nil {
			p["accountId"] = account
		}
		return p
	}
	// No bank account yet: a transfer needs none.
	e.sell(boss, st, orderBody(nil, []map[string]any{transfer(nil, 85000)}, lines...))

	bank := e.bankAccount(boss, st, "VCB", "0123456789")
	wantField(t, e.postOrder(boss, st, orderBody(nil, []map[string]any{transfer(nil, 85000)}, lines...)), "payments[0].accountId")
	o := e.sell(boss, st, orderBody(nil, []map[string]any{transfer(bank, 50000), cashPaid(35000, 40000)}, lines...))
	p := o.Payments
	if len(p) != 2 || *p[0].AccountId != bank || *p[0].AccountName != "VCB" || *p[0].AccountLast4 != "6789" ||
		p[0].Change != 0 || p[1].Method != httpapi.SalePaymentMethodCASH || p[1].Change != 5000 {
		t.Errorf("payments = %+v", p)
	}
	// An account of another kind, of another store's entity, or no longer in use.
	wantField(t, e.postOrder(boss, st, orderBody(nil, []map[string]any{{"method": "EWALLET", "accountId": bank, "amount": 85000}},
		lines...)), "payments[0].accountId")
	other := e.newStore(boss, "fnb.milk_tea")
	otherBank := e.bankAccount(boss, other, "ACB", "999999")
	wantField(t, e.postOrder(boss, st, orderBody(nil, []map[string]any{transfer(otherBank, 85000)}, lines...)), "payments[0].accountId")
	e.exec("UPDATE entity_bank_accounts SET status = 'INACTIVE' WHERE id = $1", bank)
	wantField(t, e.postOrder(boss, st, orderBody(nil, []map[string]any{transfer(bank, 85000)}, lines...)), "payments[0].accountId")
	// The old order still names the account it was paid into.
	if got := decode[httpapi.Order](t, e.getOrder(boss, st, o.Id)); *got.Payments[0].AccountName != "VCB" {
		t.Errorf("inactive account name = %+v", got.Payments[0])
	}
}

// TestOrders_UC16_Refused: what a sale may not be, recording nothing.
func TestOrders_UC16_Refused(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, bread, ship := e.bakery(boss)
	cash := []map[string]any{cashPaid(15000, 15000)}
	flour := e.newProduct(boss, st, milkInput(map[string]any{"name": "Bột mì", "unit": "kg"})) // not for sale
	other := e.newStore(boss, "fnb.milk_tea")
	tea := e.newProduct(boss, other, milkInput(map[string]any{"name": "Trà", "unit": "ly", "sellPrice": 15000, "isSellable": true,
		"stockTracking": "NONE", "minStock": nil}))
	shop := e.newStore(boss, "serial.phone")
	iphone := e.newProduct(boss, shop, milkInput(map[string]any{"name": "iPhone", "unit": "cái", "sellPrice": 15000,
		"isSellable": true, "stockTracking": "SERIAL", "minStock": nil}))

	wantField(t, e.postOrder(boss, st, orderBody(nil, cash, orderLine(flour, "1", 0))), "lines[0].productId")
	wantField(t, e.postOrder(boss, st, orderBody(nil, cash, orderLine(tea, "1", 15000))), "lines[0].productId")
	// M6: a serial product is sold by the unit (UC-18).
	wantField(t, e.postOrder(boss, shop, orderBody(nil, cash, orderLine(iphone, "1", 15000))), "lines[0].serialUnitId")
	wantField(t, e.postOrder(boss, st, orderBody(map[string]any{"id": uuid.New()}, cash, orderLine(bread, "1", 15000))), "id")
	wantField(t, e.postOrder(boss, st, orderBody(nil, cash, orderLine(bread, "0.0005", 15000))), "lines[0].quantity")
	wantField(t, e.postOrder(boss, st, orderBody(nil, cash, orderLine(bread, "1", 15000), orderLine(bread, "1", 15000))),
		"lines[1].productId")
	wantField(t, e.postOrder(boss, st, orderBody(nil, []map[string]any{{"method": "CHEQUE", "amount": 15000}},
		orderLine(bread, "1", 15000))), "payments[0].method")
	wantField(t, e.postOrder(boss, st, orderBody(nil, []map[string]any{cashPaid(15000, 10000)}, orderLine(bread, "1", 15000))),
		"payments[0].tendered")
	// M6: a DEPOSIT payment names its deposit (UC-19).
	wantField(t, e.postOrder(boss, st, orderBody(nil, []map[string]any{{"method": "DEPOSIT", "amount": 15000}},
		orderLine(bread, "1", 15000))), "payments[0].depositId")
	wantField(t, e.postOrder(boss, st, orderBody(map[string]any{"discount": map[string]any{"type": "HALF", "value": 1}}, cash,
		orderLine(bread, "1", 15000))), "discount.type")
	e.postOrder(boss, st, orderBody(nil, []map[string]any{{"method": "DEBT", "amount": 15000}}, orderLine(bread, "1", 15000))).
		want(http.StatusUnprocessableEntity, "BR-19")
	e.postOrder(boss, st, orderBody(nil, []map[string]any{cashPaid(10000, 10000)}, orderLine(ship, "1", 10000),
		orderLine(bread, "1", 15000))).want(http.StatusUnprocessableEntity, "BR-18")

	stranger := e.person("0904444444")
	e.postOrder(stranger, st, orderBody(nil, cash, orderLine(bread, "1", 15000))).want(http.StatusForbidden, "FORBIDDEN")

	// A product no longer on sale, though still marked sellable.
	e.exec("UPDATE products SET status = 'DISCONTINUED' WHERE id = $1", bread.Id)
	wantField(t, e.postOrder(boss, st, orderBody(nil, cash, orderLine(bread, "1", 15000))), "lines[0].productId")

	// BR-05: a suspended store sells nothing, not even what keeps no stock.
	e.do("POST", storePath(st, "/suspend"), boss.token, nil).want(http.StatusOK, "")
	e.postOrder(boss, st, orderBody(nil, []map[string]any{cashPaid(10000, 10000)}, orderLine(ship, "1", 10000))).
		want(http.StatusConflict, "STORE_SUSPENDED")

	e.nothingSold()
}

// TestOrders_Q2_UC04_WhoSeesWhat: staff see only their own orders; an order
// still names its seller after the seller left.
func TestOrders_Q2_UC04_WhoSeesWhat(t *testing.T) {
	e := newEnv(t)
	boss, staff, manager := e.person(phone), e.person("0902222222"), e.person("0903333333")
	st, _, ship := e.bakery(boss)
	e.member(staff, boss.household, st.Id, "STAFF")
	e.member(manager, boss.household, st.Id, "MANAGER")
	body := func() map[string]any {
		return orderBody(nil, []map[string]any{cashPaid(10000, 10000)}, orderLine(ship, "1", 10000))
	}
	mine, theirs := e.sell(staff, st, body()), e.sell(manager, st, body())

	e.getOrder(staff, st, mine.Id).want(http.StatusOK, "")
	e.getOrder(staff, st, theirs.Id).want(http.StatusNotFound, "ORDER_NOT_FOUND")
	e.getOrder(manager, st, mine.Id).want(http.StatusOK, "")
	e.getOrder(boss, st, kernel.NewID()).want(http.StatusNotFound, "ORDER_NOT_FOUND")
	other := e.newStore(boss, "fnb.milk_tea")
	e.getOrder(boss, other, mine.Id).want(http.StatusNotFound, "ORDER_NOT_FOUND")
	e.getOrder(e.person("0904444444"), st, mine.Id).want(http.StatusForbidden, "FORBIDDEN")

	e.do("DELETE", "/households/"+boss.household+"/members/"+staff.id, boss.token, nil).want(http.StatusNoContent, "")
	if got := decode[httpapi.Order](t, e.getOrder(boss, st, mine.Id)); got.SellerName == "" || got.SellerName != mine.SellerName {
		t.Errorf("UC-04: seller %q after removal, %q before", got.SellerName, mine.SellerName)
	}
}

func (e *env) cancel(p person, st httpapi.Store, id uuid.UUID, reason string) response {
	e.t.Helper()
	return e.do("POST", storePath(st, "/orders/"+id.String()+"/cancel"), p.token, map[string]any{"reason": reason})
}

// orderRows is everything stored of an order but its cancellation columns,
// to show that cancelling changes nothing else (BR-15).
func (e *env) orderRows(id uuid.UUID) string {
	e.t.Helper()
	return e.scalar(`SELECT concat(
		(SELECT row(number, business_date, subtotal, discount_amount, total, note, request_hash, created_by, created_at, completed_at)::text
			FROM sales_orders WHERE id = $1),
		(SELECT string_agg(l::text, ';' ORDER BY line_no) FROM sales_order_lines l WHERE order_id = $1),
		(SELECT string_agg(p::text, ';' ORDER BY payment_no) FROM sales_payments p WHERE order_id = $1))`, id)
}

// TestOrders_UC20_Cancel: cancelling on 2 December an order of 1 December
// reverses it on the 2nd, puts the bread back at its sold cost and leaves
// the order otherwise as it was (BR-15, BR-29).
func TestOrders_UC20_Cancel(t *testing.T) {
	e := newEnv(t)
	boss, manager, staff := e.person(phone), e.person("0902222222"), e.person("0903333333")
	st, bread, ship := e.bakery(boss)
	e.member(manager, boss.household, st.Id, "MANAGER")
	e.member(staff, boss.household, st.Id, "STAFF")
	o := e.sell(manager, st, orderBody(map[string]any{"discount": map[string]any{"type": "AMOUNT", "value": 5000}},
		[]map[string]any{cashPaid(35000, 50000)}, orderLine(bread, "2", 15000), orderLine(ship, "1", 10000)))
	before := e.orderRows(o.Id)

	// The average cost moves before the cancellation; the bread goes back at 9.000.
	e.receive(boss, st, receiptBody(nil, receiptLine(bread, "8", 120000)))
	e.clock.advance(24 * time.Hour)
	e.cancel(staff, st, o.Id, "Khách đổi ý").want(http.StatusForbidden, "FORBIDDEN")
	r := e.cancel(manager, st, o.Id, "  Khách đổi ý ")
	r.want(http.StatusOK, "")
	got := decode[httpapi.Order](t, r)
	if got.Status != httpapi.OrderStatusCANCELLED || got.Reversal == nil || got.Reversal.Reason != "Khách đổi ý" || got.Reversal.Total != 35000 ||
		!got.Reversal.CancelledAt.Equal(e.clock.t) || got.Reversal.CancelledByName == "" || got.Total != 35000 || got.Number != o.Number {
		t.Fatalf("cancelled = %+v, reversal %+v", got, got.Reversal)
	}
	if after := e.orderRows(o.Id); after != before {
		t.Errorf("BR-15: order changed\nbefore %s\nafter  %s", before, after)
	}
	if got := e.scalar(`SELECT concat(r.total, ' ', (r.created_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date, ' ', r.created_by = $2::uuid, ' ',
		(SELECT string_agg(concat(line_no, ':', quantity, ':', amount, ':', unit_cost), ',' ORDER BY line_no) FROM sales_reversal_lines WHERE reversal_id = r.id))
		FROM sales_reversals r WHERE order_id = $1`, o.Id, manager.id); got != "35000 2026-12-02 t 1:2000:30000:9000,2:1000:10000:0" {
		t.Errorf("BR-29 reversal = %s", got)
	}
	// 10 − 2 + 8 + 2 = 18; (8 × 9.000 + 120.000) / 16 = 12.000, which the return does not move.
	if got := e.stockOf(bread); got != "18000 12000" {
		t.Errorf("stock = %s", got)
	}
	if got := e.scalar(`SELECT string_agg(concat(type, ' ', quantity_delta, ' ', unit_cost, ' ', ref_type), ',' ORDER BY occurred_at)
		FROM stock_movements WHERE type = 'SALE_REVERSAL'`); got != "SALE_REVERSAL 2000 9000 sales_reversal" {
		t.Errorf("movements = %s (Q3: none for the delivery fee)", got)
	}
	if got := e.scalar(`SELECT concat(action, ' ', actor_id = $2::uuid, ' ', reason, ' ', before->>'status', ' ', after->>'status')
		FROM audit_logs WHERE target_id = $1`, o.Id, manager.id); got != "sales_order.cancelled t Khách đổi ý COMPLETED CANCELLED" {
		t.Errorf("BR-26 audit = %s", got)
	}

	// Once is enough (Q12), and nothing changes the second time.
	e.cancel(boss, st, o.Id, "Lần hai").want(http.StatusConflict, "ORDER_NOT_COMPLETED")
	if got := e.scalar("SELECT count(*) FROM sales_reversals") + " " + e.stockOf(bread); got != "1 18000 12000" {
		t.Errorf("second cancel: %s", got)
	}
}

// TestOrders_Q12_CancelRace: cancellations sent at once cancel once. The
// test holds the bread's stock row until as many as can run at once are
// waiting on a lock, so they truly overlap: with the order locked first,
// one cancels and the others find it cancelled; without that lock they
// would all read it as completed. The pool has max(4, CPUs) connections,
// so on a 4-CPU runner only 4 run at once and the rest wait for one.
func TestOrders_Q12_CancelRace(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, bread, _ := e.bakery(boss)
	o := e.sell(boss, st, orderBody(nil, []map[string]any{cashPaid(30000, 30000)}, orderLine(bread, "2", 15000)))

	ctx := context.Background()
	hold, err := e.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hold.Rollback(ctx) }()
	if _, err := hold.Exec(ctx, "SELECT 1 FROM stock_levels WHERE product_id = $1 FOR UPDATE", bread.Id); err != nil {
		t.Fatal(err)
	}
	done := make(chan []response)
	go func() { done <- parallel(10, func(int) response { return e.cancel(boss, st, o.Id, "Nhầm") }) }()
	want := min(10, int(e.d.App.Config().MaxConns))
	for waiting, start := 0, time.Now(); waiting < want; {
		if time.Since(start) > 10*time.Second {
			t.Fatalf("only %d of %d cancellations waiting on a lock", waiting, want)
		}
		time.Sleep(20 * time.Millisecond)
		if err := e.d.Owner.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
	}
	if err := hold.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	codes := map[int]int{}
	for _, r := range <-done {
		codes[r.Code]++
	}
	if codes[http.StatusOK] != 1 || codes[http.StatusConflict] != 9 {
		t.Errorf("parallel cancels: %v", codes)
	}
	if got := e.scalar("SELECT count(*) FROM sales_reversals") + " " + e.stockOf(bread) + " " +
		e.scalar("SELECT count(*) FROM audit_logs WHERE action = 'sales_order.cancelled'"); got != "1 10000 9000 1" {
		t.Errorf("reversals, stock, audits: %s", got)
	}
}

// TestOrders_UC20_Refused: what cannot be cancelled, changing nothing.
func TestOrders_UC20_Refused(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, bread, ship := e.bakery(boss)
	o := e.sell(boss, st, orderBody(nil, []map[string]any{cashPaid(15000, 15000)}, orderLine(bread, "1", 15000)))
	delivery := e.sell(boss, st, orderBody(nil, []map[string]any{cashPaid(10000, 10000)}, orderLine(ship, "1", 10000)))

	wantField(t, e.cancel(boss, st, o.Id, "   "), "reason")
	wantField(t, e.cancel(boss, st, o.Id, strings.Repeat("x", 501)), "reason")
	e.cancel(boss, st, kernel.NewID(), "x").want(http.StatusNotFound, "ORDER_NOT_FOUND")
	other := e.newStore(boss, "fnb.milk_tea")
	e.cancel(boss, other, o.Id, "x").want(http.StatusNotFound, "ORDER_NOT_FOUND")
	e.cancel(e.person("0904444444"), st, o.Id, "x").want(http.StatusForbidden, "FORBIDDEN")
	e.do("POST", storePath(st, "/suspend"), boss.token, nil).want(http.StatusOK, "")
	e.cancel(boss, st, o.Id, "x").want(http.StatusConflict, "STORE_SUSPENDED")
	// BR-05 also when no stock would move.
	e.cancel(boss, st, delivery.Id, "x").want(http.StatusConflict, "STORE_SUSPENDED")

	if got := e.scalar("SELECT concat(string_agg(DISTINCT status, ','), ' ', (SELECT count(*) FROM sales_reversals)) FROM sales_orders") + " " +
		e.stockOf(bread); got != "COMPLETED 0 9000 9000" {
		t.Errorf("refused cancels changed: %s", got)
	}
}

// TestOrders_Q16_List: one business day's orders, newest first, paged;
// staff see their own (Q2).
func TestOrders_Q16_List(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	st, _, ship := e.bakery(boss)
	e.member(staff, boss.household, st.Id, "STAFF")
	sell := func(p person) httpapi.Order {
		e.clock.advance(time.Minute)
		return e.sell(p, st, orderBody(nil, []map[string]any{cashPaid(10000, 10000)}, orderLine(ship, "1", 10000)))
	}
	a, b, c := sell(boss), sell(staff), sell(boss)
	e.cancel(boss, st, a.Id, "Nhầm").want(http.StatusOK, "")
	e.clock.advance(10 * time.Hour) // 18:03 UTC: still 1 December in UTC, 2 December in Vietnam
	d := sell(staff)

	list := func(p person, query string) httpapi.OrderPage {
		t.Helper()
		r := e.do("GET", storePath(st, "/orders"+query), p.token, nil)
		r.want(http.StatusOK, "")
		return decode[httpapi.OrderPage](t, r)
	}
	numbers := func(pg httpapi.OrderPage) string {
		var out []string
		for _, s := range pg.Items {
			out = append(out, s.Number+":"+string(s.Status))
		}
		return strings.Join(out, ",")
	}
	if got := numbers(list(boss, "")); got != d.Number+":COMPLETED" {
		t.Errorf("today = %s", got)
	}
	day1 := "?date=2026-12-01"
	if got := numbers(list(boss, day1)); got != c.Number+":COMPLETED,"+b.Number+":COMPLETED,"+a.Number+":CANCELLED" {
		t.Errorf("1 December = %s", got)
	}
	if got := numbers(list(boss, day1+"&status=CANCELLED")); got != a.Number+":CANCELLED" {
		t.Errorf("cancelled = %s", got)
	}
	if got := numbers(list(staff, day1)); got != b.Number+":COMPLETED" {
		t.Errorf("Q2 staff = %s", got)
	}
	first := list(boss, day1+"&limit=2")
	if len(first.Items) != 2 || first.NextCursor == nil || first.Items[0].SellerName == "" || first.Items[0].Total != 10000 {
		t.Fatalf("page 1 = %+v", first)
	}
	if got := numbers(list(boss, day1+"&limit=2&cursor="+first.NextCursor.String())); got != a.Number+":CANCELLED" {
		t.Errorf("page 2 = %s", got)
	}
	wantField(t, e.do("GET", storePath(st, "/orders?limit=101"), boss.token, nil), "limit")
	wantField(t, e.do("GET", storePath(st, "/orders?status=LOST"), boss.token, nil), "status")
	e.do("GET", storePath(st, "/orders"), e.person("0904444444").token, nil).want(http.StatusForbidden, "FORBIDDEN")
}
