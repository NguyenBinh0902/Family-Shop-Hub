package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/httpapi"
)

func cashEntry(direction, category string, amount int64, on string, extra map[string]any) map[string]any {
	body := map[string]any{"id": kernel.NewID(), "direction": direction, "category": category, "amount": amount,
		"method": "CASH", "occurredOn": on}
	for k, v := range extra {
		body[k] = v
	}
	return body
}

func (e *env) postCash(p person, st httpapi.Store, body map[string]any) response {
	e.t.Helper()
	return e.do("POST", storePath(st, "/cash-entries"), p.token, body)
}

func (e *env) writeCash(p person, st httpapi.Store, body map[string]any) httpapi.CashEntry {
	e.t.Helper()
	r := e.postCash(p, st, body)
	r.want(http.StatusCreated, "")
	return decode[httpapi.CashEntry](e.t, r)
}

func (e *env) adjust(p person, st httpapi.Store, id uuid.UUID, body map[string]any) response {
	e.t.Helper()
	return e.do("POST", storePath(st, "/cash-entries/"+id.String()+"/adjustments"), p.token, body)
}

func adjustment(amount int64, reason string) map[string]any {
	return map[string]any{"id": kernel.NewID(), "amount": amount, "reason": reason}
}

func (e *env) book(p person, st httpapi.Store, query string) httpapi.CashBook {
	e.t.Helper()
	r := e.do("GET", storePath(st, "/cash-entries?"+query), p.token, nil)
	r.want(http.StatusOK, "")
	return decode[httpapi.CashBook](e.t, r)
}

