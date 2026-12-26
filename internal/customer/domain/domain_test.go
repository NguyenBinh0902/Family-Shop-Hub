package domain_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/customer/domain"
	"familyshop-hub/internal/kernel"
)

var now = time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC)

func fields(err error) []string {
	var ke *kernel.Error
	if !errors.As(err, &ke) {
		return nil
	}
	var out []string
	for _, f := range ke.Fields {
		out = append(out, f.Field)
	}
	slices.Sort(out)
	return out
}

func TestParseDetails_UC22(t *testing.T) {
	d, err := domain.ParseDetails(domain.DetailsInput{Name: "  Chị Lan ", Phone: "+84 912 345 678", Note: "Hay mua trà"})
	if err != nil || d.Name != "Chị Lan" || d.Phone == nil || *d.Phone != "0912345678" || d.Note != "Hay mua trà" {
		t.Fatalf("details = %+v, %v", d, err)
	}
	if d, err := domain.ParseDetails(domain.DetailsInput{Name: "Anh Ba", Phone: "  "}); err != nil || d.Phone != nil {
		t.Errorf("blank phone: %+v, %v", d, err)
	}
	_, err = domain.ParseDetails(domain.DetailsInput{Name: " ", Phone: "12345", Note: strings.Repeat("a", 501)})
	if got := fields(err); !slices.Equal(got, []string{"name", "note", "phone"}) {
		t.Errorf("fields = %v (%v)", got, err)
	}
	name120 := ""
	for range 120 {
		name120 += "ă"
	}
	if _, err := domain.ParseDetails(domain.DetailsInput{Name: name120, Note: strings.Repeat("ư", 500)}); err != nil {
		t.Errorf("120 characters: %v", err)
	}
	if _, err := domain.ParseDetails(domain.DetailsInput{Name: name120 + "a"}); !slices.Equal(fields(err), []string{"name"}) {
		t.Errorf("121 characters: %v", err)
	}
}

func TestCustomer_Edit(t *testing.T) {
	c := domain.NewCustomer(kernel.NewID(), kernel.NewID(), kernel.NewID(), kernel.NewID(),
		domain.Details{Name: "Lan"}, now)
	if c.CreatedAt != now || c.UpdatedAt != now || c.HasTransactions {
		t.Errorf("new = %+v", c)
	}
	p := kernel.Phone("0912345678")
	later := now.Add(time.Hour)
	c.Edit(domain.Details{Name: "Chị Lan", Phone: &p, Note: "x"}, later)
	if c.Name != "Chị Lan" || *c.Phone != p || c.Note != "x" || c.UpdatedAt != later || c.CreatedAt != now {
		t.Errorf("edited = %+v", c)
	}
}

func debt(amount kernel.Money, day int) domain.Receivable {
	r, err := domain.OpenReceivable(kernel.NewID(), domain.OrderRef{OrderID: kernel.NewID(), Number: "x"}, kernel.NewID(),
		amount, time.Date(2026, 11, day, 3, 0, 0, 0, time.UTC))
	if err != nil {
		panic(err)
	}
	return r
}

func TestOpenReceivable(t *testing.T) {
	order := domain.OrderRef{HouseholdID: kernel.NewID(), StoreID: kernel.NewID(), OrderID: kernel.NewID(), Number: "261220-001"}
	customer := kernel.NewID()
	r, err := domain.OpenReceivable(kernel.NewID(), order, customer, 70000, now)
	if err != nil || r.Original != 70000 || r.Remaining != 70000 || r.Status != domain.ReceivableOpen ||
		r.OrderID != order.OrderID || r.OrderNumber != order.Number || r.StoreID != order.StoreID ||
		r.HouseholdID != order.HouseholdID || r.CustomerID != customer || r.CreatedAt != now || r.ClosedAt != nil {
		t.Errorf("receivable = %+v, %v", r, err)
	}
	for _, amount := range []kernel.Money{0, -1} {
		if _, err := domain.OpenReceivable(kernel.NewID(), order, customer, amount, now); err == nil {
			t.Errorf("amount %d accepted", amount)
		}
	}
}

func TestReceivable_Void_Q9(t *testing.T) {
	r := debt(70000, 1)
	if err := r.Void(now); err != nil || r.Status != domain.ReceivableVoided || r.ClosedAt == nil || *r.ClosedAt != now ||
		r.Remaining != 70000 {
		t.Errorf("void untouched: %+v, %v", r, err)
	}
	if err := r.Void(now); !errors.Is(err, domain.ErrDebtCollected) {
		t.Errorf("void twice: %v", err)
	}
	partly := []domain.Receivable{debt(70000, 1)}
	draft := collection(t, 1)
	if _, err := draft.Collect(partly, uuid.Nil, uuid.Nil, uuid.Nil, now); err != nil {
		t.Fatal(err)
	}
	if err := partly[0].Void(now); !errors.Is(err, domain.ErrDebtCollected) || partly[0].Status != domain.ReceivableOpen {
		t.Errorf("void after collecting 1: %+v, %v", partly[0], err)
	}
}

