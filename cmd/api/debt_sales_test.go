package main

import (
	"net/http"
	"testing"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/httpapi"
)

func debtPaid(amount int64) map[string]any {
	return map[string]any{"method": "DEBT", "amount": amount}
}

// receivableOf is the debt of an order as stored: store, customer, amounts,
// status, number and whether it is closed.
func (e *env) receivableOf(o httpapi.Order) string {
	e.t.Helper()
	return e.scalar(`SELECT coalesce((SELECT concat(original_amount, ' ', remaining_amount, ' ', status, ' ', order_number, ' ',
		closed_at IS NOT NULL) FROM receivables WHERE order_id = $1), 'none')`, o.Id)
}

func (e *env) debtSummary(p person, st httpapi.Store) httpapi.DebtSummary {
	e.t.Helper()
	r := e.do("GET", storePath(st, "/receivables/summary"), p.token, nil)
	r.want(http.StatusOK, "")
	return decode[httpapi.DebtSummary](e.t, r)
}

// TestDebtSales_BR19_Q1_SplitDebt: an order of 100.000 paid 30.000 in cash
// and 70.000 on credit to "Chị Lan", added at another store of the
// household (BR-20): one debt of 70.000 at the bakery, and the order keeps
// her name and phone as they were (M5 plan Q1, Q14).
func TestDebtSales_BR19_Q1_SplitDebt(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0903333333")
	st, bread, ship := e.bakery(boss)
	e.member(staff, boss.household, st.Id, "STAFF")
	tea := e.newStore(boss, "fnb.milk_tea")
	lan := e.newCustomer(boss, tea, "Chị Lan", "0912 345 678")

	body := orderBody(map[string]any{"customerId": lan.Id}, []map[string]any{cashPaid(30000, 50000), debtPaid(70000)},
		orderLine(bread, "6", 15000), orderLine(ship, "1", 10000))
	o := e.sell(staff, st, body)
	if c := o.Customer; c == nil || c.Id != lan.Id || c.Name != "Chị Lan" || c.Phone == nil || *c.Phone != "0912345678" ||
		o.Total != 100000 || len(o.Payments) != 2 || o.Payments[1].Method != httpapi.SalePaymentMethodDEBT ||
		o.Payments[1].Amount != 70000 || o.Payments[1].Change != 0 {
		t.Fatalf("order = %+v, customer %+v", o, o.Customer)
	}
	if got := e.receivableOf(o); got != "70000 70000 OPEN 261201-001 f" {
		t.Errorf("receivable = %s", got)
	}
	if got := e.scalar(`SELECT concat(store_id = $2::uuid, ' ', customer_id = $3::uuid) FROM receivables WHERE order_id = $1`,
		o.Id, st.Id, lan.Id); got != "t t" {
		t.Errorf("receivable store, customer = %s", got)
	}
	if got := e.scalar("SELECT has_transactions FROM customers WHERE id = $1", lan.Id); got != "true" {
		t.Errorf("customer marked = %s", got)
	}
	if s := e.debtSummary(boss, st); s.CustomerCount != 1 || s.Total != 70000 {
		t.Errorf("Q15 summary = %+v", s)
	}
	if s := e.debtSummary(boss, tea); s.CustomerCount != 0 || s.Total != 0 {
		t.Errorf("BR-21: the milk tea shop's summary = %+v", s)
	}

	// A resend is the same order and the same debt (BR-17).
	r := e.postOrder(staff, st, body)
	r.want(http.StatusOK, "")
	if got := e.scalar("SELECT count(*) FROM receivables"); got != "1" {
		t.Errorf("resend: %s receivables", got)
	}
	// The same id for another customer is another order.
	minh := e.newCustomer(boss, st, "Anh Minh", "")
	other := map[string]any{}
	for k, v := range body {
		other[k] = v
	}
	other["customerId"] = minh.Id
	e.postOrder(staff, st, other).want(http.StatusConflict, "DOCUMENT_ID_TAKEN")

	// Q14: renaming her later leaves the order as sold.
	e.do("PATCH", storePath(st, "/customers/"+lan.Id.String()), staff.token,
		map[string]any{"name": "Lan Nguyễn", "phone": "0913000111"}).want(http.StatusOK, "")
	if got := decode[httpapi.Order](t, e.getOrder(staff, st, o.Id)); got.Customer == nil || got.Customer.Name != "Chị Lan" ||
		*got.Customer.Phone != "0912345678" {
		t.Errorf("detail customer = %+v", got.Customer)
	}
	list := e.do("GET", storePath(st, "/orders?date=2026-12-01"), boss.token, nil)
	list.want(http.StatusOK, "")
	if page := decode[httpapi.OrderPage](t, list); len(page.Items) != 1 || page.Items[0].CustomerName == nil ||
		*page.Items[0].CustomerName != "Chị Lan" {
		t.Errorf("list = %+v", page.Items)
	}

	// A customer without a debt: named on the order, marked, no receivable.
	cash := e.sell(staff, st, orderBody(map[string]any{"customerId": minh.Id}, []map[string]any{cashPaid(15000, 15000)},
		orderLine(bread, "1", 15000)))
	if cash.Customer == nil || cash.Customer.Name != "Anh Minh" || cash.Customer.Phone != nil || e.receivableOf(cash) != "none" {
		t.Errorf("cash sale to a customer: %+v, %s", cash.Customer, e.receivableOf(cash))
	}
	if got := e.scalar("SELECT has_transactions FROM customers WHERE id = $1", minh.Id); got != "true" {
		t.Errorf("customer without debt marked = %s", got)
	}
	// And an order without a customer names none.
	if plain := e.sell(staff, st, orderBody(nil, []map[string]any{cashPaid(15000, 15000)}, orderLine(bread, "1", 15000))); plain.Customer != nil {
		t.Errorf("plain order customer = %+v", plain.Customer)
	}
}