// TestCashEntries_UC26_BR23_Q4_RentAdjusted: rent of 5.000.000 written on
// 1 December by mistake for 4.500.000 is adjusted by −500.000 the next
// day: the entry keeps its amount, the month's rent is 4.500.000 and the
// audit log has the reason (BR-23, BR-26).
func TestCashEntries_UC26_BR23_Q4_RentAdjusted(t *testing.T) {
	e := newEnv(t)
	boss, manager, staff := e.person(phone), e.person("0902222222"), e.person("0903333333")
	st := e.newStore(boss, "fnb.bakery")
	e.member(manager, boss.household, st.Id, "MANAGER")
	e.member(staff, boss.household, st.Id, "STAFF")

	body := cashEntry("EXPENSE", "RENT", 5000000, "2026-12-01", map[string]any{"note": " Tháng 12 "})
	e.postCash(staff, st, body).want(http.StatusForbidden, "FORBIDDEN")
	rent := e.writeCash(manager, st, body)
	if rent.Direction != httpapi.EXPENSE || rent.Category != httpapi.RENT || rent.Amount != 5000000 || rent.Source != httpapi.MANUAL ||
		rent.OccurredOn.String() != "2026-12-01" || rent.Note != "Tháng 12" || rent.CreatedByName == "" || rent.AdjustsEntryId != nil ||
		rent.RefType != nil || rent.CreatedBy.String() != manager.id {
		t.Fatalf("entry = %+v", rent)
	}
	// A resend is the same entry (BR-17); the same id for another amount is not.
	e.postCash(manager, st, body).want(http.StatusOK, "")
	other := cashEntry("EXPENSE", "RENT", 4500000, "2026-12-01", map[string]any{"id": body["id"]})
	e.postCash(manager, st, other).want(http.StatusConflict, "DOCUMENT_ID_TAKEN")

	e.clock.advance(24 * time.Hour)
	fix := adjustment(-500000, " Ghi nhầm số tiền ")
	e.adjust(staff, st, rent.Id, fix).want(http.StatusForbidden, "FORBIDDEN")
	r := e.adjust(manager, st, rent.Id, fix)
	r.want(http.StatusCreated, "")
	d := decode[httpapi.CashEntryDetail](t, r)
	if d.Entry.Amount != 5000000 || d.Total != 4500000 || !d.Adjustable || len(d.Adjustments) != 1 {
		t.Fatalf("detail = %+v", d)
	}
	if a := d.Adjustments[0]; a.Amount != -500000 || a.Note != "Ghi nhầm số tiền" || a.OccurredOn.String() != "2026-12-02" ||
		a.AdjustsEntryId == nil || *a.AdjustsEntryId != rent.Id || a.Category != httpapi.RENT || a.Direction != httpapi.EXPENSE ||
		a.Method != httpapi.CollectionMethodCASH || a.Source != httpapi.MANUAL {
		t.Errorf("adjustment = %+v", a)
	}
	if got := e.scalar("SELECT concat(amount, ' ', occurred_on, ' ', note) FROM cash_entries WHERE id = $1", rent.Id); got != "5000000 2026-12-01 Tháng 12" {
		t.Errorf("BR-23: the entry changed: %s", got)
	}
	if got := e.scalar(`SELECT concat(action, ' ', actor_id = $2::uuid, ' ', reason, ' ', before->>'total', ' ', after->>'total')
		FROM audit_logs WHERE target_id = $1`, rent.Id, manager.id); got != "cash_entry.adjusted t Ghi nhầm số tiền 5000000 4500000" {
		t.Errorf("BR-26 audit = %s", got)
	}
	if b := e.book(manager, st, "category=RENT"); b.Expense != 4500000 || b.Income != 0 || len(b.Items) != 2 ||
		b.Items[0].Id != d.Adjustments[0].Id || b.Items[1].Id != rent.Id {
		t.Errorf("Q12 book = %+v", b)
	}

	// A resend of the adjustment is the same one; another reason under its id is not.
	e.adjust(manager, st, rent.Id, fix).want(http.StatusOK, "")
	e.adjust(manager, st, rent.Id, map[string]any{"id": fix["id"], "amount": -500000, "reason": "Khác"}).
		want(http.StatusConflict, "DOCUMENT_ID_TAKEN")
	e.adjust(manager, st, rent.Id, map[string]any{"id": rent.Id, "amount": -1, "reason": "x"}).
		want(http.StatusConflict, "DOCUMENT_ID_TAKEN")
	e.adjust(manager, st, kernel.NewID(), fix).want(http.StatusConflict, "DOCUMENT_ID_TAKEN") // its id, another entry

	// Q4: down to zero, which cancels the entry, and not below.
	wantField(t, e.adjust(manager, st, rent.Id, adjustment(-4500001, "Hủy")), "amount")
	wantField(t, e.adjust(manager, st, rent.Id, adjustment(100, "  ")), "reason")
	r = e.adjust(boss, st, rent.Id, adjustment(-4500000, "Hủy phiếu"))
	r.want(http.StatusCreated, "")
	if d := decode[httpapi.CashEntryDetail](t, r); d.Total != 0 || len(d.Adjustments) != 2 {
		t.Errorf("cancelled = %+v", d)
	}
	if got := e.scalar(`SELECT concat(before->>'total', ' ', after->>'total', ' ', after->>'amount') FROM audit_logs
		WHERE target_id = $1 AND reason = 'Hủy phiếu'`, rent.Id); got != "4500000 0 -4500000" {
		t.Errorf("second audit = %s", got)
	}
	// An adjustment is not adjusted, and an entry of another store is not found.
	e.adjust(manager, st, d.Adjustments[0].Id, adjustment(1, "x")).want(http.StatusConflict, "CASH_ENTRY_NOT_ADJUSTABLE")
	e.adjust(manager, st, kernel.NewID(), adjustment(1, "x")).want(http.StatusNotFound, "CASH_ENTRY_NOT_FOUND")
	tea := e.newStore(boss, "fnb.milk_tea")
	e.adjust(boss, tea, rent.Id, adjustment(1, "x")).want(http.StatusNotFound, "CASH_ENTRY_NOT_FOUND")

	// The detail; an adjustment's has no adjustments of its own.
	get := e.do("GET", storePath(st, "/cash-entries/"+rent.Id.String()), manager.token, nil)
	get.want(http.StatusOK, "")
	if got := decode[httpapi.CashEntryDetail](t, get); got.Total != 0 || len(got.Adjustments) != 2 || got.Entry.Id != rent.Id {
		t.Errorf("detail = %+v", got)
	}
	get = e.do("GET", storePath(st, "/cash-entries/"+d.Adjustments[0].Id.String()), manager.token, nil)
	if got := decode[httpapi.CashEntryDetail](t, get); got.Adjustable || len(got.Adjustments) != 0 || got.Total != -500000 {
		t.Errorf("adjustment detail = %+v", got)
	}
	e.do("GET", storePath(st, "/cash-entries/"+kernel.NewID().String()), manager.token, nil).want(http.StatusNotFound, "CASH_ENTRY_NOT_FOUND")
	e.do("GET", storePath(st, "/cash-entries/"+rent.Id.String()), staff.token, nil).want(http.StatusForbidden, "FORBIDDEN")

	// UC-26: there is no way to change or remove an entry.
	for _, method := range []string{"PUT", "PATCH", "DELETE"} {
		if r := e.do(method, storePath(st, "/cash-entries/"+rent.Id.String()), boss.token, map[string]any{}); r.Code != http.StatusNotFound &&
			r.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d", method, r.Code)
		}
	}
	if got := e.scalar("SELECT concat(count(*), ' ', sum(amount)) FROM cash_entries"); got != "3 0" {
		t.Errorf("entries = %s", got)
	}
}

