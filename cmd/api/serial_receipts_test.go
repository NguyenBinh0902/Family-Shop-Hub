package main

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/httpapi"
)

// phoneInput is a serial product of a phone shop: 21.000.000, 12 months of
// warranty (UC-09, UC-18).
func phoneInput(extra map[string]any) map[string]any {
	body := map[string]any{"stockTracking": "SERIAL", "name": "iPhone 15", "unit": "máy", "sellPrice": 21000000,
		"isSellable": true, "minStock": nil, "warrantyMonths": 12}
	for k, v := range extra {
		body[k] = v
	}
	return body
}

func serialLine(product httpapi.Product, pairs ...any) map[string]any {
	serials := []map[string]any{}
	for i := 0; i < len(pairs); i += 2 {
		serials = append(serials, map[string]any{"serial": pairs[i], "unitCost": pairs[i+1]})
	}
	return map[string]any{"productId": product.Id, "serials": serials}
}

func (e *env) checkSerials(p person, st httpapi.Store, serials ...string) []httpapi.SerialCheck {
	e.t.Helper()
	r := e.do("POST", storePath(st, "/serial-units/check"), p.token, map[string]any{"serials": serials})
	r.want(http.StatusOK, "")
	return decode[[]httpapi.SerialCheck](e.t, r)
}

// TestProducts_UC09_BR12_Warranty: months of warranty on serial products
// only, changed with an audit entry (M6 plan Q14).
func TestProducts_UC09_BR12_Warranty(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	shop := e.newStore(boss, "serial.phone")
	iphone := e.newProduct(boss, shop, phoneInput(nil))
	if iphone.WarrantyMonths == nil || *iphone.WarrantyMonths != 12 {
		t.Fatalf("warranty = %v", iphone.WarrantyMonths)
	}
	wantField(t, e.createProduct(boss, shop, milkInput(map[string]any{"name": "Ốp lưng", "warrantyMonths": 6})), "warrantyMonths")
	wantField(t, e.createProduct(boss, shop, phoneInput(map[string]any{"name": "Máy lỗi", "warrantyMonths": 121})), "warrantyMonths")
	none := e.newProduct(boss, shop, phoneInput(map[string]any{"name": "Máy cũ", "warrantyMonths": nil}))
	if none.WarrantyMonths != nil {
		t.Errorf("no warranty = %v", *none.WarrantyMonths)
	}

	path := storePath(shop, "/products/"+iphone.Id.String())
	r := e.do("PUT", path, boss.token, phoneInput(map[string]any{"warrantyMonths": 24}))
	r.want(http.StatusOK, "")
	if got := decode[httpapi.Product](t, r); got.WarrantyMonths == nil || *got.WarrantyMonths != 24 {
		t.Errorf("updated warranty = %v", got.WarrantyMonths)
	}
	if got := e.scalar(`SELECT concat(before->>'warrantyMonths', ' ', after->>'warrantyMonths') FROM audit_logs
		WHERE action = 'product.warranty_changed' AND target_id = $1`, iphone.Id); got != "12 24" {
		t.Errorf("audit = %q", got)
	}
	// Leaving it out of the form removes it, like any optional field.
	r = e.do("PUT", path, boss.token, phoneInput(map[string]any{"warrantyMonths": nil}))
	if got := decode[httpapi.Product](t, r); got.WarrantyMonths != nil {
		t.Errorf("removed warranty = %v", *got.WarrantyMonths)
	}
	if n := e.scalar("SELECT count(*) FROM audit_logs WHERE action = 'product.warranty_changed'"); n != "2" {
		t.Errorf("%s warranty audits, want 2", n)
	}
}

