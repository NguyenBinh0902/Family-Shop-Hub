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

func (e *env) collect(p person, st httpapi.Store, body map[string]any) response {
	e.t.Helper()
	return e.do("POST", storePath(st, "/debt-collections"), p.token, body)
}

func collection(c httpapi.Customer, amount int64, method string, extra map[string]any) map[string]any {
	body := map[string]any{"id": kernel.NewID(), "customerId": c.Id, "amount": amount, "method": method}
	for k, v := range extra {
		body[k] = v
	}
	return body
}

// owe sells n delivery fees of 10.000 to c, all on credit.
func (e *env) owe(p person, st httpapi.Store, ship httpapi.Product, c httpapi.Customer, n int64) httpapi.Order {
	e.t.Helper()
	return e.sell(p, st, orderBody(map[string]any{"customerId": c.Id}, []map[string]any{debtPaid(n * 10000)},
		orderLine(ship, itoa(int(n)), 10000)))
}

// collectionRows counts what collections wrote: receipts, allocations and
// cash entries of debt collections.
func (e *env) collectionRows() string {
	e.t.Helper()
	return e.scalar(`SELECT concat((SELECT count(*) FROM debt_collections), ' ', (SELECT count(*) FROM debt_collection_allocations),
		' ', (SELECT count(*) FROM cash_entries WHERE category = 'DEBT_COLLECTION'))`)
}

