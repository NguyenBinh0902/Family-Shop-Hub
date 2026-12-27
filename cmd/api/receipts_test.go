package main

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/httpapi"
)

// receiptLine is one line of a receipt form: a product, a decimal
// quantity and the line total.
func receiptLine(p httpapi.Product, quantity string, total int64) map[string]any {
	return map[string]any{"productId": p.Id, "quantity": quantity, "lineTotal": total}
}

func receiptBody(extra map[string]any, lines ...map[string]any) map[string]any {
	body := map[string]any{"id": kernel.NewID(), "paymentMethod": "CASH", "lines": lines}
	for k, v := range extra {
		body[k] = v
	}
	return body
}

func (e *env) postReceipt(p person, st httpapi.Store, body map[string]any) response {
	e.t.Helper()
	return e.do("POST", storePath(st, "/purchase-receipts"), p.token, body)
}

func (e *env) receive(p person, st httpapi.Store, body map[string]any) httpapi.PurchaseReceipt {
	e.t.Helper()
	r := e.postReceipt(p, st, body)
	r.want(http.StatusCreated, "")
	return decode[httpapi.PurchaseReceipt](e.t, r)
}

// stockOf returns "on_hand avg_cost" of a product, in thousandths and đồng.
func (e *env) stockOf(p httpapi.Product) string {
	e.t.Helper()
	return e.scalar("SELECT concat(on_hand, ' ', coalesce(avg_cost::text, 'none')) FROM stock_levels WHERE product_id = $1", p.Id)
}

// milkTea returns a store with a QUANTITY product "Sữa tươi" in ml.
func (e *env) milkTea(boss person) (httpapi.Store, httpapi.Product) {
	e.t.Helper()
	st := e.newStore(boss, "fnb.milk_tea")
	return st, e.newProduct(boss, st, milkInput(nil))
}

func TestReceipts_UC12_BR09_AverageCost(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, milk := e.milkTea(boss)
	sugar := e.newProduct(boss, st, milkInput(map[string]any{"name": "Đường", "unit": "kg", "minStock": nil}))

	first := e.receive(boss, st, receiptBody(map[string]any{"note": " Chợ sáng "},
		receiptLine(milk, "10000", 300000), receiptLine(sugar, "0.3", 1000)))
	if first.Total != 301000 || first.Note != "Chợ sáng" || first.CreatedBy.String() != boss.id || len(first.Lines) != 2 {
		t.Fatalf("receipt = %+v", first)
	}
	want := httpapi.PurchaseReceiptLine{LineNo: 2, ProductId: sugar.Id, ProductName: "Đường", Unit: "kg", Quantity: "0.3", UnitCost: 3333, LineTotal: 1000}
	if first.Lines[1] != want || first.Lines[0].UnitCost != 30 {
		t.Errorf("lines = %+v", first.Lines)
	}
	if got := e.stockOf(milk); got != "10000000 30" {
		t.Errorf("BR-28 first receipt: %s", got)
	}
	locked := e.scalar("SELECT costing_locked_at FROM stores WHERE id = $1", st.Id)

	// UC-12: 10.000 ml at 30 plus 5.000 ml for 180.000 is 32 đ/ml.
	e.clock.advance(time.Hour)
	second := e.receive(boss, st, receiptBody(nil, receiptLine(milk, "5000", 180000)))
	if second.Lines[0].UnitCost != 36 {
		t.Errorf("unit cost shown = %d", second.Lines[0].UnitCost)
	}
	if got := e.stockOf(milk); got != "15000000 32" {
		t.Errorf("BR-09: %s", got)
	}

	// BR-37: one movement per line, and stock is their sum.
	if got := e.scalar(`SELECT string_agg(concat(type, ' ', quantity_delta, ' ', unit_cost, ' ', ref_type, ' ', ref_id = $2::uuid), ',' ORDER BY occurred_at)
		FROM stock_movements WHERE product_id = $1`, milk.Id, first.Id); got != "RECEIPT 10000000 30 purchase_receipt t,RECEIPT 5000000 36 purchase_receipt f" {
		t.Errorf("BR-37 movements: %s", got)
	}
	if got := e.scalar(`SELECT count(*) FROM stock_levels s WHERE s.on_hand <>
		(SELECT sum(quantity_delta) FROM stock_movements m WHERE m.product_id = s.product_id)`); got != "0" {
		t.Errorf("BR-37: %s stock levels differ from their movements", got)
	}
	// BR-08: the first stock transaction locks the costing method, once.
	if locked == "" || e.scalar("SELECT costing_locked_at FROM stores WHERE id = $1", st.Id) != locked {
		t.Errorf("BR-08: costing_locked_at %q, then %q", locked, e.scalar("SELECT costing_locked_at FROM stores WHERE id = $1", st.Id))
	}
	if got := e.scalar("SELECT concat(has_transactions, ' ', costing_locked_at = $2::timestamptz) FROM stores WHERE id = $1", st.Id,
		e.clock.t.Add(-time.Hour)); got != "t t" {
		t.Errorf("store marks: %s", got)
	}
	// BR-06: a product with stock transactions cannot be deleted.
	e.do("DELETE", storePath(st, "/products/"+milk.Id.String()), boss.token, nil).want(http.StatusConflict, "BR-06")
	// Q9: nor can its unit change.
	wantField(t, e.do("PUT", storePath(st, "/products/"+milk.Id.String()), boss.token, milkInput(map[string]any{"unit": "lít"})), "unit")
}