// TestCashEntries_UC26_SystemEntries: a purchase payment and a debt
// collection show in the book with the document they come from, and are
// not adjusted by hand (Q4, Q12).
func TestCashEntries_UC26_SystemEntries(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, _, ship := e.bakery(boss) // received 10 loaves for 90.000 in cash
	lan := e.newCustomer(boss, st, "Chị Lan", "0912345678")
	e.owe(boss, st, ship, lan, 5)
	c := e.collect(boss, st, collection(lan, 50000, "CASH", nil))
	c.want(http.StatusCreated, "")
	receipt := decode[httpapi.DebtCollection](t, c)

	b := e.book(boss, st, "")
	if b.From.String() != "2026-12-01" || b.To.String() != "2026-12-01" || b.Income != 50000 || b.Expense != 90000 || len(b.Items) != 2 {
		t.Fatalf("book = %+v", b)
	}
	refs := map[string]httpapi.CashEntry{}
	for _, it := range b.Items {
		if it.Source != httpapi.SYSTEM || it.RefType == nil || it.RefId == nil {
			t.Fatalf("system entry = %+v", it)
		}
		refs[*it.RefType] = it
	}
	if got := refs["debt_collection"]; *got.RefId != receipt.Id || got.Category != httpapi.DEBTCOLLECTION || got.Direction != httpapi.INCOME {
		t.Errorf("collection entry = %+v", got)
	}
	payment, ok := refs["purchase_receipt"]
	if !ok || payment.Category != httpapi.PURCHASEPAYMENT {
		t.Fatalf("purchase entry = %+v", refs)
	}
	e.adjust(boss, st, payment.Id, adjustment(-1000, "x")).want(http.StatusConflict, "CASH_ENTRY_NOT_ADJUSTABLE")
	if b := e.book(boss, st, "category=PURCHASE_PAYMENT"); b.Expense != 90000 || b.Income != 0 || len(b.Items) != 1 {
		t.Errorf("book of purchase payments = %+v", b)
	}
	get := e.do("GET", storePath(st, "/cash-entries/"+payment.Id.String()), boss.token, nil)
	if got := decode[httpapi.CashEntryDetail](t, get); got.Adjustable || got.Total != 90000 {
		t.Errorf("system detail = %+v", got)
	}
	// A system entry's id is no manual entry's.
	e.postCash(boss, st, cashEntry("EXPENSE", "RENT", 90000, "2026-12-01", map[string]any{"id": payment.Id})).
		want(http.StatusConflict, "DOCUMENT_ID_TAKEN")
}