// TestSerialReceipts_UC13_BR11: three iPhones at their own cost beside cases
// by quantity; the same IMEI typed otherwise at another store of the
// household is refused and nothing is written; a phone sold before comes
// back.
func TestSerialReceipts_UC13_BR11(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	shop := e.newStore(boss, "serial.phone")
	iphone := e.newProduct(boss, shop, phoneInput(nil))
	cases := e.newProduct(boss, shop, milkInput(map[string]any{"name": "Ốp lưng", "unit": "cái", "minStock": nil}))

	r := e.postReceipt(boss, shop, receiptBody(nil,
		serialLine(iphone, "35 1234 5678 90123", 18000000, "35-1234-5678-90124", 18200000, "351234567890125", 17900000),
		map[string]any{"productId": cases.Id, "quantity": "10", "lineTotal": 500000}))
	r.want(http.StatusCreated, "")
	receipt := decode[httpapi.PurchaseReceipt](t, r)
	l := receipt.Lines[0]
	if receipt.Total != 54600000 || l.Quantity != "3" || l.LineTotal != 54100000 || l.UnitCost != 18033333 || l.Serials == nil ||
		len(*l.Serials) != 3 || (*l.Serials)[0] != (httpapi.ReceiptSerial{Serial: "351234567890123", UnitCost: 18000000}) ||
		receipt.Lines[1].Serials != nil {
		t.Fatalf("receipt = %+v, serials %v", receipt, l.Serials)
	}
	if got := e.scalar(`SELECT string_agg(concat(serial, ':', unit_cost, ':', status), ' ' ORDER BY serial) FROM serial_units
		WHERE store_id = $1`, shop.Id); got != "351234567890123:18000000:IN_STOCK 351234567890124:18200000:IN_STOCK 351234567890125:17900000:IN_STOCK" {
		t.Errorf("units = %s", got)
	}
	// BR-37: one movement per unit at its cost, one for the cases; no stock
	// level for the serial product (Q8).
	if got := e.scalar(`SELECT string_agg(concat(quantity_delta, ':', unit_cost, ':', serial_unit_id IS NOT NULL), ' ' ORDER BY unit_cost)
		FROM stock_movements WHERE store_id = $1`, shop.Id); got != "10000:50000:f 1000:17900000:t 1000:18000000:t 1000:18200000:t" {
		t.Errorf("movements = %s", got)
	}
	if got := e.scalar("SELECT count(*) FROM stock_levels WHERE product_id = $1", iphone.Id); got != "0" {
		t.Errorf("%s stock levels for the serial product", got)
	}
	if got := e.scalar("SELECT amount FROM cash_entries WHERE ref_id = $1", receipt.Id); got != "54600000" {
		t.Errorf("payment = %s", got)
	}
	// A resend is the same receipt (BR-17), not three more phones.
	e.postReceipt(boss, shop, map[string]any{"id": receipt.Id, "paymentMethod": "CASH", "lines": []any{
		serialLine(iphone, "35 1234 5678 90123", 18000000, "35-1234-5678-90124", 18200000, "351234567890125", 17900000),
		map[string]any{"productId": cases.Id, "quantity": "10", "lineTotal": 500000}}}).want(http.StatusOK, "")
	get := e.do("GET", storePath(shop, "/purchase-receipts/"+receipt.Id.String()), boss.token, nil)
	if got := decode[httpapi.PurchaseReceipt](t, get); got.Lines[0].Serials == nil || len(*got.Lines[0].Serials) != 3 {
		t.Errorf("read back: %+v", got.Lines[0])
	}

	// Another store of the household: the same IMEI, typed with spaces.
	other := e.newStore(boss, "serial.phone")
	iphone2 := e.newProduct(boss, other, phoneInput(nil))
	before := e.scalar("SELECT concat(count(*), ' ', (SELECT count(*) FROM serial_units)) FROM purchase_receipts")
	r = e.postReceipt(boss, other, receiptBody(nil, serialLine(iphone2, "AB1234", 1, "35 1234 5678 90123", 18000000)))
	r.want(http.StatusConflict, "BR-11")
	if got := fieldNames(t, r); !slices.Equal(got, []string{"lines[0].serials[1].serial"}) {
		t.Errorf("BR-11 fields %v", got)
	}
	if after := e.scalar("SELECT concat(count(*), ' ', (SELECT count(*) FROM serial_units)) FROM purchase_receipts"); after != before {
		t.Errorf("written anyway: %s → %s", before, after)
	}
	checks := e.checkSerials(boss, other, "35 1234 5678 90123", "ab-1234", "35.12", "RLHJC1234K")
	if checks[0].Result != httpapi.TAKEN || checks[0].HereNow == nil || *checks[0].HereNow || *checks[0].Serial != "351234567890123" ||
		checks[1].Result != httpapi.FREE || *checks[1].Serial != "AB1234" || checks[1].HereNow != nil ||
		checks[2].Result != httpapi.INVALID || checks[2].Serial != nil || checks[2].Input != "35.12" ||
		checks[3].Result != httpapi.FREE {
		t.Errorf("checks = %+v", checks)
	}
	if c := e.checkSerials(boss, shop, "351234567890124"); c[0].Result != httpapi.TAKEN || !*c[0].HereNow {
		t.Errorf("here: %+v", c)
	}

	// A phone sold and back from the customer is received again, with a
	// warning on the form (UC-13). Sales come in step 4: sold by hand.
	order := kernel.NewID()
	e.exec(`INSERT INTO sales_orders (id, household_id, store_id, number, business_date, status, subtotal, discount_type,
		discount_value, discount_amount, total, request_hash, created_by, created_at, completed_by, completed_at)
		SELECT $1, household_id, id, '261201-001', '2026-12-01', 'COMPLETED', 0, 'NONE', 0, 0, 0, sha256('o'), $3, '2026-12-01 03:00+00', $3, '2026-12-01 03:00+00'
		FROM stores WHERE id = $2`, order, shop.Id, boss.id)
	e.exec(`INSERT INTO sales_order_lines (household_id, store_id, order_id, line_no, product_id, product_name, unit, quantity,
		unit_price, line_total, unit_cost, serial_unit_id, serial) SELECT household_id, store_id, $1, 1, product_id, 'iPhone', 'máy',
		1000, 0, 0, unit_cost, id, serial FROM serial_units WHERE serial = '351234567890125'`, order)
	e.exec(`UPDATE serial_units SET status = 'SOLD', sold_order_id = $1, sold_line_no = 1, sold_at = now()
		WHERE serial = '351234567890125'`, order)
	if c := e.checkSerials(boss, other, "351234567890125"); c[0].Result != httpapi.SOLDBEFORE {
		t.Errorf("sold before: %+v", c)
	}
	e.clock.advance(time.Hour) // the unit back in stock is the newer one
	e.postReceipt(boss, other, receiptBody(nil, serialLine(iphone2, "351234567890125", 15000000))).want(http.StatusCreated, "")
	if c := e.checkSerials(boss, shop, "351234567890125"); c[0].Result != httpapi.TAKEN || *c[0].HereNow {
		t.Errorf("back in stock elsewhere: %+v", c)
	}
}