// TestCollections_UC24_BR22_OldestFirst: debts of 100.000 (1 December) and
// 80.000 (5 December); 150.000 pays the first and 50.000 of the second, and
// goes into the cash book as a debt collection, not revenue (BR-31).
func TestCollections_UC24_BR22_OldestFirst(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0903333333")
	st, _, ship := e.bakery(boss)
	e.member(staff, boss.household, st.Id, "STAFF")
	lan := e.newCustomer(boss, st, "Chị Lan", "0912345678")
	a := e.owe(staff, st, ship, lan, 10)
	e.clock.advance(4 * 24 * time.Hour)
	b := e.owe(staff, st, ship, lan, 8)
	revenue := e.salesToday(boss, st).Revenue

	body := collection(lan, 150000, "CASH", map[string]any{"note": " Trả bớt "})
	r := e.collect(staff, st, body)
	r.want(http.StatusCreated, "")
	c := decode[httpapi.DebtCollection](t, r)
	if c.Amount != 150000 || c.DebtAfter != 30000 || c.Method != httpapi.CollectionMethodCASH || c.Note != "Trả bớt" ||
		c.Customer.Id != lan.Id || c.Customer.Name != "Chị Lan" || *c.Customer.Phone != "0912345678" ||
		c.CollectorName == "" || c.CreatedBy.String() != staff.id || !c.CreatedAt.Equal(e.clock.t) || c.Store.Name != st.Name ||
		c.AccountId != nil {
		t.Fatalf("collection = %+v", c)
	}
	if len(c.Allocations) != 2 || c.Allocations[0] != (httpapi.DebtAllocation{OrderId: a.Id, OrderNumber: a.Number, Amount: 100000}) ||
		c.Allocations[1] != (httpapi.DebtAllocation{OrderId: b.Id, OrderNumber: b.Number, Amount: 50000}) {
		t.Errorf("allocations = %+v", c.Allocations)
	}
	if got := e.receivableOf(a) + ", " + e.receivableOf(b); got != "100000 0 PAID 261201-001 t, 80000 30000 OPEN 261205-001 f" {
		t.Errorf("receivables = %s", got)
	}
	if got := e.scalar(`SELECT concat(direction, ' ', category, ' ', amount, ' ', method, ' ', source, ' ', ref_type, ' ',
		ref_id = $1::uuid, ' ', occurred_on, ' ', created_by = $2::uuid) FROM cash_entries WHERE category = 'DEBT_COLLECTION'`,
		c.Id, staff.id); got != "INCOME DEBT_COLLECTION 150000 CASH SYSTEM debt_collection t 2026-12-05 t" {
		t.Errorf("BR-31 cash entry = %s", got)
	}
	if got := e.salesToday(boss, st).Revenue; got != revenue {
		t.Errorf("BR-31: revenue moved from %d to %d", revenue, got)
	}
	if s := e.debtSummary(boss, st); s.CustomerCount != 1 || s.Total != 30000 {
		t.Errorf("summary = %+v", s)
	}

	// A resend is the same receipt (BR-17); the same id for another amount is not.
	r = e.collect(staff, st, body)
	r.want(http.StatusOK, "")
	if again := decode[httpapi.DebtCollection](t, r); again.Id != c.Id || again.DebtAfter != 30000 || len(again.Allocations) != 2 {
		t.Errorf("resend = %+v", again)
	}
	other := collection(lan, 10000, "CASH", map[string]any{"id": body["id"]})
	e.collect(staff, st, other).want(http.StatusConflict, "DOCUMENT_ID_TAKEN")
	if got := e.collectionRows(); got != "1 2 1" {
		t.Errorf("after resends: %s", got)
	}

	// The receipt prints again, at this store only.
	get := e.do("GET", storePath(st, "/debt-collections/"+c.Id.String()), staff.token, nil)
	get.want(http.StatusOK, "")
	if got := decode[httpapi.DebtCollection](t, get); got.Id != c.Id || len(got.Allocations) != 2 || got.DebtAfter != 30000 {
		t.Errorf("receipt = %+v", got)
	}
	e.do("GET", storePath(st, "/debt-collections/"+kernel.NewID().String()), staff.token, nil).
		want(http.StatusNotFound, "DEBT_COLLECTION_NOT_FOUND")
	tea := e.newStore(boss, "fnb.milk_tea")
	e.do("GET", storePath(tea, "/debt-collections/"+c.Id.String()), boss.token, nil).
		want(http.StatusNotFound, "DEBT_COLLECTION_NOT_FOUND")

	// BR-22: 50.000 when 30.000 is left, and anything where nothing is owed.
	r = e.collect(staff, st, collection(lan, 50000, "CASH", nil))
	r.want(http.StatusUnprocessableEntity, "BR-22")
	if !strings.Contains(r.Body.String(), "30.000 đ") || fieldNames(t, r)[0] != "amount" {
		t.Errorf("BR-22 = %s", r.Body.String())
	}
	e.collect(boss, tea, collection(lan, 10000, "CASH", nil)).want(http.StatusUnprocessableEntity, "BR-22")

	// The rest by transfer, into the entity's account (M4 plan Q4): the debt is paid.
	bank := e.bankAccount(boss, st, "VCB", "0123456789")
	wantField(t, e.collect(staff, st, collection(lan, 30000, "BANK_TRANSFER", nil)), "accountId")
	r = e.collect(staff, st, collection(lan, 30000, "BANK_TRANSFER", map[string]any{"accountId": bank}))
	r.want(http.StatusCreated, "")
	if c := decode[httpapi.DebtCollection](t, r); c.DebtAfter != 0 || *c.AccountName != "VCB" || *c.AccountLast4 != "6789" ||
		len(c.Allocations) != 1 || c.Allocations[0].OrderId != b.Id {
		t.Errorf("transfer = %+v", c)
	}
	if got := e.receivableOf(b); got != "80000 0 PAID 261205-001 t" {
		t.Errorf("second debt = %s", got)
	}
	if got := e.scalar("SELECT account_id = $1::uuid FROM cash_entries WHERE method = 'BANK_TRANSFER'", bank); got != "true" {
		t.Errorf("cash entry account = %s", got)
	}
	// An order whose debt was collected cannot be cancelled (UC-20).
	e.cancel(boss, st, a.Id, "Trả hàng").want(http.StatusConflict, "DEBT_COLLECTED")
	e.cancel(boss, st, b.Id, "Trả hàng").want(http.StatusConflict, "DEBT_COLLECTED")
}

// TestCollections_UC24_Refused: what a collection may not be, recording
// nothing.
func TestCollections_UC24_Refused(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, _, ship := e.bakery(boss)
	lan := e.newCustomer(boss, st, "Chị Lan", "0912345678")
	e.owe(boss, st, ship, lan, 5)

	wantField(t, e.collect(boss, st, collection(lan, 0, "CASH", nil)), "amount")
	wantField(t, e.collect(boss, st, collection(lan, 10000, "DEBT", nil)), "method")
	wantField(t, e.collect(boss, st, collection(lan, 10000, "CASH", map[string]any{"accountId": kernel.NewID()})), "accountId")
	wantField(t, e.collect(boss, st, collection(lan, 10000, "CASH", map[string]any{"id": uuid.New()})), "id")
	wantField(t, e.collect(boss, st, collection(lan, 10000, "CASH", map[string]any{"note": strings.Repeat("x", 501)})), "note")
	// A bank account is no wallet (M4 plan Q4).
	bank := e.bankAccount(boss, st, "VCB", "0123456789")
	wantField(t, e.collect(boss, st, collection(lan, 10000, "EWALLET", map[string]any{"accountId": bank})), "accountId")
	e.collect(boss, st, collection(httpapi.Customer{Id: kernel.NewID()}, 10000, "CASH", nil)).
		want(http.StatusNotFound, "CUSTOMER_NOT_FOUND")
	e.collect(e.person("0904444444"), st, collection(lan, 10000, "CASH", nil)).want(http.StatusForbidden, "FORBIDDEN")
	e.do("POST", storePath(st, "/suspend"), boss.token, nil).want(http.StatusOK, "")
	e.collect(boss, st, collection(lan, 10000, "CASH", nil)).want(http.StatusConflict, "STORE_SUSPENDED")

	if got := e.collectionRows() + " " + e.scalar("SELECT remaining_amount FROM receivables"); got != "0 0 0 50000" {
		t.Errorf("refused collections wrote: %s", got)
	}
}

