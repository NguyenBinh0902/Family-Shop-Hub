package main

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/httpapi"
)

func depositBody(customer httpapi.Customer, unit uuid.UUID, amount int64, extra map[string]any) map[string]any {
	body := map[string]any{"id": kernel.NewID(), "customerId": customer.Id, "serialUnitId": unit, "amount": amount, "method": "CASH"}
	for k, v := range extra {
		body[k] = v
	}
	return body
}

func (e *env) postDeposit(p person, st httpapi.Store, body map[string]any) response {
	e.t.Helper()
	return e.do("POST", storePath(st, "/deposits"), p.token, body)
}

func (e *env) takeDeposit(p person, st httpapi.Store, body map[string]any) httpapi.Deposit {
	e.t.Helper()
	r := e.postDeposit(p, st, body)
	r.want(http.StatusCreated, "")
	return decode[httpapi.Deposit](e.t, r)
}

func (e *env) cancelDeposit(p person, st httpapi.Store, id uuid.UUID, body map[string]any) response {
	e.t.Helper()
	return e.do("POST", storePath(st, "/deposits/"+id.String()+"/cancel"), p.token, body)
}

func payDeposit(d httpapi.Deposit) map[string]any {
	return map[string]any{"method": "DEPOSIT", "amount": d.Amount, "depositId": d.Id}
}

func (e *env) revenueToday(p person, st httpapi.Store) int64 {
	e.t.Helper()
	r := e.do("GET", storePath(st, "/sales/today"), p.token, nil)
	r.want(http.StatusOK, "")
	return decode[httpapi.SalesToday](e.t, r).Revenue
}

