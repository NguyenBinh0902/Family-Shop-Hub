package main

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/httpapi"
)

// countLine is one line of a count form: what was counted and the stock
// the user saw when the count was opened (Q6).
func countLine(p httpapi.Product, counted, expected string) map[string]any {
	return map[string]any{"productId": p.Id, "countedQty": counted, "expectedSystemQty": expected}
}

func countBody(lines ...map[string]any) map[string]any {
	return map[string]any{"id": kernel.NewID(), "reason": "Kiểm kê cuối tháng", "lines": lines}
}

func (e *env) postCount(p person, st httpapi.Store, body map[string]any) response {
	e.t.Helper()
	return e.do("POST", storePath(st, "/stock-counts"), p.token, body)
}

func TestStockCounts_UC14_BR26_Adjust(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, milk := e.milkTea(boss)
	sugar := e.newProduct(boss, st, milkInput(map[string]any{"name": "Đường", "unit": "kg", "minStock": nil}))
	e.receive(boss, st, receiptBody(nil, receiptLine(milk, "2300", 69000)))
	// As if the receipt had not set the markers, to see the count set them.
	e.exec("UPDATE stores SET costing_locked_at = NULL, has_transactions = false")
	e.exec("UPDATE products SET has_transactions = false")

	r := e.postCount(boss, st, countBody(countLine(milk, "2000", "2300"), countLine(sugar, "0", "0")))
	r.want(http.StatusCreated, "")
	got := decode[httpapi.StockCount](t, r)
	if got.Reason != "Kiểm kê cuối tháng" || len(got.Lines) != 2 {
		t.Fatalf("count = %+v", got)
	}
	// Lines come by name without accents: Đường, Sữa tươi.
	if l := got.Lines[1]; l.ProductName != "Sữa tươi" || l.SystemQty != "2300" || l.CountedQty != "2000" || l.Delta != "-300" {
		t.Errorf("UC-14 milk line = %+v", l)
	}
	if l := got.Lines[0]; l.ProductName != "Đường" || l.Delta != "0" {
		t.Errorf("UC-14 sugar line = %+v", l)
	}

	// UC-14: stock = count, average cost unchanged; one ADJUSTMENT at the
	// current average cost, none for the line that matched (BR-37).
	if s := e.stockOf(milk); s != "2000000 30" {
		t.Errorf("UC-14 milk stock = %s", s)
	}
	if m := e.scalar(`SELECT string_agg(concat(product_id = $1::uuid, ' ', quantity_delta, ' ', unit_cost, ' ', ref_id = $2::uuid), ',')
		FROM stock_movements WHERE type = 'ADJUSTMENT'`, milk.Id, got.Id); m != "t -300000 30 t" {
		t.Errorf("BR-37 adjustments = %s", m)
	}
	// BR-26: one audit entry with the reason and the lines that changed.
	if a := e.scalar(`SELECT concat(action, ' | ', reason, ' | ', jsonb_array_length(after->'lines'), ' ', after->'lines'->0->>'delta',
		' ', target_id = $1::uuid) FROM audit_logs WHERE target_type = 'stock_count'`, got.Id); a != "stock_count.confirmed | Kiểm kê cuối tháng | 1 -300 t" {
		t.Errorf("BR-26 audit = %s", a)
	}
	// Q20: a count is a stock transaction, also for the product that matched.
	if m := e.scalar(`SELECT concat(costing_locked_at IS NOT NULL, has_transactions, (SELECT bool_and(has_transactions) FROM products))
		FROM stores WHERE id = $1`, st.Id); m != "ttt" {
		t.Errorf("BR-08/Q20 markers = %s", m)
	}

	// A count where everything matches is kept, without movements.
	e.postCount(boss, st, countBody(countLine(milk, "2000", "2000"))).want(http.StatusCreated, "")
	if n := e.scalar("SELECT concat((SELECT count(*) FROM stock_counts), ' ', (SELECT count(*) FROM stock_movements WHERE type = 'ADJUSTMENT'))"); n != "2 1" {
		t.Errorf("UC-14 matching count: counts and adjustments %s", n)
	}

	// A product never received is counted from 0 and keeps no cost (Q21).
	e.postCount(boss, st, countBody(countLine(sugar, "1.5", "0"))).want(http.StatusCreated, "")
	if s := e.stockOf(sugar); s != "1500 none" {
		t.Errorf("Q21 sugar stock = %s", s)
	}
	if m := e.scalar("SELECT unit_cost FROM stock_movements WHERE product_id = $1", sugar.Id); m != "0" {
		t.Errorf("Q21 movement cost = %s", m)
	}
	if s := e.scalar("SELECT sum(quantity_delta) FROM stock_movements WHERE product_id = $1", milk.Id); s != "2000000" {
		t.Errorf("BR-37 sum of movements = %s", s)
	}
}