func TestReceipts_BR28_NegativeStock(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, milk := e.milkTea(boss)
	// Sold 200 ml without stock (BR-13 allowed); M4 will make this through sales.
	e.exec(`INSERT INTO stock_levels (household_id, store_id, product_id, on_hand, avg_cost, updated_at)
		VALUES ($1, $2, $3, -200000, 20, now())`, boss.household, st.Id, milk.Id)
	e.receive(boss, st, receiptBody(nil, receiptLine(milk, "1000", 35000)))
	if got := e.stockOf(milk); got != "800000 35" {
		t.Errorf("BR-28: %s", got)
	}
}

func TestReceipts_BR32_CashEntry(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, milk := e.milkTea(boss)
	// 20:00 UTC is 03:00 the next day in Vietnam.
	e.clock.advance(12 * time.Hour)
	r := e.receive(boss, st, receiptBody(nil, receiptLine(milk, "10000", 1250000)))
	got := e.scalar(`SELECT concat(direction, ' ', category, ' ', amount, ' ', method, ' ', source, ' ', ref_type, ' ', ref_id = $2::uuid,
		' ', occurred_on, ' ', account_id IS NULL, ' ', created_by = $3::uuid) FROM cash_entries WHERE store_id = $1`, st.Id, r.Id, boss.id)
	if got != "EXPENSE PURCHASE_PAYMENT 1250000 CASH SYSTEM purchase_receipt t 2026-12-02 t t" {
		t.Errorf("BR-32: %s", got)
	}

	bank := e.bankAccount(boss, st, "VCB", "0123456789")
	r = e.receive(boss, st, receiptBody(map[string]any{"paymentMethod": "BANK_TRANSFER", "paymentAccountId": bank},
		receiptLine(milk, "1", 5000)))
	if got := e.scalar("SELECT concat(method, ' ', account_id = $2::uuid) FROM cash_entries WHERE ref_id = $1", r.Id, bank); got != "BANK_TRANSFER t" {
		t.Errorf("transfer entry: %s", got)
	}
	// Free goods: stock but no money, so no cash entry.
	r = e.receive(boss, st, receiptBody(nil, receiptLine(milk, "1", 0)))
	if n := e.scalar("SELECT count(*) FROM cash_entries WHERE ref_id = $1", r.Id); n != "0" {
		t.Errorf("free goods wrote %s cash entries", n)
	}
}

// bankAccount adds an active bank account to the store's business entity.
func (e *env) bankAccount(p person, st httpapi.Store, bank, number string) uuid.UUID {
	e.t.Helper()
	r := e.do("POST", e.entityPath(p, "/"+st.BusinessEntityId.String()+"/bank-accounts"), p.token,
		map[string]any{"bankName": bank, "accountNumber": number, "accountHolder": "NGUYEN VAN A"})
	r.want(http.StatusCreated, "")
	accounts := decodeEntity(e.t, r).BankAccounts
	return accounts[len(accounts)-1].Id
}