func TestSerialReceipts_UC13_Refused(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	shop := e.newStore(boss, "serial.phone")
	iphone := e.newProduct(boss, shop, phoneInput(nil))
	cases := e.newProduct(boss, shop, milkInput(map[string]any{"name": "Ốp lưng", "unit": "cái", "minStock": nil}))
	service := e.newProduct(boss, shop, milkInput(map[string]any{"name": "Dán màn hình", "stockTracking": "NONE", "minStock": nil}))

	for field, line := range map[string]map[string]any{
		"lines[0].serials":           {"productId": iphone.Id, "quantity": "1", "lineTotal": 18000000}, // a phone by quantity
		"lines[0].quantity":          {"productId": iphone.Id, "quantity": "1", "serials": []any{map[string]any{"serial": "AB12", "unitCost": 1}}},
		"lines[0].serials[0].serial": serialLine(iphone, "35.12", 1),
		"lines[0].productId":         serialLine(service, "AB12", 1),
	} {
		wantField(t, e.postReceipt(boss, shop, receiptBody(nil, line)), field)
	}
	wantField(t, e.postReceipt(boss, shop, receiptBody(nil, serialLine(cases, "AB12", 1))), "lines[0].serials")
	wantField(t, e.postReceipt(boss, shop, receiptBody(nil, map[string]any{"productId": iphone.Id, "serials": []any{}})), "lines[0].serials")
	r := e.postReceipt(boss, shop, receiptBody(nil, serialLine(iphone, "AB12", 1, "ab-12", 2)))
	r.want(http.StatusConflict, "BR-11")
	if got := fieldNames(t, r); !slices.Equal(got, []string{"lines[0].serials[1].serial"}) {
		t.Errorf("twice on the receipt: %v", got)
	}
	e.do("POST", storePath(shop, "/serial-units/check"), boss.token, map[string]any{"serials": []string{}}).
		want(http.StatusUnprocessableEntity, "VALIDATION")
	many := make([]string, 201)
	for i := range many {
		many[i] = fmt.Sprintf("AB%04d", i)
	}
	e.do("POST", storePath(shop, "/serial-units/check"), boss.token, map[string]any{"serials": many}).
		want(http.StatusUnprocessableEntity, "VALIDATION")
	if c := e.checkSerials(boss, shop, many[:200]...); len(c) != 200 {
		t.Errorf("200 serials: %d answers", len(c))
	}
	e.do("POST", storePath(shop, "/serial-units/check"), e.person("0904444444").token, map[string]any{"serials": []string{"AB12"}}).
		want(http.StatusForbidden, "FORBIDDEN")
	if got := e.scalar("SELECT count(*) FROM serial_units"); got != "0" {
		t.Errorf("%s units written", got)
	}

	// A motorbike shop keeps serial stock only (store-types.md).
	bikes := e.newStore(boss, "serial.motorbike")
	bike := e.newProduct(boss, bikes, phoneInput(map[string]any{"name": "Vision", "unit": "chiếc"}))
	e.postReceipt(boss, bikes, receiptBody(nil, serialLine(bike, "RLHJC1234K", 30000000))).want(http.StatusCreated, "")
	e.do("GET", storePath(bikes, "/purchase-receipts"), boss.token, nil).want(http.StatusOK, "")
}