// TestCollections_BR22_Parallel: ten collections of 30.000 at once against
// a debt of 100.000. The debts are locked first, so they queue: three are
// taken, seven are refused, and the debt never goes below what was paid.
func TestCollections_BR22_Parallel(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, _, ship := e.bakery(boss)
	lan := e.newCustomer(boss, st, "Chị Lan", "0912345678")
	o := e.owe(boss, st, ship, lan, 10)

	codes := map[int]int{}
	for _, r := range parallel(10, func(int) response { return e.collect(boss, st, collection(lan, 30000, "CASH", nil)) }) {
		codes[r.Code]++
	}
	if codes[http.StatusCreated] != 3 || codes[http.StatusUnprocessableEntity] != 7 {
		t.Errorf("parallel collections: %v", codes)
	}
	if got := e.receivableOf(o) + " " + e.collectionRows() + " " +
		e.scalar("SELECT sum(amount) FROM debt_collection_allocations"); got != "100000 10000 OPEN 261201-001 f 3 3 3 90000" {
		t.Errorf("after parallel collections: %s", got)
	}
}

// TestCollections_BR17_ParallelResend: one collection of the whole debt
// sent five times at once is recorded once; the others answer with it
// rather than find nothing left to collect (BR-22). The test holds the
// debt's row until every request is waiting on it, so they truly overlap:
// all of them have found no receipt yet, and the ones after the first must
// look again once the lock is theirs.
func TestCollections_BR17_ParallelResend(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, _, ship := e.bakery(boss)
	lan := e.newCustomer(boss, st, "Chị Lan", "0912345678")
	o := e.owe(boss, st, ship, lan, 10)

	ctx := context.Background()
	hold, err := e.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hold.Rollback(ctx) }()
	if _, err := hold.Exec(ctx, "SELECT 1 FROM receivables WHERE order_id = $1 FOR UPDATE", o.Id); err != nil {
		t.Fatal(err)
	}
	body := collection(lan, 100000, "CASH", nil)
	done := make(chan []response)
	go func() { done <- parallel(5, func(int) response { return e.collect(boss, st, body) }) }()
	want := min(5, int(e.d.App.Config().MaxConns))
	e.waitForLockWaiters(ctx, want, "FROM receivables")
	if err := hold.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	codes := map[int]int{}
	for _, r := range <-done {
		codes[r.Code]++
		if c := decode[httpapi.DebtCollection](t, r); c.Id.String() != body["id"].(uuid.UUID).String() || c.DebtAfter != 0 ||
			len(c.Allocations) != 1 {
			t.Errorf("%d answered %+v", r.Code, c)
		}
	}
	if codes[http.StatusCreated] != 1 || codes[http.StatusOK] != 4 {
		t.Errorf("parallel resends: %v", codes)
	}
	if got := e.receivableOf(o) + " " + e.collectionRows(); got != "100000 0 PAID 261201-001 t 1 1 1" {
		t.Errorf("after parallel resends: %s", got)
	}
}

// waitForLockWaiters waits until n requests wait on a lock in a statement
// containing part. Counting every lock wait is not enough: requests with
// the same session queue on its row too, before they reach the statement
// a test holds a lock against.
func (e *env) waitForLockWaiters(ctx context.Context, n int, part string) {
	e.t.Helper()
	for waiting, start := 0, time.Now(); waiting < n; {
		if time.Since(start) > 10*time.Second {
			e.t.Fatalf("only %d of %d requests waiting on %q", waiting, n, part)
		}
		time.Sleep(20 * time.Millisecond)
		if err := e.d.Owner.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock' AND strpos(query, $1) > 0`, part).Scan(&waiting); err != nil {
			e.t.Fatal(err)
		}
	}
}