// TestDeposits_UC19_BR30: a deposit of 2.000.000 holds a phone of
// 21.000.000; it is not revenue until the phone is sold from it, with
// 19.000.000 more by transfer. Cancelling that sale gives the deposit back.
func TestDeposits_UC19_BR30(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	shop, iphone, _, units := e.phoneShop(boss)
	e.member(staff, boss.household, shop.Id, "STAFF")
	lan := e.newCustomer(staff, shop, "Chị Lan", "0912345678")
	a, b := units[0], units[1]

	body := depositBody(lan, a.Id, 2000000, nil)
	d := e.takeDeposit(staff, shop, body)
	if d.Status != httpapi.DepositStatusACTIVE || d.Amount != 2000000 || d.Customer.Name != "Chị Lan" || d.Serial != a.Serial ||
		d.ProductName != "iPhone 15" || d.SellPrice != 21000000 || d.CreatedByName == "" || d.Store.Name != shop.Name ||
		d.Method != httpapi.CollectionMethodCASH || d.Cancel != nil || d.AppliedOrderId != nil {
		t.Fatalf("deposit = %+v", d)
	}
	if got := e.scalar("SELECT concat(status, ' ', reserved_deposit_id = $2) FROM serial_units WHERE id = $1", a.Id, d.Id); got != "RESERVED t" {
		t.Errorf("unit = %s", got)
	}
	// BR-30: money in the till, not revenue.
	if got := e.scalar(`SELECT concat(direction, ' ', category, ' ', amount, ' ', method) FROM cash_entries
		WHERE ref_type = 'deposit' AND ref_id = $1`, d.Id); got != "INCOME DEPOSIT_RECEIVED 2000000 CASH" {
		t.Errorf("cash entry = %s", got)
	}
	if got := e.revenueToday(boss, shop); got != 0 {
		t.Errorf("revenue with a deposit = %d", got)
	}
	// BR-17: the same deposit again, or another under its id.
	e.postDeposit(staff, shop, body).want(http.StatusOK, "")
	e.postDeposit(staff, shop, depositBody(lan, a.Id, 2500000, map[string]any{"id": body["id"]})).
		want(http.StatusConflict, "DOCUMENT_ID_TAKEN")

	// BR-11: a held phone is held once, and sold only from its deposit; a
	// receipt of its serial is refused too.
	e.postDeposit(staff, shop, depositBody(lan, a.Id, 1000000, nil)).want(http.StatusConflict, "BR-11")
	r := e.postOrder(boss, shop, orderBody(nil, []map[string]any{transferPaid(21000000)}, unitLine(iphone, a.Id)))
	r.want(http.StatusConflict, "BR-11")
	e.postReceipt(boss, shop, receiptBody(nil, serialLine(iphone, a.Serial, 1))).want(http.StatusConflict, "BR-11")
	wantField(t, e.postDeposit(staff, shop, depositBody(lan, b.Id, 21000001, nil)), "amount")
	wantField(t, e.postDeposit(staff, shop, depositBody(lan, b.Id, 1, map[string]any{"method": "DEBT"})), "method")
	e.postDeposit(staff, shop, depositBody(lan, uuid.New(), 1, nil)).want(http.StatusUnprocessableEntity, "SERIAL_UNIT_NOT_FOUND")
	e.postDeposit(staff, shop, depositBody(httpapi.Customer{Id: uuid.New()}, b.Id, 1, nil)).
		want(http.StatusUnprocessableEntity, "CUSTOMER_NOT_FOUND")

	sum := decode[httpapi.DepositSummary](t, e.do("GET", storePath(shop, "/deposits/summary"), staff.token, nil))
	if sum.DepositCount != 1 || sum.Total != 2000000 {
		t.Errorf("Q2 summary = %+v", sum)
	}

	// BR-18: the DEPOSIT payment must match its deposit.
	other := e.newCustomer(boss, shop, "Anh Tuấn", "0987654321")
	sale := func(customer uuid.UUID, pays ...map[string]any) response {
		return e.postOrder(boss, shop, orderBody(map[string]any{"customerId": customer}, pays, unitLine(iphone, a.Id)))
	}
	for field, r := range map[string]response{
		"payments[0].amount": sale(lan.Id, map[string]any{"method": "DEPOSIT", "amount": 2500000, "depositId": d.Id}, transferPaid(18500000)),
		"customerId":         sale(other.Id, payDeposit(d), transferPaid(19000000)),
		"payments[0].depositId": e.postOrder(boss, shop, orderBody(map[string]any{"customerId": lan.Id},
			[]map[string]any{{"method": "DEPOSIT", "amount": 2000000, "depositId": uuid.New()}, transferPaid(19000000)}, unitLine(iphone, a.Id))),
	} {
		r.want(http.StatusUnprocessableEntity, "BR-18")
		if got := fieldNames(t, r); len(got) != 1 || got[0] != field {
			t.Errorf("BR-18 %s: fields %v", field, got)
		}
	}

	// UC-19: sold from the deposit: 2.000.000 off, 19.000.000 by transfer.
	order := e.sell(boss, shop, orderBody(map[string]any{"customerId": lan.Id}, []map[string]any{payDeposit(d), transferPaid(19000000)},
		unitLine(iphone, a.Id)))
	if order.Payments[0].Method != httpapi.SalePaymentMethodDEPOSIT || order.Payments[0].DepositId == nil || *order.Payments[0].DepositId != d.Id ||
		order.Total != 21000000 {
		t.Errorf("order payments = %+v", order.Payments)
	}
	if got := e.revenueToday(boss, shop); got != 21000000 {
		t.Errorf("revenue after the sale = %d", got)
	}
	got := decode[httpapi.Deposit](t, e.do("GET", storePath(shop, "/deposits/"+d.Id.String()), staff.token, nil))
	if got.Status != httpapi.DepositStatusAPPLIED || got.AppliedOrderId == nil || *got.AppliedOrderId != order.Id ||
		got.AppliedOrderNumber == nil || *got.AppliedOrderNumber != order.Number {
		t.Errorf("applied = %+v", got)
	}
	if got := e.scalar("SELECT concat(status, ' ', reserved_deposit_id IS NULL) FROM serial_units WHERE id = $1", a.Id); got != "SOLD t" {
		t.Errorf("unit sold from the deposit = %s", got)
	}
	// Taken off once.
	e.postOrder(boss, shop, orderBody(map[string]any{"customerId": lan.Id}, []map[string]any{payDeposit(d), transferPaid(19000000)},
		unitLine(iphone, b.Id))).want(http.StatusUnprocessableEntity, "BR-18")
	e.cancelDeposit(boss, shop, d.Id, map[string]any{"mode": "FORFEIT", "reason": "x"}).want(http.StatusConflict, "DEPOSIT_NOT_ACTIVE")

	// UC-20: the sale is cancelled; the deposit holds the phone again, its
	// money still in the till.
	entries := e.scalar("SELECT count(*) FROM cash_entries")
	e.cancel(boss, shop, order.Id, "Khách đổi ý").want(http.StatusOK, "")
	got = decode[httpapi.Deposit](t, e.do("GET", storePath(shop, "/deposits/"+d.Id.String()), staff.token, nil))
	if got.Status != httpapi.DepositStatusACTIVE || got.AppliedOrderId != nil {
		t.Errorf("deposit after the cancel = %+v", got)
	}
	if got := e.scalar("SELECT concat(status, ' ', reserved_deposit_id = $2) FROM serial_units WHERE id = $1", a.Id, d.Id); got != "RESERVED t" {
		t.Errorf("unit after the cancel = %s", got)
	}
	if after := e.scalar("SELECT count(*) FROM cash_entries"); after != entries {
		t.Errorf("cash entries %s → %s", entries, after)
	}
	if page := decode[httpapi.DepositPage](t, e.do("GET", storePath(shop, "/deposits?status=ACTIVE"), staff.token, nil)); len(page.Items) != 1 ||
		page.Items[0].Id != d.Id || page.Items[0].Serial != a.Serial || page.Items[0].CustomerName != "Chị Lan" {
		t.Errorf("active deposits = %+v", page)
	}
	if page := decode[httpapi.DepositPage](t, e.do("GET", storePath(shop, "/deposits?status=APPLIED"), staff.token, nil)); len(page.Items) != 0 {
		t.Errorf("applied deposits = %+v", page)
	}
	// And sells from it again.
	e.sell(boss, shop, orderBody(map[string]any{"customerId": lan.Id}, []map[string]any{payDeposit(d), transferPaid(19000000)},
		unitLine(iphone, a.Id)))
}