func TestStockCounts_Q6_StockChanged(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, milk := e.milkTea(boss)
	sugar := e.newProduct(boss, st, milkInput(map[string]any{"name": "Đường", "unit": "kg"}))
	e.receive(boss, st, receiptBody(nil, receiptLine(milk, "2300", 69000)))
	// The count is opened at 2300; a receipt arrives before it is confirmed.
	e.receive(boss, st, receiptBody(nil, receiptLine(milk, "100", 3000)))

	r := e.postCount(boss, st, countBody(countLine(sugar, "1", "0"), countLine(milk, "2000", "2300")))
	r.want(http.StatusConflict, "STOCK_CHANGED")
	if body := r.Body.String(); !strings.Contains(body, `"field":"lines[1].expectedSystemQty"`) || !strings.Contains(body, "2400") ||
		strings.Contains(body, "lines[0]") {
		t.Errorf("Q6: the changed line with its current stock: %s", body)
	}
	if n := e.scalar("SELECT concat((SELECT count(*) FROM stock_counts), (SELECT count(*) FROM stock_movements WHERE type = 'ADJUSTMENT'), (SELECT count(*) FROM audit_logs WHERE target_type = 'stock_count'))"); n != "000" {
		t.Errorf("Q6: a refused count wrote %s", n)
	}
	if s := e.stockOf(milk); s != "2400000 30" {
		t.Errorf("Q6: stock = %s", s)
	}
	// Seen again and confirmed against the new stock, it goes through.
	e.postCount(boss, st, countBody(countLine(sugar, "1", "0"), countLine(milk, "2000", "2400"))).want(http.StatusCreated, "")
}

func TestStockCounts_Q7_SameIDTwice(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, milk := e.milkTea(boss)
	body := countBody(countLine(milk, "5", "0"))
	first := e.postCount(boss, st, body)
	first.want(http.StatusCreated, "")
	// Resent after the stock changed: still the recorded count, not a 409.
	again := e.postCount(boss, st, body)
	again.want(http.StatusOK, "")
	if again.Body.String() != first.Body.String() {
		t.Errorf("resend = %s, want %s", again.Body, first.Body)
	}

	body = countBody(countLine(milk, "7", "5"))
	codes := map[int]int{}
	for _, r := range parallel(5, func(int) response { return e.postCount(boss, st, body) }) {
		codes[r.Code]++
	}
	if codes[http.StatusCreated] != 1 || codes[http.StatusOK] != 4 {
		t.Errorf("parallel: %v", codes)
	}
	if got := e.stockOf(milk) + " " + e.scalar("SELECT count(*) FROM stock_movements"); got != "7000 none 2" {
		t.Errorf("Q7 parallel: stock and movements %s", got)
	}

	other := e.newStore(boss, "fnb.bakery")
	flour := e.newProduct(boss, other, milkInput(map[string]any{"name": "Bột mì", "unit": "kg"}))
	body["lines"] = []map[string]any{countLine(flour, "1", "0")}
	e.postCount(boss, other, body).want(http.StatusConflict, "DOCUMENT_ID_TAKEN")
}

