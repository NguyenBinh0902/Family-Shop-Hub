package main

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/platform/problem"
)

func (e *env) postCustomer(p person, st httpapi.Store, body map[string]any) response {
	e.t.Helper()
	return e.do("POST", storePath(st, "/customers"), p.token, body)
}

// newCustomer adds a customer and fails unless it is new.
func (e *env) newCustomer(p person, st httpapi.Store, name, phone string) httpapi.Customer {
	e.t.Helper()
	r := e.postCustomer(p, st, map[string]any{"name": name, "phone": phone})
	r.want(http.StatusCreated, "")
	c := decode[httpapi.CustomerCreated](e.t, r)
	if c.Existing {
		e.t.Fatalf("new customer %s reported as existing", name)
	}
	return c.Customer
}

func (e *env) findCustomers(p person, st httpapi.Store, query string) httpapi.CustomerPage {
	e.t.Helper()
	r := e.do("GET", storePath(st, "/customers?"+query), p.token, nil)
	r.want(http.StatusOK, "")
	return decode[httpapi.CustomerPage](e.t, r)
}

func hitNames(p httpapi.CustomerPage) []string {
	var out []string
	for _, h := range p.Items {
		out = append(out, h.Name)
	}
	return out
}

func q(text string) string { return "q=" + url.QueryEscape(text) }

func TestCustomers_UC22_BR20_SharedByTheHousehold(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	phones, tea := e.newStore(boss, "serial.phone"), e.newStore(boss, "fnb.milk_tea")
	e.member(staff, boss.household, tea.Id, "STAFF")

	lan := e.newCustomer(boss, phones, " Chị Lan ", "0912345678")
	if lan.Name != "Chị Lan" || lan.Phone == nil || *lan.Phone != "0912345678" || lan.Note != "" || !lan.CreatedAt.Equal(e.clock.t) {
		t.Errorf("customer = %+v", lan)
	}
	if got := e.scalar("SELECT created_in_store_id FROM customers WHERE id = $1", lan.Id); got != phones.Id.String() {
		t.Errorf("created in %s", got)
	}

	// The tea shop's staff find the phone shop's customer by the first
	// digits, by an unaccented name, by +84 (UC-22).
	for _, query := range []string{"0912", "091 234", "+84912", "lan", "chi LAN", "Chị"} {
		got := e.findCustomers(staff, tea, q(query))
		if len(got.Items) != 1 || got.Items[0].Id != lan.Id || got.Items[0].Name != "Chị Lan" || *got.Items[0].Phone != *lan.Phone ||
			got.Items[0].Debt != 0 {
			t.Errorf("%q finds %+v", query, got.Items)
		}
	}
	for _, query := range []string{"0913", "912", "Lan Anh", "84912"} {
		if got := e.findCustomers(staff, tea, q(query)); len(got.Items) != 0 {
			t.Errorf("%q finds %+v", query, got.Items)
		}
	}

	// BR-20: the same phone, typed differently, gives back Chị Lan as she is.
	r := e.postCustomer(staff, tea, map[string]any{"name": "Lan trà sữa", "phone": "0912 345 678", "note": "x"})
	r.want(http.StatusOK, "")
	if got := decode[httpapi.CustomerCreated](t, r); !got.Existing || got.Customer.Id != lan.Id || got.Customer.Name != "Chị Lan" ||
		got.Customer.Note != "" {
		t.Errorf("same phone: %+v", got)
	}
	// Customers without a phone are never merged.
	e.newCustomer(staff, tea, "Khách lẻ", "")
	e.newCustomer(staff, tea, "Khách lẻ", "")
	if got := e.scalar("SELECT count(*) FROM customers"); got != "3" {
		t.Errorf("%s customers", got)
	}

	// BR-01: another household sees none of them.
	other := e.person("0903333333")
	otherStore := e.newStore(other, "fnb.milk_tea")
	if got := e.findCustomers(other, otherStore, q("0912")); len(got.Items) != 0 {
		t.Errorf("another household finds %+v", got.Items)
	}
	e.do("GET", storePath(otherStore, "/customers/"+lan.Id.String()), other.token, nil).want(http.StatusNotFound, "CUSTOMER_NOT_FOUND")
	// ... and may hold the same phone itself.
	e.newCustomer(other, otherStore, "Lan khác", "0912345678")
	e.do("GET", storePath(tea, "/customers"), e.person("0905555555").token, nil).want(http.StatusForbidden, "FORBIDDEN")
}