// TestCashEntries_UC26_Refused: what a manual entry may not be, writing
// nothing.
func TestCashEntries_UC26_Refused(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.bakery")
	bank := e.bankAccount(boss, st, "VCB", "0123456789")

	for field, body := range map[string]map[string]any{
		"category":   cashEntry("INCOME", "DEBT_COLLECTION", 1000, "2026-12-01", nil), // a system category
		"amount":     cashEntry("EXPENSE", "RENT", 0, "2026-12-01", nil),
		"occurredOn": cashEntry("EXPENSE", "RENT", 1000, "2026-12-02", nil), // tomorrow in Vietnam
		"note":       cashEntry("EXPENSE", "RENT", 1000, "2026-12-01", map[string]any{"note": strings.Repeat("x", 501)}),
		"id":         cashEntry("EXPENSE", "RENT", 1000, "2026-12-01", map[string]any{"id": uuid.New()}),
		"accountId":  cashEntry("EXPENSE", "RENT", 1000, "2026-12-01", map[string]any{"method": "BANK_TRANSFER"}),
		"direction":  cashEntry("BOTH", "RENT", 1000, "2026-12-01", nil),
		"method":     cashEntry("EXPENSE", "RENT", 1000, "2026-12-01", map[string]any{"method": "DEBT"}),
	} {
		if got := fieldNames(t, e.postCash(boss, st, body)); len(got) != 1 || got[0] != field {
			t.Errorf("%s: fields %v", field, got)
		}
	}
	wantField(t, e.postCash(boss, st, cashEntry("INCOME", "RENT", 1000, "2026-12-01", nil)), "category")
	wantField(t, e.postCash(boss, st, cashEntry("EXPENSE", "RENT", 1000, "2026-12-01", map[string]any{"accountId": bank})), "accountId")
	wantField(t, e.postCash(boss, st, cashEntry("EXPENSE", "RENT", 1000, "2026-12-01",
		map[string]any{"method": "EWALLET", "accountId": bank})), "accountId")
	// Long ago is fine; a transfer names the account (M4 plan Q4).
	old := e.writeCash(boss, st, cashEntry("EXPENSE", "UTILITIES", 1000, "2025-01-31",
		map[string]any{"method": "BANK_TRANSFER", "accountId": bank}))
	if old.AccountName == nil || *old.AccountName != "VCB" || *old.AccountLast4 != "6789" {
		t.Errorf("account = %+v", old)
	}

	e.postCash(e.person("0904444444"), st, cashEntry("EXPENSE", "RENT", 1000, "2026-12-01", nil)).want(http.StatusForbidden, "FORBIDDEN")
	e.do("POST", storePath(st, "/suspend"), boss.token, nil).want(http.StatusOK, "")
	e.postCash(boss, st, cashEntry("EXPENSE", "RENT", 1000, "2026-12-01", nil)).want(http.StatusConflict, "STORE_SUSPENDED")
	e.adjust(boss, st, old.Id, adjustment(-1, "x")).want(http.StatusConflict, "STORE_SUSPENDED")
	if got := e.scalar("SELECT count(*) FROM cash_entries"); got != "1" {
		t.Errorf("%s entries", got)
	}
}

// TestCashEntries_Q12_Book: a range of days, newest first, by pages, with
// the totals of the whole range.
func TestCashEntries_Q12_Book(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.bakery")
	november := e.writeCash(boss, st, cashEntry("EXPENSE", "SALARY", 7000000, "2026-11-30", nil))
	e.clock.advance(4 * 24 * time.Hour) // 5 December
	rent := e.writeCash(boss, st, cashEntry("EXPENSE", "RENT", 5000000, "2026-12-01", nil))
	power := e.writeCash(boss, st, cashEntry("EXPENSE", "UTILITIES", 800000, "2026-12-03", nil))
	scrap := e.writeCash(boss, st, cashEntry("INCOME", "OTHER_INCOME", 200000, "2026-12-03", nil))

	b := e.book(boss, st, "limit=2")
	if b.From.String() != "2026-12-01" || b.To.String() != "2026-12-05" || b.Expense != 5800000 || b.Income != 200000 ||
		len(b.Items) != 2 || b.NextCursor == nil {
		t.Fatalf("first page = %+v", b)
	}
	// Same day: the later id first.
	if b.Items[0].Id != scrap.Id || b.Items[1].Id != power.Id {
		t.Errorf("order = %v, %v", b.Items[0].Category, b.Items[1].Category)
	}
	next := e.book(boss, st, "limit=2&cursor="+b.NextCursor.String())
	if len(next.Items) != 1 || next.Items[0].Id != rent.Id || next.NextCursor != nil {
		t.Errorf("second page = %+v", next)
	}
	all := e.book(boss, st, "from=2026-11-01&to=2026-12-31")
	if all.Expense != 12800000 || len(all.Items) != 4 || all.Items[3].Id != november.Id {
		t.Errorf("two months = %+v", all)
	}
	if b := e.book(boss, st, "from=2026-11-30&to=2026-11-30&category=SALARY"); b.Expense != 7000000 || len(b.Items) != 1 {
		t.Errorf("salary of 30 November = %+v", b)
	}
	if b := e.book(boss, st, "category=SALARY"); b.Expense != 0 || len(b.Items) != 0 {
		t.Errorf("salary this month = %+v", b)
	}
	wantField(t, e.do("GET", storePath(st, "/cash-entries?from=2026-12-05&to=2026-12-01"), boss.token, nil), "from")
	wantField(t, e.do("GET", storePath(st, "/cash-entries?category=LOTTERY"), boss.token, nil), "category")
	wantField(t, e.do("GET", storePath(st, "/cash-entries?limit=101"), boss.token, nil), "limit")
	staff := e.person("0903333333")
	e.member(staff, boss.household, st.Id, "STAFF")
	e.do("GET", storePath(st, "/cash-entries"), staff.token, nil).want(http.StatusForbidden, "FORBIDDEN")
}