func TestReceipts_Q7_SameIDTwice(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, milk := e.milkTea(boss)
	body := receiptBody(nil, receiptLine(milk, "1000", 30000))
	first := e.postReceipt(boss, st, body)
	first.want(http.StatusCreated, "")
	again := e.postReceipt(boss, st, body)
	again.want(http.StatusOK, "")
	if again.Body.String() != first.Body.String() {
		t.Errorf("resend = %s, want %s", again.Body, first.Body)
	}
	// A resend with other content still returns what was recorded.
	body["lines"] = []map[string]any{receiptLine(milk, "9", 1)}
	e.postReceipt(boss, st, body).want(http.StatusOK, "")
	if got := e.stockOf(milk) + " " + e.scalar("SELECT count(*) FROM cash_entries"); got != "1000000 30 1" {
		t.Errorf("Q7: stock and cash entries %s", got)
	}

	// Sent at once, as a flaky network might.
	body = receiptBody(nil, receiptLine(milk, "1000", 30000))
	codes := map[int]int{}
	for _, r := range parallel(5, func(int) response { return e.postReceipt(boss, st, body) }) {
		codes[r.Code]++
	}
	if codes[http.StatusCreated] != 1 || codes[http.StatusOK] != 4 {
		t.Errorf("parallel: %v", codes)
	}
	if got := e.stockOf(milk) + " " + e.scalar("SELECT count(*) FROM cash_entries"); got != "2000000 30 2" {
		t.Errorf("Q7 parallel: stock and cash entries %s", got)
	}

	// The id of a receipt of another store is not reused.
	other := e.newStore(boss, "fnb.bakery")
	flour := e.newProduct(boss, other, milkInput(map[string]any{"name": "Bột mì", "unit": "kg"}))
	body["lines"] = []map[string]any{receiptLine(flour, "1", 1)}
	e.postReceipt(boss, other, body).want(http.StatusConflict, "DOCUMENT_ID_TAKEN")
}

func TestReceipts_UC12_Refused(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, milk := e.milkTea(boss)
	service := e.newProduct(boss, st, milkInput(map[string]any{"name": "Phí ship", "stockTracking": "NONE", "minStock": nil}))
	other := e.newStore(boss, "fnb.bakery")
	flour := e.newProduct(boss, other, milkInput(map[string]any{"name": "Bột mì", "unit": "kg"}))

	wantField(t, e.postReceipt(boss, st, receiptBody(nil, receiptLine(milk, "1", 1), receiptLine(service, "1", 1))), "lines[1].productId")
	wantField(t, e.postReceipt(boss, st, receiptBody(nil, receiptLine(flour, "1", 1))), "lines[0].productId")
	wantField(t, e.postReceipt(boss, st, receiptBody(map[string]any{"supplierId": kernel.NewID()}, receiptLine(milk, "1", 1))), "supplierId")
	wantField(t, e.postReceipt(boss, st, receiptBody(map[string]any{"id": uuid.New()}, receiptLine(milk, "1", 1))), "id")
	wantField(t, e.postReceipt(boss, st, receiptBody(nil, receiptLine(milk, "0.0005", 1))), "lines[0].quantity")
	wantField(t, e.postReceipt(boss, st, receiptBody(nil, receiptLine(milk, "1", -1))), "lines[0].lineTotal")
	wantField(t, e.postReceipt(boss, st, receiptBody(map[string]any{"paymentMethod": "CHEQUE"}, receiptLine(milk, "1", 1))), "paymentMethod")
	wantField(t, e.postReceipt(boss, st, receiptBody(nil, receiptLine(milk, "1", 1), receiptLine(milk, "2", 1))), "lines[1].productId")

	// Q23: the account must be active, of this store's entity, and suit the method.
	bank := e.bankAccount(boss, st, "VCB", "0123456789")
	wantField(t, e.postReceipt(boss, st, receiptBody(map[string]any{"paymentMethod": "EWALLET", "paymentAccountId": bank},
		receiptLine(milk, "1", 1))), "paymentAccountId")
	wantField(t, e.postReceipt(boss, st, receiptBody(map[string]any{"paymentMethod": "CASH", "paymentAccountId": bank},
		receiptLine(milk, "1", 1))), "paymentAccountId")
	otherBank := e.bankAccount(boss, other, "ACB", "999999")
	wantField(t, e.postReceipt(boss, st, receiptBody(map[string]any{"paymentMethod": "BANK_TRANSFER", "paymentAccountId": otherBank},
		receiptLine(milk, "1", 1))), "paymentAccountId")

	// M6: a motorbike shop keeps serial stock only; it receives its own
	// products, by serial (UC-13), and nothing of another store.
	bike := e.newStore(boss, "serial.motorbike")
	wantField(t, e.postReceipt(boss, bike, receiptBody(nil, receiptLine(milk, "1", 1))), "lines[0].productId")
	e.do("GET", storePath(bike, "/purchase-receipts"), boss.token, nil).want(http.StatusOK, "")

	// BR-05: a suspended store takes no receipts.
	e.do("POST", storePath(st, "/suspend"), boss.token, nil).want(http.StatusOK, "")
	e.postReceipt(boss, st, receiptBody(nil, receiptLine(milk, "1", 1))).want(http.StatusConflict, "STORE_SUSPENDED")

	// Nothing above left a trace.
	if got := e.scalar(`SELECT concat((SELECT count(*) FROM purchase_receipts), (SELECT count(*) FROM stock_movements),
		(SELECT count(*) FROM stock_levels), (SELECT count(*) FROM cash_entries), (SELECT count(*) FROM stores WHERE costing_locked_at IS NOT NULL))`); got != "00000" {
		t.Errorf("refused receipts left rows: %s", got)
	}
}