func TestCustomers_UC22_Validation(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.milk_tea")
	r := e.postCustomer(boss, st, map[string]any{"name": " ", "phone": "12345"})
	r.want(http.StatusUnprocessableEntity, "VALIDATION")
	if got := fieldNames(t, r); !slices.Equal(got, []string{"name", "phone"}) {
		t.Errorf("fields = %v", got)
	}
	if got := e.scalar("SELECT count(*) FROM customers"); got != "0" {
		t.Errorf("%s customers", got)
	}
	e.do("GET", storePath(st, "/customers?limit=101"), boss.token, nil).want(http.StatusUnprocessableEntity, "VALIDATION")

	e.exec("UPDATE stores SET status = 'SUSPENDED' WHERE id = $1", st.Id)
	e.postCustomer(boss, st, map[string]any{"name": "Lan"}).want(http.StatusConflict, "STORE_SUSPENDED")
}

func TestCustomers_Q2_Edit(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	st := e.newStore(boss, "fnb.milk_tea")
	e.member(staff, boss.household, st.Id, "STAFF")
	lan := e.newCustomer(boss, st, "Lan", "0912345678")
	e.newCustomer(boss, st, "Hoa", "0987654321")

	e.clock.advance(time.Hour)
	path := storePath(st, "/customers/"+lan.Id.String())
	r := e.do("PATCH", path, staff.token, map[string]any{"name": "Chị Lan", "phone": "+84 913 000 111", "note": "Nợ hay trả"})
	r.want(http.StatusOK, "")
	got := decode[httpapi.Customer](t, r)
	if got.Name != "Chị Lan" || *got.Phone != "0913000111" || got.Note != "Nợ hay trả" || !got.CreatedAt.Equal(lan.CreatedAt) {
		t.Errorf("edited = %+v", got)
	}
	if updated := e.scalar("SELECT updated_at = $2 FROM customers WHERE id = $1", lan.Id, e.clock.t); updated != "true" {
		t.Error("updated_at not set")
	}
	// The old number is free again; Hoa's is not (BR-20).
	e.newCustomer(boss, st, "Khách mới", "0912345678")
	e.do("PATCH", path, staff.token, map[string]any{"name": "Chị Lan", "phone": "0987 654 321"}).want(http.StatusConflict, "PHONE_TAKEN")
	e.do("PATCH", path, staff.token, map[string]any{"name": "", "phone": "1"}).want(http.StatusUnprocessableEntity, "VALIDATION")
	e.do("PATCH", storePath(st, "/customers/"+kernel.NewID().String()), staff.token, map[string]any{"name": "x"}).
		want(http.StatusNotFound, "CUSTOMER_NOT_FOUND")
	// Clearing the phone is allowed.
	r = e.do("PATCH", path, staff.token, map[string]any{"name": "Chị Lan"})
	r.want(http.StatusOK, "")
	if got := decode[httpapi.Customer](t, r); got.Phone != nil || got.Note != "" {
		t.Errorf("cleared = %+v", got)
	}
}

// TestCustomers_BR20_ParallelSamePhone: requests racing to add one phone
// make one customer and all get it back.
func TestCustomers_BR20_ParallelSamePhone(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.milk_tea")
	rs := parallel(10, func(int) response {
		return e.postCustomer(boss, st, map[string]any{"name": "Lan", "phone": "0912345678"})
	})
	created, ids := 0, map[uuid.UUID]bool{}
	for _, r := range rs {
		switch r.Code {
		case http.StatusCreated:
			created++
		case http.StatusOK:
		default:
			t.Fatalf("status %d: %s", r.Code, r.Body)
		}
		ids[decode[httpapi.CustomerCreated](t, r).Customer.Id] = true
	}
	if created != 1 || len(ids) != 1 || e.scalar("SELECT count(*) FROM customers") != "1" {
		t.Errorf("created %d, ids %d", created, len(ids))
	}
}

func TestCustomers_Q7_Paging(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.milk_tea")
	for _, name := range []string{"Cường", "An", "Bình", "An"} {
		e.newCustomer(boss, st, name, "")
	}
	first := e.findCustomers(boss, st, "limit=3")
	if got := hitNames(first); !slices.Equal(got, []string{"An", "An", "Bình"}) || first.NextCursor == nil {
		t.Fatalf("first page %v, cursor %v", got, first.NextCursor)
	}
	second := e.findCustomers(boss, st, "limit=3&cursor="+first.NextCursor.String())
	if got := hitNames(second); !slices.Equal(got, []string{"Cường"}) || second.NextCursor != nil {
		t.Errorf("second page %v, cursor %v", got, second.NextCursor)
	}
	if got := e.findCustomers(boss, st, "owing=true"); len(got.Items) != 0 {
		t.Errorf("owing: %v", hitNames(got))
	}
}