// TestDeposits_UC19_Q5_Cancel: refund, by default as received, or keep the
// money; staff cannot cancel.
func TestDeposits_UC19_Q5_Cancel(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	shop, _, _, units := e.phoneShop(boss)
	e.member(staff, boss.household, shop.Id, "STAFF")
	bank := e.bankAccount(boss, shop, "VCB", "0123456789")
	lan := e.newCustomer(staff, shop, "Chị Lan", "0912345678")
	a, b := units[0], units[1]

	wantField(t, e.postDeposit(staff, shop, depositBody(lan, a.Id, 2000000, map[string]any{"method": "BANK_TRANSFER"})), "accountId")
	wantField(t, e.postDeposit(staff, shop, depositBody(lan, a.Id, 2000000, map[string]any{"method": "BANK_TRANSFER",
		"accountId": uuid.New()})), "accountId")
	d := e.takeDeposit(staff, shop, depositBody(lan, a.Id, 2000000, map[string]any{"method": "BANK_TRANSFER", "accountId": bank}))
	if d.AccountName == nil || *d.AccountName != "VCB" || *d.AccountLast4 != "6789" {
		t.Errorf("account = %v", d.AccountName)
	}
	e.cancelDeposit(staff, shop, d.Id, map[string]any{"mode": "REFUND", "reason": "Khách đổi ý"}).want(http.StatusForbidden, "FORBIDDEN")
	wantField(t, e.cancelDeposit(boss, shop, d.Id, map[string]any{"mode": "REFUND", "reason": " "}), "reason")
	// The entity has a bank account: a transfer names it (M4 Q4).
	wantField(t, e.cancelDeposit(boss, shop, d.Id, map[string]any{"mode": "REFUND", "reason": "x", "refundMethod": "BANK_TRANSFER"}), "refundAccountId")
	e.cancelDeposit(boss, shop, uuid.New(), map[string]any{"mode": "REFUND", "reason": "x"}).want(http.StatusNotFound, "DEPOSIT_NOT_FOUND")

	// Q5: back as it came, to the same account.
	r := e.cancelDeposit(boss, shop, d.Id, map[string]any{"mode": "REFUND", "reason": "Khách đổi ý"})
	r.want(http.StatusOK, "")
	got := decode[httpapi.Deposit](t, r)
	if got.Status != httpapi.DepositStatusCANCELLED || got.Cancel == nil || got.Cancel.Mode != httpapi.REFUND ||
		*got.Cancel.RefundMethod != httpapi.CollectionMethodBANKTRANSFER || *got.Cancel.RefundAccountName != "VCB" ||
		got.Cancel.Reason != "Khách đổi ý" || got.Cancel.CancelledByName == "" {
		t.Errorf("refunded = %+v %+v", got, got.Cancel)
	}
	if got := e.scalar(`SELECT concat(direction, ' ', category, ' ', amount, ' ', method, ' ', account_id = $2) FROM cash_entries
		WHERE ref_type = 'deposit' AND ref_id = $1 AND category = 'DEPOSIT_REFUND'`, d.Id, bank); got != "EXPENSE DEPOSIT_REFUND 2000000 BANK_TRANSFER t" {
		t.Errorf("refund entry = %s", got)
	}
	if got := e.scalar("SELECT concat(status, ' ', reserved_deposit_id IS NULL) FROM serial_units WHERE id = $1", a.Id); got != "IN_STOCK t" {
		t.Errorf("unit after the refund = %s", got)
	}
	if got := e.scalar(`SELECT concat(reason, ' ', after->>'mode', ' ', before->>'amount') FROM audit_logs
		WHERE action = 'deposit.cancelled' AND target_id = $1`, d.Id); got != "Khách đổi ý REFUND 2000000" {
		t.Errorf("BR-26 audit = %s", got)
	}
	e.cancelDeposit(boss, shop, d.Id, map[string]any{"mode": "FORFEIT", "reason": "x"}).want(http.StatusConflict, "DEPOSIT_NOT_ACTIVE")

	// Refunded otherwise: in cash.
	d2 := e.takeDeposit(staff, shop, depositBody(lan, a.Id, 1000000, map[string]any{"method": "BANK_TRANSFER", "accountId": bank}))
	e.cancelDeposit(boss, shop, d2.Id, map[string]any{"mode": "REFUND", "reason": "x", "refundMethod": "CASH"}).want(http.StatusOK, "")
	if got := e.scalar(`SELECT concat(method, ' ', account_id IS NULL) FROM cash_entries WHERE ref_id = $1 AND category = 'DEPOSIT_REFUND'`,
		d2.Id); got != "CASH t" {
		t.Errorf("refund in cash = %s", got)
	}

	// Taken in cash, refunded to the bank account named.
	d4 := e.takeDeposit(staff, shop, depositBody(lan, a.Id, 500000, nil))
	e.cancelDeposit(boss, shop, d4.Id, map[string]any{"mode": "REFUND", "reason": "x", "refundMethod": "BANK_TRANSFER",
		"refundAccountId": bank}).want(http.StatusOK, "")
	if got := e.scalar(`SELECT concat(method, ' ', account_id = $2) FROM cash_entries WHERE ref_id = $1 AND category = 'DEPOSIT_REFUND'`,
		d4.Id, bank); got != "BANK_TRANSFER t" {
		t.Errorf("refund to the account = %s", got)
	}

	// Kept: no cash entry; the money stays as it came in.
	d3 := e.takeDeposit(staff, shop, depositBody(lan, b.Id, 3000000, nil))
	entries := e.scalar("SELECT count(*) FROM cash_entries")
	r = e.cancelDeposit(boss, shop, d3.Id, map[string]any{"mode": "FORFEIT", "reason": "Quá hẹn"})
	r.want(http.StatusOK, "")
	if got := decode[httpapi.Deposit](t, r); got.Cancel.Mode != httpapi.FORFEIT || got.Cancel.RefundMethod != nil {
		t.Errorf("kept = %+v", got.Cancel)
	}
	if after := e.scalar("SELECT count(*) FROM cash_entries"); after != entries {
		t.Errorf("cash entries %s → %s on a kept deposit", entries, after)
	}
	if got := e.scalar("SELECT status FROM serial_units WHERE id = $1", b.Id); got != "IN_STOCK" {
		t.Errorf("unit after keeping = %s", got)
	}

	// A store without serial.deposit takes none.
	bakery := e.newStore(boss, "fnb.bakery")
	e.postDeposit(boss, bakery, depositBody(lan, a.Id, 1, nil)).want(http.StatusNotFound, "CAPABILITY_MISSING")
	e.do("GET", storePath(bakery, "/deposits"), boss.token, nil).want(http.StatusNotFound, "CAPABILITY_MISSING")
	// BR-05: a suspended store takes no deposits.
	e.do("POST", storePath(shop, "/suspend"), boss.token, nil).want(http.StatusOK, "")
	e.postDeposit(boss, shop, depositBody(lan, a.Id, 1, nil)).want(http.StatusConflict, "STORE_SUSPENDED")
}