func TestStockCounts_UC14_Refused(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	st, milk := e.milkTea(boss)
	e.member(staff, boss.household, st.Id, "STAFF")
	service := e.newProduct(boss, st, milkInput(map[string]any{"name": "Phí ship", "stockTracking": "NONE", "minStock": nil}))
	other := e.newStore(boss, "fnb.bakery")
	flour := e.newProduct(boss, other, milkInput(map[string]any{"name": "Bột mì", "unit": "kg"}))

	// UC-14: staff cannot count, nor see counts.
	e.postCount(staff, st, countBody(countLine(milk, "1", "0"))).want(http.StatusForbidden, "FORBIDDEN")
	e.do("GET", storePath(st, "/stock-counts"), staff.token, nil).want(http.StatusForbidden, "FORBIDDEN")

	wantField(t, e.postCount(boss, st, countBody(countLine(milk, "-1", "0"))), "lines[0].countedQty")
	wantField(t, e.postCount(boss, st, countBody(countLine(milk, "0.0005", "0"))), "lines[0].countedQty")
	noReason := countBody(countLine(milk, "1", "0"))
	noReason["reason"] = " "
	wantField(t, e.postCount(boss, st, noReason), "reason")
	wantField(t, e.postCount(boss, st, countBody()), "lines")
	wantField(t, e.postCount(boss, st, countBody(countLine(milk, "1", "0"), countLine(milk, "2", "0"))), "lines[1].productId")
	wantField(t, e.postCount(boss, st, countBody(countLine(milk, "1", "0"), countLine(service, "1", "0"))), "lines[1].productId")
	wantField(t, e.postCount(boss, st, countBody(countLine(flour, "1", "0"))), "lines[0].productId")
	badID := countBody(countLine(milk, "1", "0"))
	badID["id"] = uuid.New()
	wantField(t, e.postCount(boss, st, badID), "id")

	bike := e.newStore(boss, "serial.motorbike")
	e.postCount(boss, bike, countBody(countLine(milk, "1", "0"))).want(http.StatusNotFound, "CAPABILITY_MISSING")
	e.do("POST", storePath(st, "/suspend"), boss.token, nil).want(http.StatusOK, "")
	e.postCount(boss, st, countBody(countLine(milk, "1", "0"))).want(http.StatusConflict, "STORE_SUSPENDED")

	if got := e.scalar(`SELECT concat((SELECT count(*) FROM stock_counts), (SELECT count(*) FROM stock_movements),
		(SELECT count(*) FROM stock_levels), (SELECT count(*) FROM audit_logs WHERE target_type = 'stock_count'),
		(SELECT count(*) FROM stores WHERE costing_locked_at IS NOT NULL))`); got != "00000" {
		t.Errorf("refused counts left rows: %s", got)
	}
}

func TestStockCounts_HistoryAndDetail(t *testing.T) {
	e := newEnv(t)
	boss, manager := e.person(phone), e.person("0903333333")
	st, milk := e.milkTea(boss)
	e.member(manager, boss.household, st.Id, "MANAGER")
	var ids []uuid.UUID
	for i, q := range []string{"1", "2", "3"} {
		r := e.postCount(manager, st, countBody(countLine(milk, q, []string{"0", "1", "2"}[i])))
		r.want(http.StatusCreated, "")
		ids = append(ids, decode[httpapi.StockCount](t, r).Id)
	}
	page := func(query string) httpapi.StockCountPage {
		r := e.do("GET", storePath(st, "/stock-counts"+query), boss.token, nil)
		r.want(http.StatusOK, "")
		return decode[httpapi.StockCountPage](t, r)
	}
	first := page("?limit=2")
	if len(first.Items) != 2 || first.Items[0].Id != ids[2] || first.Items[1].Id != ids[1] || first.NextCursor == nil {
		t.Fatalf("first page = %+v", first)
	}
	last := page("?limit=2&cursor=" + first.NextCursor.String())
	if len(last.Items) != 1 || last.Items[0].Id != ids[0] || last.NextCursor != nil {
		t.Errorf("last page = %+v", last)
	}
	e.do("GET", storePath(st, "/stock-counts?limit=101"), boss.token, nil).want(http.StatusUnprocessableEntity, "VALIDATION")
	e.do("GET", storePath(st, "/stock-counts?limit=-1"), boss.token, nil).want(http.StatusUnprocessableEntity, "VALIDATION")
	staff := e.person("0902222222")
	e.member(staff, boss.household, st.Id, "STAFF")
	e.do("GET", storePath(st, "/stock-counts/"+ids[0].String()), staff.token, nil).want(http.StatusForbidden, "FORBIDDEN")

	r := e.do("GET", storePath(st, "/stock-counts/"+ids[1].String()), boss.token, nil)
	r.want(http.StatusOK, "")
	if got := decode[httpapi.StockCount](t, r); len(got.Lines) != 1 || got.Lines[0].Unit != "ml" || got.Lines[0].Delta != "1" ||
		got.CreatedBy.String() != manager.id {
		t.Errorf("detail = %+v", got)
	}
	e.do("GET", storePath(st, "/stock-counts/"+kernel.NewID().String()), boss.token, nil).want(http.StatusNotFound, "STOCK_COUNT_NOT_FOUND")
}

