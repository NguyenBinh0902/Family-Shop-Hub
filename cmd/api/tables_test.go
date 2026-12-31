package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/httpapi"
)

// restaurant is a restaurant with tables 1 to 3, a phở of 50.000 đ that
// takes 200 g of noodles (at 20 đ/g, 1.000 g in stock) and an iced tea of
// 5.000 đ.
type restaurant struct {
	st                   httpapi.Store
	tables               []httpapi.DiningTable
	noodles, pho, iceTea httpapi.Product
}

func (e *env) restaurant(boss person) restaurant {
	e.t.Helper()
	var s restaurant
	s.st = e.newStore(boss, "fnb.restaurant")
	for _, name := range []string{"Bàn 1", "Bàn 2", "Bàn 3"} {
		r := e.do("POST", storePath(s.st, "/tables"), boss.token, map[string]any{"name": name})
		r.want(http.StatusCreated, "")
		s.tables = append(s.tables, decode[httpapi.DiningTable](e.t, r))
	}
	s.noodles = e.newProduct(boss, s.st, milkInput(map[string]any{"name": "Bánh phở", "unit": "g"}))
	s.pho = e.newProduct(boss, s.st, drinkInput("Phở bò", 50000))
	s.iceTea = e.newProduct(boss, s.st, drinkInput("Trà đá", 5000))
	e.receive(boss, s.st, receiptBody(nil, receiptLine(s.noodles, "1000", 20000)))
	e.setRecipe(boss, s.st, s.pho, ingredient(s.noodles, "200")).want(http.StatusOK, "")
	return s
}

func openLine(p httpapi.Product, q string, price int64) map[string]any {
	return map[string]any{"productId": p.Id, "quantity": q, "unitPrice": price}
}

func savedLine(no int, p httpapi.Product, q string, price int64) map[string]any {
	l := openLine(p, q, price)
	l["lineNo"] = no
	return l
}

func (e *env) openAt(p person, s restaurant, table int, id uuid.UUID, lines ...map[string]any) response {
	e.t.Helper()
	return e.do("POST", storePath(s.st, "/open-orders"), p.token,
		map[string]any{"id": id, "tableId": s.tables[table-1].Id, "lines": lines})
}

func (e *env) open(p person, s restaurant, table int, lines ...map[string]any) httpapi.OpenOrder {
	e.t.Helper()
	r := e.openAt(p, s, table, kernel.NewID(), lines...)
	r.want(http.StatusCreated, "")
	return decode[httpapi.OpenOrder](e.t, r)
}

func (e *env) onOpen(p person, s restaurant, o httpapi.OpenOrder, action string, body map[string]any) response {
	e.t.Helper()
	if body == nil {
		body = map[string]any{}
	}
	body["version"] = o.Version
	path := "/open-orders/" + o.Id.String()
	if action != "" {
		path += "/" + action
	} else {
		return e.do("PUT", storePath(s.st, path), p.token, body)
	}
	return e.do("POST", storePath(s.st, path), p.token, body)
}

func (e *env) tableList(p person, s restaurant) []httpapi.DiningTable {
	e.t.Helper()
	r := e.do("GET", storePath(s.st, "/tables"), p.token, nil)
	r.want(http.StatusOK, "")
	return decode[[]httpapi.DiningTable](e.t, r)
}