// TestDeposits_BR17_ParallelResend: one deposit sent five times at once is
// taken once; the others answer with it rather than find the phone held.
// The test holds the unit's lock until every request waits on it.
func TestDeposits_BR17_ParallelResend(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	shop, _, _, units := e.phoneShop(boss)
	lan := e.newCustomer(boss, shop, "Chị Lan", "0912345678")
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
	body := depositBody(lan, a.Id, 2000000, nil)
	done := make(chan []response)
	go func() { done <- parallel(5, func(int) response { return e.postDeposit(boss, shop, body) }) }()
	e.waitForLockWaiters(ctx, min(5, int(e.d.App.Config().MaxConns)), "FROM serial_units")
	if err := hold.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	codes := map[int]int{}
	for _, r := range <-done {
		codes[r.Code]++
		if d := decode[httpapi.Deposit](t, r); d.Id.String() != body["id"].(uuid.UUID).String() {
			t.Errorf("%d answered %+v", r.Code, d)
		}
	}
	if codes[http.StatusCreated] != 1 || codes[http.StatusOK] != 4 {
		t.Errorf("parallel resends: %v", codes)
	}
	if got := e.scalar("SELECT concat(count(*), ' ', (SELECT count(*) FROM cash_entries WHERE ref_type = 'deposit')) FROM deposits"); got != "1 1" {
		t.Errorf("deposits, entries = %s", got)
	}
}