// fieldNames lists, sorted, the fields an error response names.
func fieldNames(t *testing.T, r response) []string {
	t.Helper()
	p := decode[problem.Problem](t, r)
	var out []string
	for _, f := range p.Errors {
		out = append(out, f.Field)
	}
	slices.Sort(out)
	return out
}

// seedSale writes a completed order of the customer straight into the
// database, with a debt of the given amount if any, for tests of what is
// read before sales could sell on credit.
func (e *env) seedSale(st httpapi.Store, seller person, c httpapi.Customer, number string, total, debt int64, cancelled bool) uuid.UUID {
	e.t.Helper()
	id := kernel.NewID()
	e.exec(`INSERT INTO sales_orders (id, household_id, store_id, number, business_date, status, customer_id, customer_name,
		subtotal, discount_type, discount_value, discount_amount, total, request_hash, created_by, created_at, completed_by,
		completed_at) SELECT $1, household_id, id, $3, ('20' || left($3, 6))::date, 'COMPLETED', $4, $5, $6, 'NONE', 0, 0, $6,
		sha256($9), $7, $8, $7, $8 FROM stores WHERE id = $2`,
		id, st.Id, number, c.Id, c.Name, total, seller.id, e.clock.t, id[:])
	if cancelled {
		reversal := kernel.NewID()
		e.exec(`INSERT INTO sales_reversals (id, household_id, store_id, order_id, reason, total, created_by, created_at)
			SELECT $1, household_id, id, $3, 'Khách đổi ý', $4, $5, $6 FROM stores WHERE id = $2`,
			reversal, st.Id, id, total, seller.id, e.clock.t)
		e.exec("UPDATE sales_orders SET status = 'CANCELLED', cancelled_at = $2, reversal_id = $3 WHERE id = $1", id, e.clock.t, reversal)
	}
	if debt > 0 {
		e.exec(`INSERT INTO receivables (id, household_id, store_id, customer_id, order_id, order_number, original_amount,
			remaining_amount, status, created_at) SELECT gen_random_uuid(), household_id, id, $2, $3, $4, $5, $5, 'OPEN', $6
			FROM stores WHERE id = $1`, st.Id, c.Id, id, number, debt, e.clock.t)
	}
	e.clock.advance(time.Minute)
	return id
}

func (e *env) customerDetail(p person, st httpapi.Store, c httpapi.Customer) httpapi.CustomerDetail {
	e.t.Helper()
	r := e.do("GET", storePath(st, "/customers/"+c.Id.String()), p.token, nil)
	r.want(http.StatusOK, "")
	return decode[httpapi.CustomerDetail](e.t, r)
}