// stockNames lists the names of GET /stock, with "!" after those running
// low and the average cost when present.
func (e *env) stockNames(p person, st httpapi.Store, query string) []string {
	e.t.Helper()
	r := e.do("GET", storePath(st, "/stock"+query), p.token, nil)
	r.want(http.StatusOK, "")
	var out []string
	for _, it := range decode[[]httpapi.StockItem](e.t, r) {
		s := it.Name + " " + it.OnHand
		if it.Low {
			s += "!"
		}
		if it.AvgCost != nil {
			s += " @" + strconv.FormatInt(*it.AvgCost, 10)
		}
		out = append(out, s)
	}
	return out
}

func TestStock_UC15_LowStock(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	st := e.newStore(boss, "fnb.milk_tea")
	e.member(staff, boss.household, st.Id, "STAFF")
	pearls := e.newProduct(boss, st, milkInput(map[string]any{"name": "Trân châu", "unit": "g", "minStock": "1000"}))
	milk := e.newProduct(boss, st, milkInput(map[string]any{"minStock": nil}))
	e.newProduct(boss, st, milkInput(map[string]any{"name": "Ly nhựa", "unit": "cái", "minStock": "50"}))
	old := e.newProduct(boss, st, milkInput(map[string]any{"name": "Bột cacao", "unit": "g", "minStock": "500"}))
	e.newProduct(boss, st, milkInput(map[string]any{"name": "Phí ship", "stockTracking": "NONE", "minStock": nil}))
	straws := e.newProduct(boss, st, milkInput(map[string]any{"name": "Ống hút", "unit": "cái", "minStock": "20"}))
	e.receive(boss, st, receiptBody(nil, receiptLine(pearls, "800", 40000), receiptLine(milk, "10", 300), receiptLine(old, "100", 1000),
		receiptLine(straws, "20", 2000)))
	e.do("POST", storePath(st, "/products/"+old.Id.String()+"/discontinue"), boss.token, nil).want(http.StatusOK, "")

	// UC-15: 800 g ≤ 1000 g is low, and so is exactly the threshold; no
	// threshold or discontinued never is; never received counts as 0 (Q22);
	// NONE products are not listed. Names sort without accents.
	want := []string{"Bột cacao 100 @10", "Ly nhựa 0!", "Ống hút 20! @100", "Sữa tươi 10 @30", "Trân châu 800! @50"}
	if got := e.stockNames(boss, st, ""); !slices.Equal(got, want) {
		t.Errorf("UC-15 stock = %v, want %v", got, want)
	}
	if got := e.stockNames(boss, st, "?filter=low"); !slices.Equal(got, []string{"Ly nhựa 0!", "Ống hút 20! @100", "Trân châu 800! @50"}) {
		t.Errorf("UC-15 low = %v", got)
	}
	// Q13: staff see the stock without costs.
	if got := e.stockNames(staff, st, "?filter=all"); !slices.Equal(got, []string{"Bột cacao 100", "Ly nhựa 0!", "Ống hút 20!", "Sữa tươi 10", "Trân châu 800!"}) {
		t.Errorf("Q13 staff stock = %v", got)
	}
	summary := func(p person, s httpapi.Store) response {
		return e.do("GET", storePath(s, "/stock/summary"), p.token, nil)
	}
	r := summary(staff, st)
	r.want(http.StatusOK, "")
	if got := decode[httpapi.StockSummary](t, r); got.LowStockCount != 3 {
		t.Errorf("UC-15 lowStockCount = %d", got.LowStockCount)
	}

	wantField(t, e.do("GET", storePath(st, "/stock?filter=empty"), boss.token, nil), "filter")
	bike := e.newStore(boss, "serial.motorbike")
	// M6: a motorbike shop lists its serial stock, and has no low stock.
	e.do("GET", storePath(bike, "/stock"), boss.token, nil).want(http.StatusOK, "")
	summary(boss, bike).want(http.StatusNotFound, "CAPABILITY_MISSING")
	stranger := e.person("0904444444")
	summary(stranger, st).want(http.StatusForbidden, "FORBIDDEN")

	// A suspended store can still be looked at.
	e.do("POST", storePath(st, "/suspend"), boss.token, nil).want(http.StatusOK, "")
	if got := e.stockNames(boss, st, "?filter=low"); len(got) != 3 {
		t.Errorf("suspended store stock = %v", got)
	}
	summary(boss, st).want(http.StatusOK, "")
}