func TestReceipts_Q25_StaffSeeTheirOwn(t *testing.T) {
	e := newEnv(t)
	boss, staff, manager := e.person(phone), e.person("0902222222"), e.person("0903333333")
	st, milk := e.milkTea(boss)
	e.member(staff, boss.household, st.Id, "STAFF")
	e.member(manager, boss.household, st.Id, "MANAGER")

	mine := e.receive(staff, st, receiptBody(nil, receiptLine(milk, "1000", 36000)))
	if mine.Lines[0].UnitCost != 36 { // UC-12: staff see the prices of their own receipts
		t.Errorf("staff receipt = %+v", mine)
	}
	theirs := e.receive(manager, st, receiptBody(nil, receiptLine(milk, "2", 60000)))

	ids := func(p person) []uuid.UUID {
		r := e.do("GET", storePath(st, "/purchase-receipts"), p.token, nil)
		r.want(http.StatusOK, "")
		var out []uuid.UUID
		for _, s := range decode[httpapi.PurchaseReceiptPage](t, r).Items {
			out = append(out, s.Id)
		}
		return out
	}
	if got := ids(staff); !slices.Equal(got, []uuid.UUID{mine.Id}) {
		t.Errorf("staff see %v", got)
	}
	if got := ids(manager); !slices.Equal(got, []uuid.UUID{theirs.Id, mine.Id}) {
		t.Errorf("manager sees %v", got)
	}
	e.do("GET", storePath(st, "/purchase-receipts/"+theirs.Id.String()), staff.token, nil).want(http.StatusNotFound, "RECEIPT_NOT_FOUND")
	r := e.do("GET", storePath(st, "/purchase-receipts/"+mine.Id.String()), boss.token, nil)
	r.want(http.StatusOK, "")
	if got := decode[httpapi.PurchaseReceipt](t, r); got.Id != mine.Id || len(got.Lines) != 1 || got.Lines[0].ProductName != "Sữa tươi" {
		t.Errorf("detail = %+v", got)
	}
	e.do("GET", storePath(st, "/purchase-receipts/"+kernel.NewID().String()), boss.token, nil).want(http.StatusNotFound, "RECEIPT_NOT_FOUND")

	stranger := e.person("0904444444")
	e.postReceipt(stranger, st, receiptBody(nil, receiptLine(milk, "1", 1))).want(http.StatusForbidden, "FORBIDDEN")
}

func TestReceipts_Pagination(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, milk := e.milkTea(boss)
	var made []uuid.UUID
	for i := range 3 {
		made = append(made, e.receive(boss, st, receiptBody(nil, receiptLine(milk, "1", int64(i+1)))).Id)
	}
	page := func(query string) httpapi.PurchaseReceiptPage {
		r := e.do("GET", storePath(st, "/purchase-receipts"+query), boss.token, nil)
		r.want(http.StatusOK, "")
		return decode[httpapi.PurchaseReceiptPage](t, r)
	}
	p1 := page("?limit=2")
	if len(p1.Items) != 2 || p1.Items[0].Id != made[2] || p1.Items[1].Id != made[1] || p1.NextCursor == nil || *p1.NextCursor != made[1] {
		t.Fatalf("page 1 = %+v", p1)
	}
	p2 := page("?limit=2&cursor=" + p1.NextCursor.String())
	if len(p2.Items) != 1 || p2.Items[0].Id != made[0] || p2.NextCursor != nil {
		t.Errorf("page 2 = %+v", p2)
	}
	if p := page("?limit=3"); len(p.Items) != 3 || p.NextCursor != nil {
		t.Errorf("exact page = %+v", p)
	}
	if p := page(""); len(p.Items) != 3 || p.Items[0].Total != 3 {
		t.Errorf("default page = %+v", p)
	}
	wantField(t, e.do("GET", storePath(st, "/purchase-receipts?limit=101"), boss.token, nil), "limit")
}