// TestDebtSales_BR19_Refused: a debt without a customer, or a customer of
// no one in the household, records nothing.
func TestDebtSales_BR19_Refused(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, bread, _ := e.bakery(boss)
	elsewhere := e.person("0905555555")
	theirs := e.newCustomer(elsewhere, e.newStore(elsewhere, "fnb.bakery"), "Chị Hoa", "0912000000")

	r := e.postOrder(boss, st, orderBody(nil, []map[string]any{cashPaid(5000, 5000), debtPaid(10000)}, orderLine(bread, "1", 15000)))
	r.want(http.StatusUnprocessableEntity, "BR-19")
	if got := fieldNames(t, r); len(got) != 1 || got[0] != "payments[1].method" {
		t.Errorf("BR-19 fields = %v", got)
	}
	// A stale customer shows before a moved price: unitPrice 14.000 is wrong.
	for _, id := range []any{kernel.NewID(), theirs.Id} {
		r := e.postOrder(boss, st, orderBody(map[string]any{"customerId": id}, []map[string]any{debtPaid(14000)},
			orderLine(bread, "1", 14000)))
		r.want(http.StatusUnprocessableEntity, "CUSTOMER_NOT_FOUND")
		if got := fieldNames(t, r); len(got) != 1 || got[0] != "customerId" {
			t.Errorf("fields = %v", got)
		}
	}
	e.nothingSold()
	if got := e.scalar("SELECT count(*) FROM receivables"); got != "0" {
		t.Errorf("%s receivables", got)
	}
}

// TestDebtSales_UC20_Q9_Cancel: cancelling an order whose debt is untouched
// voids the debt with it; once part was collected the order stays, and so
// does everything else (M5 plan Q9).
func TestDebtSales_UC20_Q9_Cancel(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, bread, _ := e.bakery(boss)
	lan := e.newCustomer(boss, st, "Chị Lan", "0912345678")
	sellOnCredit := func() httpapi.Order {
		return e.sell(boss, st, orderBody(map[string]any{"customerId": lan.Id}, []map[string]any{cashPaid(10000, 10000), debtPaid(20000)},
			orderLine(bread, "2", 15000)))
	}

	untouched := sellOnCredit()
	e.cancel(boss, st, untouched.Id, "Khách trả hàng").want(http.StatusOK, "")
	if got := e.receivableOf(untouched); got != "20000 20000 VOIDED 261201-001 t" {
		t.Errorf("voided = %s", got)
	}
	if s := e.debtSummary(boss, st); s.CustomerCount != 0 || s.Total != 0 {
		t.Errorf("summary after void = %+v", s)
	}

	partly := sellOnCredit()
	e.exec("UPDATE receivables SET remaining_amount = 5000 WHERE order_id = $1", partly.Id) // a collection of 15.000
	stock := e.stockOf(bread)
	e.cancel(boss, st, partly.Id, "Khách trả hàng").want(http.StatusConflict, "DEBT_COLLECTED")
	if got := e.receivableOf(partly) + " " + e.scalar("SELECT status FROM sales_orders WHERE id = $1", partly.Id) + " " +
		e.scalar("SELECT count(*) FROM sales_reversals") + " " + e.stockOf(bread); got != "20000 5000 OPEN 261201-002 f COMPLETED 1 "+stock {
		t.Errorf("refused cancel changed: %s", got)
	}

	// An order to a customer without a debt cancels as any other.
	cash := e.sell(boss, st, orderBody(map[string]any{"customerId": lan.Id}, []map[string]any{cashPaid(15000, 15000)},
		orderLine(bread, "1", 15000)))
	e.cancel(boss, st, cash.Id, "Nhầm").want(http.StatusOK, "")
}