// TestSerialReceipts_BR11_ParallelSameSerial: a receipt of a serial waits on
// the unique index for another receipt of the same serial being written;
// once that commits, it is refused (BR-11) and writes nothing.
func TestSerialReceipts_BR11_ParallelSameSerial(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	shop := e.newStore(boss, "serial.phone")
	iphone := e.newProduct(boss, shop, phoneInput(nil))
	e.postReceipt(boss, shop, receiptBody(nil, serialLine(iphone, "SEED0001", 1))).want(http.StatusCreated, "")
	seed := e.scalar("SELECT receipt_id FROM serial_units WHERE serial = 'SEED0001'")

	ctx := context.Background()
	hold, err := e.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hold.Rollback(ctx) }()
	if _, err := hold.Exec(ctx, `INSERT INTO serial_units (id, household_id, store_id, product_id, serial, unit_cost, status,
		receipt_id, created_at) SELECT gen_random_uuid(), household_id, store_id, product_id, '351234567890123', 1, 'IN_STOCK', $1, now()
		FROM serial_units WHERE serial = 'SEED0001'`, seed); err != nil {
		t.Fatal(err)
	}
	done := make(chan response)
	go func() {
		done <- e.postReceipt(boss, shop, receiptBody(nil, serialLine(iphone, "351234567890123", 18000000)))
	}()
	e.waitForLockWaiters(ctx, 1, "INSERT INTO serial_units")
	if err := hold.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	(<-done).want(http.StatusConflict, "BR-11")
	if got := e.scalar("SELECT concat(count(*), ' ', (SELECT count(*) FROM stock_movements)) FROM purchase_receipts"); got != "1 1" {
		t.Errorf("receipts, movements = %s, want the seed's only", got)
	}
}