// tableState shows each table as "name" or "name:total".
func tableState(tables []httpapi.DiningTable) string {
	var out []string
	for _, t := range tables {
		s := t.Name
		if t.OpenOrder != nil {
			s += ":" + itoa(int(t.OpenOrder.Total))
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}

// TestTables_UC17_Q10: managers keep the tables; a table with an open
// order stays in use.
func TestTables_UC17_Q10(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	s := e.restaurant(boss)
	e.member(staff, boss.household, s.st.Id, "STAFF")

	if got := tableState(e.tableList(staff, s)); got != "Bàn 1, Bàn 2, Bàn 3" {
		t.Errorf("tables = %s", got)
	}
	e.do("POST", storePath(s.st, "/tables"), staff.token, map[string]any{"name": "Bàn 4"}).want(http.StatusForbidden, "FORBIDDEN")
	e.do("GET", storePath(s.st, "/tables?includeArchived=true"), staff.token, nil).want(http.StatusForbidden, "FORBIDDEN")
	e.do("POST", storePath(s.st, "/tables"), boss.token, map[string]any{"name": "bàn 1"}).want(http.StatusConflict, "TABLE_NAME_TAKEN")
	wantField(t, e.do("POST", storePath(s.st, "/tables"), boss.token, map[string]any{"name": " "}), "name")

	table := func(i int) string { return storePath(s.st, "/tables/"+s.tables[i].Id.String()) }
	r := e.do("PATCH", table(1), boss.token, map[string]any{"name": "Sân vườn", "sortOrder": 9})
	r.want(http.StatusOK, "")
	if got := decode[httpapi.DiningTable](t, r); got.Name != "Sân vườn" || got.SortOrder != 9 {
		t.Errorf("renamed = %+v", got)
	}
	e.open(staff, s, 1, openLine(s.iceTea, "1", 5000))
	e.do("PATCH", table(0), boss.token, map[string]any{"archived": true}).want(http.StatusConflict, "TABLE_BUSY")
	e.do("PATCH", table(2), boss.token, map[string]any{"archived": true}).want(http.StatusOK, "")
	if got := tableState(e.tableList(staff, s)); got != "Bàn 1:5000, Sân vườn" {
		t.Errorf("tables = %s", got)
	}
	// An archived table takes no order, and its name is free again.
	e.openAt(staff, s, 3, kernel.NewID()).want(http.StatusNotFound, "TABLE_NOT_FOUND")
	e.do("POST", storePath(s.st, "/tables"), boss.token, map[string]any{"name": "Bàn 3"}).want(http.StatusCreated, "")
	e.do("PATCH", table(2), boss.token, map[string]any{"archived": false}).want(http.StatusConflict, "TABLE_NAME_TAKEN")

	milkTea := e.newStore(boss, "fnb.milk_tea")
	e.do("GET", storePath(milkTea, "/tables"), boss.token, nil).want(http.StatusNotFound, "CAPABILITY_MISSING")
}

// TestOpenOrders_UC17_BR35: a table order changes freely and takes no
// stock until it is paid, under its own id, at the prices saved.
func TestOpenOrders_UC17_BR35(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	s := e.restaurant(boss)
	e.member(staff, boss.household, s.st.Id, "STAFF")

	id := kernel.NewID()
	r := e.openAt(staff, s, 3, id, openLine(s.pho, "2", 50000))
	r.want(http.StatusCreated, "")
	o := decode[httpapi.OpenOrder](t, r)
	if o.Id != id || o.Version != 1 || o.Total != 100000 || *o.TableName != "Bàn 3" || o.Lines[0].ProductName != "Phở bò" {
		t.Errorf("opened = %+v", o)
	}
	// Q11: a resend, or another till opening the same table, shows it.
	for _, again := range []uuid.UUID{id, kernel.NewID()} {
		r := e.openAt(boss, s, 3, again, openLine(s.iceTea, "9", 5000))
		r.want(http.StatusOK, "")
		if got := decode[httpapi.OpenOrder](t, r); got.Id != id || len(got.Lines) != 1 {
			t.Errorf("again = %+v", got)
		}
	}

	r = e.onOpen(staff, s, o, "", map[string]any{"note": "Ít hành", "lines": []map[string]any{
		savedLine(1, s.pho, "2", 50000), openLine(s.iceTea, "1", 5000)}})
	r.want(http.StatusOK, "")
	o2 := decode[httpapi.OpenOrder](t, r)
	if o2.Version != 2 || o2.Total != 105000 || o2.Note != "Ít hành" || len(o2.Lines) != 2 {
		t.Errorf("BR-35 saved = %+v", o2)
	}
	if got := e.stockOf(s.noodles); got != "1000000 20" {
		t.Errorf("BR-35: stock = %s", got)
	}
	e.onOpen(boss, s, o, "", map[string]any{"lines": []map[string]any{}}).want(http.StatusConflict, "VERSION_CONFLICT")
	e.onOpen(boss, s, o2, "", map[string]any{"lines": []map[string]any{openLine(s.iceTea, "1", 4000)}}).want(http.StatusConflict, "PRICE_CHANGED")
	e.do("DELETE", storePath(s.st, "/products/"+s.iceTea.Id.String()), boss.token, nil).want(http.StatusConflict, "PRODUCT_IN_OPEN_ORDER")
	if got := tableState(e.tableList(staff, s)); got != "Bàn 1, Bàn 2, Bàn 3:105000" {
		t.Errorf("tables = %s", got)
	}

	r = e.onOpen(staff, s, o2, "complete", map[string]any{"payments": []map[string]any{cashPaid(105000, 200000)}})
	r.want(http.StatusCreated, "")
	paid := decode[httpapi.Order](t, r)
	if paid.Id != id || paid.Status != "COMPLETED" || paid.Total != 105000 || paid.Note != "" || paid.Payments[0].Change != 95000 {
		t.Errorf("UC-17 paid = %+v", paid)
	}
	if got := e.stockOf(s.noodles); got != "600000 20" {
		t.Errorf("BR-14 stock = %s", got)
	}
	if got := tableState(e.tableList(staff, s)); got != "Bàn 1, Bàn 2, Bàn 3" {
		t.Errorf("table not free: %s", got)
	}
	// A resend gives back the order paid; the open order is gone.
	r = e.onOpen(staff, s, o2, "complete", map[string]any{"payments": []map[string]any{cashPaid(105000, 200000)}})
	r.want(http.StatusOK, "")
	if got := decode[httpapi.Order](t, r); got.Id != id || got.Number != paid.Number {
		t.Errorf("resend = %+v", got)
	}
	e.do("GET", storePath(s.st, "/open-orders/"+id.String()), staff.token, nil).want(http.StatusNotFound, "OPEN_ORDER_NOT_FOUND")
	if got := e.scalar("SELECT concat(count(*), ' ', sum(unit_cost)) FROM sales_order_lines WHERE order_id = $1", id); got != "2 4000" {
		t.Errorf("lines = %s", got)
	}
	// ADR-0006: an id paid already does not open another order.
	e.openAt(staff, s, 1, id).want(http.StatusConflict, "DOCUMENT_ID_TAKEN")
}

// TestOpenOrders_UC17_MoveMergeSplit: move to a free table, merge table 3
// into table 1, split one phở off to pay on its own, delete the rest.
func TestOpenOrders_UC17_MoveMergeSplit(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	s := e.restaurant(boss)
	e.member(staff, boss.household, s.st.Id, "STAFF")
	one := e.open(staff, s, 1, openLine(s.pho, "2", 50000))
	two := e.open(staff, s, 2, openLine(s.pho, "1", 50000), openLine(s.iceTea, "1", 5000))

	e.onOpen(staff, s, two, "move", map[string]any{"tableId": s.tables[0].Id}).want(http.StatusConflict, "TABLE_TAKEN")
	r := e.onOpen(staff, s, two, "move", map[string]any{"tableId": s.tables[2].Id})
	r.want(http.StatusOK, "")
	three := decode[httpapi.OpenOrder](t, r)
	if *three.TableName != "Bàn 3" || three.Version != 2 {
		t.Errorf("moved = %+v", three)
	}

	e.onOpen(staff, s, one, "merge", map[string]any{"sourceOrderId": three.Id, "sourceVersion": 1}).want(http.StatusConflict, "VERSION_CONFLICT")
	r = e.onOpen(staff, s, one, "merge", map[string]any{"sourceOrderId": three.Id, "sourceVersion": three.Version})
	r.want(http.StatusOK, "")
	merged := decode[httpapi.OpenOrder](t, r)
	if len(merged.Lines) != 3 || merged.Total != 155000 || merged.Lines[2].ProductName != "Trà đá" {
		t.Errorf("merged = %+v", merged)
	}
	if got := tableState(e.tableList(staff, s)); got != "Bàn 1:155000, Bàn 2, Bàn 3" {
		t.Errorf("tables = %s", got)
	}

	splitID := kernel.NewID()
	r = e.onOpen(staff, s, merged, "split", map[string]any{"newOrderId": splitID, "lines": []map[string]any{{"lineNo": 1, "quantity": "1"}}})
	r.want(http.StatusCreated, "")
	res := decode[httpapi.OpenOrderSplitResult](t, r)
	if res.Order.Total != 105000 || res.Order.Lines[0].Quantity != "1" || res.Split.Id != splitID || res.Split.TableId != nil ||
		res.Split.Total != 50000 {
		t.Errorf("Q4 split = %+v", res)
	}
	r = e.do("GET", storePath(s.st, "/open-orders"), staff.token, nil)
	r.want(http.StatusOK, "")
	if list := decode[[]httpapi.OpenOrderSummary](t, r); len(list) != 2 || list[1].Id != splitID || list[1].TableId != nil || list[1].LineCount != 1 {
		t.Errorf("open orders = %+v", list)
	}
	e.onOpen(staff, s, res.Split, "complete", map[string]any{"payments": []map[string]any{cashPaid(50000, 50000)}}).want(http.StatusCreated, "")

	e.do("DELETE", storePath(s.st, "/open-orders/"+res.Order.Id.String()+"?version=1"), staff.token, nil).want(http.StatusConflict, "VERSION_CONFLICT")
	e.do("DELETE", storePath(s.st, "/open-orders/"+res.Order.Id.String()+"?version="+itoa(res.Order.Version)), staff.token, nil).
		want(http.StatusNoContent, "")
	if got := e.scalar(`SELECT concat(count(*), ' ', min(before->>'total'), ' ', min(jsonb_array_length(before->'lines')))
		FROM audit_logs WHERE action = 'open_order.deleted'`); got != "1 105000 3" {
		t.Errorf("Q11 audit = %s", got)
	}
	if got := e.scalar("SELECT concat((SELECT count(*) FROM open_orders), ' ', (SELECT count(*) FROM sales_orders))"); got != "0 1" {
		t.Errorf("orders = %s", got)
	}
	if got := e.stockOf(s.noodles); got != "800000 20" {
		t.Errorf("only the split took stock: %s", got)
	}
}

// TestOpenOrders_UC17_Concurrent: two tills opening one table make one
// order; two paying one order make one sale.
func TestOpenOrders_UC17_Concurrent(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	s := e.restaurant(boss)
	opened := parallel(8, func(int) response { return e.openAt(boss, s, 1, kernel.NewID(), openLine(s.pho, "1", 50000)) })
	codes := map[int]int{}
	for _, r := range opened {
		codes[r.Code]++
	}
	if codes[http.StatusCreated] != 1 || codes[http.StatusOK] != 7 || e.scalar("SELECT count(*) FROM open_orders") != "1" {
		t.Errorf("opened: %v", codes)
	}
	o := decode[httpapi.OpenOrder](t, opened[0])
	paid := parallel(4, func(int) response {
		return e.onOpen(boss, s, o, "complete", map[string]any{"payments": []map[string]any{cashPaid(50000, 50000)}})
	})
	codes = map[int]int{}
	for _, r := range paid {
		codes[r.Code]++
	}
	if codes[http.StatusCreated] != 1 || codes[http.StatusOK] != 3 {
		t.Errorf("paid: %v", codes)
	}
	if got := e.scalar("SELECT concat((SELECT count(*) FROM sales_orders), ' ', (SELECT count(*) FROM open_orders))"); got != "1 0" {
		t.Errorf("orders = %s", got)
	}
	if got := e.stockOf(s.noodles); got != "800000 20" {
		t.Errorf("stock taken once: %s", got)
	}
}

// TestStores_UC08_Q12_OpenOrders: a store with open orders is neither
// suspended nor closed; a suspended one takes no table order (BR-05).
func TestStores_UC08_Q12_OpenOrders(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	s := e.restaurant(boss)
	e.open(boss, s, 1, openLine(s.iceTea, "1", 5000))
	o := e.open(boss, s, 2)
	path := "/stores/" + s.st.Id.String()
	r := e.do("POST", path+"/suspend", boss.token, nil)
	r.want(http.StatusConflict, "OPEN_ORDERS_PENDING")
	if !strings.Contains(r.Body.String(), "còn 2 đơn mở") {
		t.Errorf("Q12 message: %s", r.Body)
	}
	e.do("POST", path+"/close", boss.token, map[string]any{"confirmName": s.st.Name}).want(http.StatusConflict, "OPEN_ORDERS_PENDING")

	e.do("DELETE", storePath(s.st, "/open-orders/"+o.Id.String()+"?version=1"), boss.token, nil).want(http.StatusNoContent, "")
	r = e.do("GET", storePath(s.st, "/open-orders"), boss.token, nil)
	first := decode[[]httpapi.OpenOrderSummary](t, r)[0]
	e.do("DELETE", storePath(s.st, "/open-orders/"+first.Id.String()+"?version=1"), boss.token, nil).want(http.StatusNoContent, "")
	e.do("POST", path+"/suspend", boss.token, nil).want(http.StatusOK, "")
	e.openAt(boss, s, 1, kernel.NewID()).want(http.StatusConflict, "STORE_SUSPENDED")
}

// TestOpenOrders_UC17_Checks: an option saved on an open order is used
// (Q5), a split takes no id paid already (ADR-0006), and the customer must
// exist.
func TestOpenOrders_UC17_Checks(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	s := e.restaurant(boss)
	r := e.do("POST", storePath(s.st, "/option-groups"), boss.token, map[string]any{"name": "Thêm", "selection": "SINGLE",
		"required": false, "options": []map[string]any{{"name": "Thêm bánh", "priceDelta": 10000}}})
	r.want(http.StatusCreated, "")
	extra := decode[httpapi.OptionGroup](t, r)
	e.do("PUT", storePath(s.st, "/products/"+s.pho.Id.String()+"/option-groups"), boss.token,
		map[string]any{"groupIds": []uuid.UUID{extra.Id}}).want(http.StatusOK, "")

	o := e.open(boss, s, 1, openLine(s.iceTea, "1", 5000))
	withExtra := openLine(s.pho, "1", 60000)
	withExtra["optionIds"] = []uuid.UUID{optionID(extra, "Thêm bánh")}
	r = e.onOpen(boss, s, o, "", map[string]any{"lines": []map[string]any{savedLine(1, s.iceTea, "1", 5000), withExtra}})
	r.want(http.StatusOK, "")
	o = decode[httpapi.OpenOrder](t, r)
	if o.Total != 65000 || o.Lines[1].Options[0].Name != "Thêm bánh" {
		t.Errorf("UC-10 on a table = %+v", o)
	}
	e.do("DELETE", storePath(s.st, "/option-groups/"+extra.Id.String()), boss.token, nil).want(http.StatusNoContent, "")
	if got := e.scalar("SELECT status FROM option_groups WHERE id = $1", extra.Id); got != "ARCHIVED" {
		t.Errorf("Q5: a group on an open order is kept: %s", got)
	}

	r = e.onOpen(boss, s, o, "", map[string]any{"customerId": kernel.NewID(), "lines": []map[string]any{}})
	r.want(http.StatusUnprocessableEntity, "CUSTOMER_NOT_FOUND")
	if !strings.Contains(r.Body.String(), `"field":"customerId"`) {
		t.Errorf("customer field: %s", r.Body)
	}

	paid := e.sell(boss, s.st, orderBody(nil, []map[string]any{cashPaid(5000, 5000)}, orderLine(s.iceTea, "1", 5000)))
	e.onOpen(boss, s, o, "split", map[string]any{"newOrderId": paid.Id, "lines": []map[string]any{{"lineNo": 1, "quantity": "1"}}}).
		want(http.StatusConflict, "DOCUMENT_ID_TAKEN")
	if got := e.scalar("SELECT count(*) FROM open_orders"); got != "1" {
		t.Errorf("open orders = %s", got)
	}
}