// TestCustomers_UC23_BR21_History: a customer owing 200.000 at the phone
// shop and 50.000 at the tea shop.
func TestCustomers_UC23_BR21_History(t *testing.T) {
	e := newEnv(t)
	boss, staff, manager := e.person(phone), e.person("0902222222"), e.person("0903333333")
	phones, tea := e.newStore(boss, "serial.phone"), e.newStore(boss, "fnb.milk_tea")
	e.member(staff, boss.household, tea.Id, "STAFF")
	e.member(manager, boss.household, tea.Id, "MANAGER")
	lan := e.newCustomer(boss, phones, "Chị Lan", "0912345678")
	hoa := e.newCustomer(boss, tea, "Hoa", "")

	e.seedSale(phones, boss, lan, "261201-001", 5000000, 200000, false)
	old := e.seedSale(tea, boss, lan, "261201-001", 80000, 30000, false)
	partly := e.seedSale(tea, staff, lan, "261201-002", 40000, 25000, false)
	e.exec("UPDATE receivables SET remaining_amount = 20000 WHERE order_id = $1", partly)
	e.newStore(boss, "fnb.bakery") // nothing bought there: not in the household summary
	mine := e.seedSale(tea, staff, lan, "261201-003", 35000, 0, false)
	e.seedSale(tea, boss, lan, "261201-004", 99000, 0, true) // cancelled: counts for nothing
	e.seedSale(tea, boss, hoa, "261201-005", 10000, 10000, false)

	d := e.customerDetail(staff, tea, lan)
	if d.Customer.Id != lan.Id || d.Store != (httpapi.CustomerStoreSummary{OrderCount: 3, TotalBought: 155000, Debt: 50000}) {
		t.Errorf("tea shop: %+v", d)
	}
	if len(d.OpenDebts) != 2 || d.OpenDebts[0].OrderId != old || d.OpenDebts[0].OrderNumber != "261201-001" ||
		d.OpenDebts[0].Original != 30000 || d.OpenDebts[0].Remaining != 30000 || d.OpenDebts[1].Remaining != 20000 ||
		d.OpenDebts[1].Original != 25000 {
		t.Errorf("open debts, oldest first: %+v", d.OpenDebts)
	}
	if d := e.customerDetail(boss, phones, lan); d.Store != (httpapi.CustomerStoreSummary{OrderCount: 1, TotalBought: 5000000, Debt: 200000}) {
		t.Errorf("phone shop: %+v", d.Store)
	}
	if d := e.customerDetail(staff, tea, hoa); d.Store.Debt != 10000 || len(d.OpenDebts) != 1 {
		t.Errorf("Hoa: %+v", d)
	}

	// The search shows the debt at the store searched from only.
	if got := e.findCustomers(staff, tea, q("0912")); got.Items[0].Debt != 50000 {
		t.Errorf("tea search: %+v", got.Items)
	}
	if got := e.findCustomers(boss, phones, q("0912")); got.Items[0].Debt != 200000 {
		t.Errorf("phone search: %+v", got.Items)
	}
	if got := hitNames(e.findCustomers(staff, tea, "owing=true")); !slices.Equal(got, []string{"Chị Lan", "Hoa"}) {
		t.Errorf("owing at the tea shop: %v", got)
	}
	if got := hitNames(e.findCustomers(boss, phones, "owing=true")); !slices.Equal(got, []string{"Chị Lan"}) {
		t.Errorf("owing at the phone shop: %v", got)
	}

	// The customer's orders at the tea shop, newest first, all of them for
	// staff too; their own are the ones they may open (Q8).
	r := e.do("GET", storePath(tea, "/customers/"+lan.Id.String()+"/orders?limit=3"), staff.token, nil)
	r.want(http.StatusOK, "")
	page := decode[httpapi.OrderPage](t, r)
	if len(page.Items) != 3 || page.NextCursor == nil || page.Items[0].Status != httpapi.OrderStatusCANCELLED ||
		page.Items[1].Id != mine || page.Items[1].CreatedBy.String() != staff.id {
		t.Errorf("orders = %+v", page)
	}
	r = e.do("GET", storePath(tea, "/customers/"+lan.Id.String()+"/orders?cursor="+page.NextCursor.String()), staff.token, nil)
	if rest := decode[httpapi.OrderPage](t, r); len(rest.Items) != 1 || rest.Items[0].Id != old || rest.NextCursor != nil {
		t.Errorf("second page = %+v", rest)
	}

	// Q15: the tea shop's home page card.
	r = e.do("GET", storePath(tea, "/receivables/summary"), staff.token, nil)
	r.want(http.StatusOK, "")
	if got := decode[httpapi.DebtSummary](t, r); got != (httpapi.DebtSummary{CustomerCount: 2, Total: 60000}) {
		t.Errorf("summary = %+v", got)
	}

	// BR-21: only the owner sees the household, store by store.
	path := "/households/" + boss.household + "/customers/" + lan.Id.String() + "/summary"
	r = e.do("GET", path, boss.token, nil)
	r.want(http.StatusOK, "")
	sum := decode[httpapi.CustomerHouseholdSummary](t, r)
	want := []httpapi.CustomerStoreLine{
		{StoreId: phones.Id, StoreName: phones.Name, OrderCount: 1, TotalBought: 5000000, Debt: 200000},
		{StoreId: tea.Id, StoreName: tea.Name, OrderCount: 3, TotalBought: 155000, Debt: 50000},
	}
	if phones.Name > tea.Name {
		want[0], want[1] = want[1], want[0]
	}
	if sum.TotalBought != 5155000 || sum.Debt != 250000 || !slices.Equal(sum.Stores, want) {
		t.Errorf("household = %+v", sum)
	}
	e.do("GET", path, manager.token, nil).want(http.StatusForbidden, "FORBIDDEN")
	e.do("GET", path, staff.token, nil).want(http.StatusForbidden, "FORBIDDEN")
	e.do("GET", "/households/"+boss.household+"/customers/"+kernel.NewID().String()+"/summary", boss.token, nil).
		want(http.StatusNotFound, "CUSTOMER_NOT_FOUND")

	// A closed store still counts in the household summary.
	e.exec("UPDATE stores SET status = 'CLOSED', closed_at = now() WHERE id = $1", phones.Id)
	sum = decode[httpapi.CustomerHouseholdSummary](t, e.do("GET", path, boss.token, nil))
	if len(sum.Stores) != 2 || sum.Debt != 250000 {
		t.Errorf("after closing: %+v", sum)
	}
	for _, s := range sum.Stores {
		if s.Closed != (s.StoreId == phones.Id) {
			t.Errorf("closed flag: %+v", s)
		}
	}
	e.do("GET", storePath(tea, "/customers/"+kernel.NewID().String()), staff.token, nil).want(http.StatusNotFound, "CUSTOMER_NOT_FOUND")
}