func TestSuppliers_Q10(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	st, milk := e.milkTea(boss)
	e.member(staff, boss.household, st.Id, "STAFF")

	r := e.do("POST", storePath(st, "/suppliers"), staff.token, map[string]any{"name": " Đại lý sữa Hà Nội ", "phone": "0912 345 678"})
	r.want(http.StatusCreated, "")
	sup := decode[httpapi.Supplier](t, r)
	if sup.Name != "Đại lý sữa Hà Nội" || sup.Phone == nil || *sup.Phone != "0912345678" {
		t.Errorf("supplier = %+v", sup)
	}
	e.do("POST", storePath(st, "/suppliers"), boss.token, map[string]any{"name": "Chợ đầu mối"}).want(http.StatusCreated, "")
	wantField(t, e.do("POST", storePath(st, "/suppliers"), boss.token, map[string]any{"name": "X", "phone": "123"}), "phone")

	names := func(st httpapi.Store, q string) []string {
		r := e.do("GET", storePath(st, "/suppliers?q="+q), boss.token, nil)
		r.want(http.StatusOK, "")
		var out []string
		for _, s := range decode[[]httpapi.Supplier](t, r) {
			out = append(out, s.Name)
		}
		return out
	}
	// Suppliers belong to the household: another store lists them too.
	bakery := e.newStore(boss, "fnb.bakery")
	if got := names(bakery, ""); !slices.Equal(got, []string{"Chợ đầu mối", "Đại lý sữa Hà Nội"}) {
		t.Errorf("all = %v", got)
	}
	for q, want := range map[string][]string{"dai+ly": {"Đại lý sữa Hà Nội"}, "345": {"Đại lý sữa Hà Nội"}, "CHO": {"Chợ đầu mối"}} {
		if got := names(st, q); !slices.Equal(got, want) {
			t.Errorf("q=%s: %v", q, got)
		}
	}

	rec := e.receive(staff, st, receiptBody(map[string]any{"supplierId": sup.Id}, receiptLine(milk, "1", 1)))
	if rec.SupplierName == nil || *rec.SupplierName != sup.Name {
		t.Errorf("receipt supplier = %v", rec.SupplierName)
	}

	// A stranger to the household sees none of them.
	stranger := e.person("0904444444")
	e.do("GET", storePath(st, "/suppliers"), stranger.token, nil).want(http.StatusForbidden, "FORBIDDEN")
}

func TestPaymentAccounts_Q23(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	st, _ := e.milkTea(boss)
	e.member(staff, boss.household, st.Id, "STAFF")
	e.bankAccount(boss, st, "VCB", "0123456789")
	retired := e.bankAccount(boss, st, "ACB", "55556666")
	e.do("DELETE", e.entityPath(boss, "/"+st.BusinessEntityId.String()+"/bank-accounts/"+retired.String()), boss.token, nil).want(http.StatusOK, "")
	e.do("POST", e.entityPath(boss, "/"+st.BusinessEntityId.String()+"/wallets"), boss.token,
		map[string]any{"provider": "MoMo", "account": "0901234567"}).want(http.StatusCreated, "")

	r := e.do("GET", storePath(st, "/payment-accounts"), staff.token, nil)
	r.want(http.StatusOK, "")
	var got []string
	for _, a := range decode[[]httpapi.PaymentAccount](t, r) {
		got = append(got, string(a.Method)+" "+a.Name+" "+a.Last4)
	}
	if !slices.Equal(got, []string{"BANK_TRANSFER VCB 6789", "EWALLET MoMo 4567"}) {
		t.Errorf("accounts = %v", got)
	}
	if strings.Contains(r.Body.String(), "0123456789") {
		t.Errorf("full account number leaked: %s", r.Body)
	}
}