// TestCashEntries_Q4_ParallelAdjustments: ten adjustments of −300.000 at
// once against an entry of 1.000.000 queue on the entry, so three are taken
// and the entry never goes below zero.
func TestCashEntries_Q4_ParallelAdjustments(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.bakery")
	rent := e.writeCash(boss, st, cashEntry("EXPENSE", "RENT", 1000000, "2026-12-01", nil))

	codes := map[int]int{}
	for _, r := range parallel(10, func(int) response { return e.adjust(boss, st, rent.Id, adjustment(-300000, "Bớt")) }) {
		codes[r.Code]++
	}
	if codes[http.StatusCreated] != 3 || codes[http.StatusUnprocessableEntity] != 7 {
		t.Errorf("parallel adjustments: %v", codes)
	}
	if got := e.scalar("SELECT concat(count(*), ' ', sum(amount)) FROM cash_entries"); got != "4 100000" {
		t.Errorf("entries: %s", got)
	}
}

// TestCashEntries_BR17_ParallelAdjustmentResend: one adjustment down to
// zero sent five times at once is recorded once; the others answer with it
// rather than find the entry would go below zero. The test holds the
// entry's lock until every request waits on it, so they truly overlap.
func TestCashEntries_BR17_ParallelAdjustmentResend(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.bakery")
	rent := e.writeCash(boss, st, cashEntry("EXPENSE", "RENT", 1000000, "2026-12-01", nil))

	ctx := context.Background()
	hold, err := e.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hold.Rollback(ctx) }()
	if _, err := hold.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1::text, 0))", rent.Id.String()); err != nil {
		t.Fatal(err)
	}
	body := adjustment(-1000000, "Hủy phiếu")
	done := make(chan []response)
	go func() { done <- parallel(5, func(int) response { return e.adjust(boss, st, rent.Id, body) }) }()
	want := min(5, int(e.d.App.Config().MaxConns))
	e.waitForLockWaiters(ctx, want, "pg_advisory_xact_lock")
	if err := hold.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	codes := map[int]int{}
	for _, r := range <-done {
		codes[r.Code]++
		if d := decode[httpapi.CashEntryDetail](t, r); d.Entry.Id != rent.Id || d.Total != 0 || len(d.Adjustments) != 1 ||
			d.Adjustments[0].Id.String() != body["id"].(uuid.UUID).String() {
			t.Errorf("%d answered %+v", r.Code, d)
		}
	}
	if codes[http.StatusCreated] != 1 || codes[http.StatusOK] != 4 {
		t.Errorf("parallel resends: %v", codes)
	}
	if got := e.scalar("SELECT concat(count(*), ' ', sum(amount)) FROM cash_entries"); got != "2 0" {
		t.Errorf("entries: %s", got)
	}
}

// TestCashEntries_BR17_InsertRace: an entry whose id another transaction
// takes while this one writes is answered as a resend of that one: here
// with other content, so DOCUMENT_ID_TAKEN. The other transaction holds the
// id uncommitted until the request waits on it.
func TestCashEntries_BR17_InsertRace(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.bakery")
	body := cashEntry("EXPENSE", "RENT", 1000000, "2026-12-01", nil)

	ctx := context.Background()
	hold, err := e.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hold.Rollback(ctx) }()
	if _, err := hold.Exec(ctx, `INSERT INTO cash_entries (id, household_id, store_id, direction, category, amount, method,
		occurred_on, source, request_hash, created_by, created_at)
		VALUES ($1, $2, $3, 'EXPENSE', 'SALARY', 1, 'CASH', '2026-12-01', 'MANUAL', sha256('x'), $4, now())`,
		body["id"], boss.household, st.Id, boss.id); err != nil {
		t.Fatal(err)
	}
	done := make(chan response)
	go func() { done <- e.postCash(boss, st, body) }()
	e.waitForLockWaiters(ctx, 1, "INSERT INTO cash_entries")
	if err := hold.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	(<-done).want(http.StatusConflict, "DOCUMENT_ID_TAKEN")
}