func collection(t *testing.T, amount int64) domain.CollectionDraft {
	t.Helper()
	d, err := domain.NewCollectionDraft(kernel.NewID(), domain.CollectionInput{
		CustomerID: kernel.NewID(), Amount: amount, Method: domain.MethodCash,
	})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestCollect_BR22_OldestFirst(t *testing.T) {
	a, b := debt(100000, 1), debt(80000, 5)
	open := []domain.Receivable{a, b}
	h, s, u := kernel.NewID(), kernel.NewID(), kernel.NewID()
	draft := collection(t, 150000)
	c, err := draft.Collect(open, h, s, u, now)
	if err != nil {
		t.Fatal(err)
	}
	if open[0].Remaining != 0 || open[0].Status != domain.ReceivablePaid || open[0].ClosedAt == nil ||
		open[1].Remaining != 30000 || open[1].Status != domain.ReceivableOpen || open[1].ClosedAt != nil {
		t.Errorf("debts after = %+v", open)
	}
	want := []domain.Allocation{
		{ReceivableID: a.ID, OrderID: a.OrderID, OrderNumber: a.OrderNumber, Amount: 100000},
		{ReceivableID: b.ID, OrderID: b.OrderID, OrderNumber: b.OrderNumber, Amount: 50000},
	}
	if !slices.Equal(c.Allocations, want) || c.Amount != 150000 || c.DebtAfter != 30000 || c.ID != draft.ID() ||
		c.HouseholdID != h || c.StoreID != s || c.CreatedBy != u || c.CreatedAt != now || c.CustomerID != draft.CustomerID() ||
		!slices.Equal(c.Hash, draft.Hash()) || c.Method != domain.MethodCash {
		t.Errorf("collection = %+v", c)
	}

	// Exactly what is owed closes every debt; nothing is allocated past it.
	open = []domain.Receivable{debt(30000, 1), debt(20000, 2), debt(5000, 3)}
	c, err = collection(t, 50000).Collect(open, h, s, u, now)
	if err != nil || len(c.Allocations) != 2 || c.DebtAfter != 5000 || open[2].Remaining != 5000 || open[1].Status != domain.ReceivablePaid {
		t.Errorf("exact: %+v %+v %v", c, open, err)
	}
	// One đồng left keeps the debt open.
	c, err = collection(t, 4999).Collect(open[2:], h, s, u, now)
	if err != nil || c.DebtAfter != 1 || open[2].Remaining != 1 || open[2].Status != domain.ReceivableOpen || open[2].ClosedAt != nil {
		t.Errorf("one left: %+v %+v %v", c, open[2], err)
	}
	c, err = collection(t, 1).Collect(open[2:], h, s, u, now)
	if err != nil || c.DebtAfter != 0 || open[2].Status != domain.ReceivablePaid {
		t.Errorf("last: %+v %v", c, err)
	}
}

func TestCollect_BR22_OverWhatIsOwed(t *testing.T) {
	open := []domain.Receivable{debt(30000, 1)}
	_, err := collection(t, 50000).Collect(open, uuid.Nil, uuid.Nil, uuid.Nil, now)
	var ke *kernel.Error
	if !errors.Is(err, domain.ErrOverCollection) || !errors.As(err, &ke) || ke.Message != "Khách chỉ còn nợ 30.000 đ tại cửa hàng này." ||
		!slices.Equal(fields(err), []string{"amount"}) {
		t.Errorf("err = %v", err)
	}
	if open[0].Remaining != 30000 {
		t.Errorf("debt changed: %+v", open[0])
	}
	if _, err := collection(t, 1).Collect(nil, uuid.Nil, uuid.Nil, uuid.Nil, now); !errors.Is(err, domain.ErrOverCollection) {
		t.Errorf("no debt at this store: %v", err)
	}
}

func TestNewCollectionDraft(t *testing.T) {
	account := kernel.NewID()
	_, err := domain.NewCollectionDraft(kernel.NewID(), domain.CollectionInput{Amount: 0, Method: domain.MethodCash, AccountID: &account})
	if got := fields(err); !slices.Equal(got, []string{"accountId", "amount", "customerId"}) {
		t.Errorf("fields = %v", got)
	}
	_, err = domain.NewCollectionDraft(kernel.NewID(), domain.CollectionInput{CustomerID: account, Amount: 100_000_000_001, Method: 4})
	if got := fields(err); !slices.Equal(got, []string{"amount", "method"}) {
		t.Errorf("fields = %v", got)
	}
	in := domain.CollectionInput{CustomerID: kernel.NewID(), Amount: 50000, Method: domain.MethodBankTransfer, AccountID: &account, Note: "Trả bớt"}
	a, err := domain.NewCollectionDraft(kernel.NewID(), in)
	if err != nil || a.Method() != domain.MethodBankTransfer || a.AccountID() != &account {
		t.Fatalf("draft = %+v, %v", a, err)
	}
	b, _ := domain.NewCollectionDraft(kernel.NewID(), in)
	in.Amount++
	c, _ := domain.NewCollectionDraft(kernel.NewID(), in)
	if !slices.Equal(a.Hash(), b.Hash()) || slices.Equal(a.Hash(), c.Hash()) {
		t.Error("the hash follows the content, not the id")
	}
}
