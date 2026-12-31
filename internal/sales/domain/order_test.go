package domain_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/sales/domain"
)

var (
	household, store, seller = kernel.NewID(), kernel.NewID(), kernel.NewID()
	bread, tea, phone        = kernel.NewID(), kernel.NewID(), kernel.NewID()

	catalog = map[uuid.UUID]domain.Product{
		bread: {ID: bread, Name: "Bánh mì", Unit: "cái", SellPrice: 15000, Sellable: true, Tracking: domain.TrackingQuantity},
		tea:   {ID: tea, Name: "Trà sữa", Unit: "ly", SellPrice: 35000, Sellable: true, Tracking: domain.TrackingNone},
		phone: {ID: phone, Name: "Điện thoại", Unit: "cái", SellPrice: 5000000, Sellable: true, Tracking: domain.TrackingSerial},
	}
	// 16:30 UTC on 1 December is 23:30 in Vietnam: still 1 December (BR-25).
	soldAt = time.Date(2026, 12, 1, 16, 30, 0, 0, time.UTC)
)

func cash(amount, tendered int64) domain.PaymentInput {
	return domain.PaymentInput{Method: domain.PaymentCash, Amount: amount, Tendered: &tendered}
}

func line(p uuid.UUID, q string, price int64) domain.LineInput {
	return domain.LineInput{ProductID: p, Quantity: q, UnitPrice: price}
}

func draft(t *testing.T, in domain.OrderInput) domain.OrderDraft {
	t.Helper()
	d, err := domain.NewOrderDraft(kernel.NewID(), in)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func complete(t *testing.T, p domain.PricedOrder, costs map[int]domain.LineCost) domain.Order {
	t.Helper()
	o, err := p.Complete(domain.Completion{HouseholdID: household, StoreID: store, By: seller, At: soldAt, Seq: 1, Costs: costs})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// TestOrder_UC16_CashSale: two loaves at 15.000, paid with 50.000 in cash.
func TestOrder_UC16_CashSale(t *testing.T) {
	d := draft(t, domain.OrderInput{Note: "  ít đường ",
		Lines: []domain.LineInput{line(bread, "2", 15000)}, Payments: []domain.PaymentInput{cash(30000, 50000)}})
	p, err := d.Price(catalog, 0)
	if err != nil {
		t.Fatal(err)
	}
	o := complete(t, p, map[int]domain.LineCost{1: {UnitCost: 9000}})
	s := o.State()
	if s.ID != d.ID() || s.Status != domain.StatusCompleted || s.Subtotal != 30000 || s.Total != 30000 ||
		s.DiscountAmount != 0 || s.Note != "ít đường" || s.Number != "261201-001" ||
		s.BusinessDate != (kernel.Date{Year: 2026, Month: 12, Day: 1}) || s.CreatedBy != seller ||
		*s.CompletedBy != seller || !s.CompletedAt.Equal(soldAt) || s.HouseholdID != household || s.StoreID != store {
		t.Fatalf("state = %+v", s)
	}
	want := domain.Line{LineNo: 1, ProductID: bread, ProductName: "Bánh mì", Unit: "cái", Tracking: domain.TrackingQuantity,
		Quantity: 2000, UnitPrice: 15000, LineTotal: 30000, UnitCost: 9000}
	if !reflect.DeepEqual(s.Lines, []domain.Line{want}) {
		t.Errorf("lines = %+v", s.Lines)
	}
	if len(s.Payments) != 1 || s.Payments[0].PaymentNo != 1 || s.Payments[0].Amount != 30000 || s.Payments[0].Change() != 20000 {
		t.Errorf("payments = %+v", s.Payments)
	}
	if !bytes.Equal(s.RequestHash, d.Hash()) {
		t.Error("request hash not kept")
	}
	if got := domain.RestoreOrder(s).State(); got.Number != s.Number || !reflect.DeepEqual(got.Lines, s.Lines) {
		t.Errorf("restore = %+v", got)
	}
}

// TestOrder_BR25_BusinessDate: the number and day follow Vietnam time.
func TestOrder_BR25_BusinessDate(t *testing.T) {
	p, err := draft(t, domain.OrderInput{Lines: []domain.LineInput{line(tea, "1", 35000)},
		Payments: []domain.PaymentInput{cash(35000, 35000)}}).Price(catalog, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		at   time.Time
		seq  int
		want string
	}{
		{time.Date(2026, 12, 1, 16, 59, 59, 0, time.UTC), 1, "261201-001"},
		{time.Date(2026, 12, 1, 17, 0, 0, 0, time.UTC), 42, "261202-042"},
		{time.Date(2027, 1, 9, 3, 0, 0, 0, time.UTC), 1000, "270109-1000"},
	} {
		o, err := p.Complete(domain.Completion{HouseholdID: household, StoreID: store, By: seller, At: tc.at, Seq: tc.seq})
		if err != nil {
			t.Fatal(err)
		}
		if s := o.State(); s.Number != tc.want || domain.OrderNumber(s.BusinessDate, tc.seq) != tc.want {
			t.Errorf("at %v: number %s, want %s", tc.at, s.Number, tc.want)
		}
	}
}

// TestOrder_BR33_Discounts: percentages round to the đồng, half up.
func TestOrder_BR33_Discounts(t *testing.T) {
	for _, tc := range []struct {
		name          string
		price         int64
		discount      domain.DiscountInput
		amount, total kernel.Money
	}{
		{"none", 100000, domain.DiscountInput{}, 0, 100000},
		{"15 percent", 100000, domain.DiscountInput{Type: domain.DiscountPercent, Value: 15}, 15000, 85000},
		{"rounds down", 33333, domain.DiscountInput{Type: domain.DiscountPercent, Value: 10}, 3333, 30000},
		{"half rounds up", 5, domain.DiscountInput{Type: domain.DiscountPercent, Value: 10}, 1, 4},
		{"100 percent", 35000, domain.DiscountInput{Type: domain.DiscountPercent, Value: 100}, 35000, 0},
		{"amount", 100000, domain.DiscountInput{Type: domain.DiscountAmount, Value: 5000}, 5000, 95000},
		{"amount equal to subtotal", 100000, domain.DiscountInput{Type: domain.DiscountAmount, Value: 100000}, 100000, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prod := kernel.NewID()
			products := map[uuid.UUID]domain.Product{prod: {ID: prod, Name: "x", SellPrice: kernel.Money(tc.price),
				Sellable: true, Tracking: domain.TrackingNone}}
			in := domain.OrderInput{Discount: tc.discount, Lines: []domain.LineInput{line(prod, "1", tc.price)}}
			if total := tc.total; total > 0 {
				in.Payments = []domain.PaymentInput{{Method: domain.PaymentBankTransfer, Amount: int64(total)}}
			} else {
				// A free order still needs a payment of more than 0, so it
				// cannot be paid: BR-18 shows the total.
				in.Payments = []domain.PaymentInput{{Method: domain.PaymentCash, Amount: 1}}
			}
			p, err := draft(t, in).Price(products, domain.NoDiscountLimit)
			if tc.total == 0 {
				if !errors.Is(err, domain.ErrPaymentMismatch) {
					t.Fatalf("err = %v, want BR-18", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if s := complete(t, p, nil).State(); s.DiscountAmount != tc.amount || s.Total != tc.total || s.Discount != tc.discount {
				t.Errorf("discount %d total %d, want %d %d", s.DiscountAmount, s.Total, tc.amount, tc.total)
			}
		})
	}
}

// TestOrder_Q8_DiscountCap: staff may give up to the store's cap; managers
// and owners up to the subtotal.
func TestOrder_Q8_DiscountCap(t *testing.T) {
	order := func(d domain.DiscountInput, total int64) domain.OrderDraft {
		return draft(t, domain.OrderInput{Discount: d, Lines: []domain.LineInput{line(bread, "2", 15000)},
			Payments: []domain.PaymentInput{cash(total, total)}})
	}
	for _, tc := range []struct {
		name    string
		d       domain.DiscountInput
		total   int64
		limit   domain.DiscountLimit
		allowed bool
	}{
		{"no cap, no discount", domain.DiscountInput{}, 30000, 0, true},
		{"no cap, 5.000", domain.DiscountInput{Type: domain.DiscountAmount, Value: 5000}, 25000, 0, false},
		{"cap 10%, 10%", domain.DiscountInput{Type: domain.DiscountPercent, Value: 10}, 27000, 10, true},
		{"cap 10%, 3.000 is 10%", domain.DiscountInput{Type: domain.DiscountAmount, Value: 3000}, 27000, 10, true},
		{"cap 10%, 3.001", domain.DiscountInput{Type: domain.DiscountAmount, Value: 3001}, 26999, 10, false},
		{"cap 10%, 11%", domain.DiscountInput{Type: domain.DiscountPercent, Value: 11}, 26700, 10, false},
		{"manager, everything off but 1", domain.DiscountInput{Type: domain.DiscountAmount, Value: 29999}, 1, domain.NoDiscountLimit, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := order(tc.d, tc.total).Price(catalog, tc.limit)
			if tc.allowed && err != nil {
				t.Errorf("err = %v, want allowed", err)
			}
			if !tc.allowed {
				var e *kernel.Error
				if !errors.As(err, &e) || e.Code != "DISCOUNT_CAP" || e.Kind != kernel.ErrorKindForbidden ||
					!strings.Contains(e.Message, fmt.Sprintf("%d%%", tc.limit)) {
					t.Errorf("err = %v, want DISCOUNT_CAP naming %d%%", err, tc.limit)
				}
			}
		})
	}
}

// TestOrder_Q1_PriceChanged: every line whose price moved is named with its
// new price, and nothing is priced.
func TestOrder_Q1_PriceChanged(t *testing.T) {
	d := draft(t, domain.OrderInput{
		Lines:    []domain.LineInput{line(tea, "1", 35000), line(bread, "1", 14000)},
		Payments: []domain.PaymentInput{cash(49000, 50000)},
	})
	_, err := d.Price(catalog, 0)
	if got := fieldsOf(t, err, "PRICE_CHANGED"); !slices.Equal(got, []string{"lines[1].unitPrice"}) {
		t.Errorf("fields = %v", got)
	}
	var e *kernel.Error
	if errors.As(err, &e); e.Kind != kernel.ErrorKindConflict || e.Fields[0].Message != "Giá mới: 15000" {
		t.Errorf("err = %+v", e)
	}
}

// TestOrder_Q9_Products: only sellable products of the store; a serial
// product only with the unit sold (M6, UC-18).
func TestOrder_Q9_Products(t *testing.T) {
	off := kernel.NewID()
	products := map[uuid.UUID]domain.Product{bread: catalog[bread], phone: catalog[phone],
		off: {ID: off, Name: "Ngưng bán", SellPrice: 1000, Sellable: false, Tracking: domain.TrackingNone}}
	d := draft(t, domain.OrderInput{
		Lines: []domain.LineInput{line(bread, "1", 1), line(phone, "1", 5000000), line(off, "1", 1000),
			line(kernel.NewID(), "1", 1000)},
		Payments: []domain.PaymentInput{cash(1, 1)},
	})
	_, err := d.Price(products, 0)
	want := []string{"lines[1].serialUnitId", "lines[2].productId", "lines[3].productId"}
	if got := fieldsOf(t, err, kernel.CodeValidation); !slices.Equal(got, want) {
		t.Errorf("fields = %v, want %v (line problems before a moved price)", got, want)
	}
	var e *kernel.Error
	if errors.As(err, &e) && e.Fields[0].Message != "Hãy chọn máy cần bán" {
		t.Errorf("serial line: %q", e.Fields[0].Message)
	}
}

// TestOrder_BR18_PaymentsAddUp: split payments must add up to the total.
func TestOrder_BR18_PaymentsAddUp(t *testing.T) {
	account := kernel.NewID()
	in := domain.OrderInput{
		Discount: domain.DiscountInput{Type: domain.DiscountPercent, Value: 15},
		Lines:    []domain.LineInput{line(bread, "4", 15000), line(tea, "1.143", 35000)},
	}
	// 60.000 + 40.005 = 100.005, less 15 % = 85.004 (BR-33, 15.000,75 rounds up).
	in.Payments = []domain.PaymentInput{{Method: domain.PaymentBankTransfer, AccountID: &account, Amount: 50000}, cash(35004, 40000)}
	p, err := draft(t, in).Price(catalog, domain.NoDiscountLimit)
	if err != nil {
		t.Fatal(err)
	}
	if p.Total() != 85004 {
		t.Fatalf("total = %d", p.Total())
	}
	if s := complete(t, p, map[int]domain.LineCost{1: {}}).State(); len(s.Payments) != 2 || *s.Payments[0].AccountID != account ||
		s.Payments[1].PaymentNo != 2 || s.Payments[1].Change() != 4996 || s.Payments[0].Change() != 0 {
		t.Errorf("payments = %+v", s.Payments)
	}
	in.Payments[1] = cash(35000, 40000)
	if _, err := draft(t, in).Price(catalog, domain.NoDiscountLimit); !errors.Is(err, domain.ErrPaymentMismatch) ||
		!strings.Contains(err.Error(), "85004") {
		t.Errorf("err = %v, want BR-18 naming the total", err)
	}
}

// TestOrder_BR10_BR28_Costs: QUANTITY lines take Inventory's cost, flagged
// when missing; NONE lines cost 0 and are not flagged (Q3).
func TestOrder_BR10_BR28_Costs(t *testing.T) {
	p, err := draft(t, domain.OrderInput{Lines: []domain.LineInput{line(tea, "1", 35000), line(bread, "1", 15000)},
		Payments: []domain.PaymentInput{cash(50000, 50000)}}).Price(catalog, 0)
	if err != nil {
		t.Fatal(err)
	}
	s := complete(t, p, map[int]domain.LineCost{2: {Missing: true}}).State()
	if l := s.Lines[0]; l.UnitCost != 0 || l.CostMissing {
		t.Errorf("NONE line = %+v", l)
	}
	if l := s.Lines[1]; l.UnitCost != 0 || !l.CostMissing {
		t.Errorf("QUANTITY line = %+v", l)
	}
	for name, costs := range map[string]map[int]domain.LineCost{
		"missing QUANTITY cost":     nil,
		"cost for a NONE line":      {1: {UnitCost: 5}, 2: {UnitCost: 5}},
		"missing cost with a value": {2: {UnitCost: 5, Missing: true}},
		"negative cost":             {2: {UnitCost: -1}},
	} {
		if _, err := p.Complete(domain.Completion{By: seller, At: soldAt, Seq: 1, Costs: costs}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := p.Complete(domain.Completion{By: seller, At: soldAt, Costs: map[int]domain.LineCost{2: {}}}); err == nil {
		t.Error("sequence 0: no error")
	}
}

// TestOrder_BR17_Resend: the same content is the same order whatever its
// spelling; other content or another store is refused.
func TestOrder_BR17_Resend(t *testing.T) {
	id := kernel.NewID()
	in := domain.OrderInput{Note: "a", Lines: []domain.LineInput{line(bread, "2", 15000)}, Payments: []domain.PaymentInput{cash(30000, 50000)}}
	first, err := domain.NewOrderDraft(id, in)
	if err != nil {
		t.Fatal(err)
	}
	p, err := first.Price(catalog, 0)
	if err != nil {
		t.Fatal(err)
	}
	stored := complete(t, p, map[int]domain.LineCost{1: {}})

	same := in
	same.Note, same.Lines = " a ", []domain.LineInput{line(bread, "2.000", 15000)}
	other := in
	other.Payments = []domain.PaymentInput{cash(30000, 30000)}
	for _, tc := range []struct {
		name  string
		in    domain.OrderInput
		store uuid.UUID
		want  error
	}{
		{"same content", same, store, nil},
		{"other tendered", other, store, domain.ErrDocumentIDTaken},
		{"other store", in, kernel.NewID(), domain.ErrDocumentIDTaken},
	} {
		d, err := domain.NewOrderDraft(id, tc.in)
		if err != nil {
			t.Fatal(err)
		}
		if err := stored.CheckResend(tc.store, d); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
	}
}

// TestNewOrderDraft_Validation: the form's problems are reported together.
func TestNewOrderDraft_Validation(t *testing.T) {
	account := kernel.NewID()
	ok := domain.OrderInput{Lines: []domain.LineInput{line(bread, "1", 15000)}, Payments: []domain.PaymentInput{cash(15000, 15000)}}
	with := func(edit func(*domain.OrderInput)) domain.OrderInput {
		in := ok
		in.Lines, in.Payments = slices.Clone(ok.Lines), slices.Clone(ok.Payments)
		edit(&in)
		return in
	}
	for _, tc := range []struct {
		name string
		in   domain.OrderInput
		want []string
	}{
		{"no lines, no payments", domain.OrderInput{}, []string{"lines", "payments"}},
		{"too many lines", with(func(in *domain.OrderInput) {
			for range 200 {
				in.Lines = append(in.Lines, line(kernel.NewID(), "1", 1))
			}
		}), []string{"lines"}},
		{"bad quantities", with(func(in *domain.OrderInput) {
			in.Lines = []domain.LineInput{line(bread, "0", 1), line(tea, "1.0001", 1), line(phone, "-1", 1)}
		}), []string{"lines[0].quantity", "lines[1].quantity", "lines[2].quantity"}},
		{"same product twice", with(func(in *domain.OrderInput) {
			in.Lines = append(in.Lines, line(bread, "1", 15000))
		}), []string{"lines[1].productId"}},
		{"bad prices", with(func(in *domain.OrderInput) {
			in.Lines = []domain.LineInput{line(bread, "1", -1), line(tea, "1", 100_000_000_001)}
		}), []string{"lines[0].unitPrice", "lines[1].unitPrice"}},
		{"note too long", with(func(in *domain.OrderInput) { in.Note = strings.Repeat("đ", 501) }), []string{"note"}},
		{"discount kinds", with(func(in *domain.OrderInput) { in.Discount = domain.DiscountInput{Type: 9} }), []string{"discount.type"}},
		{"value without discount", with(func(in *domain.OrderInput) { in.Discount = domain.DiscountInput{Value: 1} }), []string{"discount.value"}},
		{"over 100 percent", with(func(in *domain.OrderInput) {
			in.Discount = domain.DiscountInput{Type: domain.DiscountPercent, Value: 101}
		}), []string{"discount.value"}},
		{"negative amount", with(func(in *domain.OrderInput) {
			in.Discount = domain.DiscountInput{Type: domain.DiscountAmount, Value: -1}
		}), []string{"discount.value"}},
		{"Q10 two cash payments", with(func(in *domain.OrderInput) {
			in.Payments = []domain.PaymentInput{cash(5000, 5000), cash(10000, 10000)}
		}), []string{"payments[1].method"}},
		{"Q10 short or misplaced tender", with(func(in *domain.OrderInput) {
			in.Payments = []domain.PaymentInput{cash(10000, 9999), {Method: domain.PaymentEWallet, Amount: 5000, Tendered: ptr[int64](5000)}}
		}), []string{"payments[0].tendered", "payments[1].tendered"}},
		{"Q10 zero payment", with(func(in *domain.OrderInput) {
			in.Payments = []domain.PaymentInput{{Method: domain.PaymentBankTransfer, Amount: 0}}
		}), []string{"payments[0].amount"}},
		{"account on cash", with(func(in *domain.OrderInput) { in.Payments[0].AccountID = &account }), []string{"payments[0].accountId"}},
		// M6: a DEPOSIT payment names its deposit, once (UC-19).
		{"unknown method and deposit", with(func(in *domain.OrderInput) {
			in.Payments = []domain.PaymentInput{{Amount: 1}, {Method: domain.PaymentDeposit, Amount: 14999}}
		}), []string{"payments[0].method", "payments[1].depositId"}},
		{"too many payments", with(func(in *domain.OrderInput) {
			in.Payments = slices.Repeat([]domain.PaymentInput{{Method: domain.PaymentBankTransfer, Amount: 1}}, 11)
		}), []string{"payments"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := domain.NewOrderDraft(kernel.NewID(), tc.in)
			if got := fieldsOf(t, err, kernel.CodeValidation); !slices.Equal(got, tc.want) {
				t.Errorf("fields = %v, want %v", got, tc.want)
			}
		})
	}
	if _, err := domain.NewOrderDraft(kernel.NewID(), ok); err != nil {
		t.Errorf("valid form: %v", err)
	}
}

// TestNewOrderDraft_BR19_Debt: a debt needs a customer; form problems come
// first.
func TestNewOrderDraft_BR19_Debt(t *testing.T) {
	in := domain.OrderInput{Lines: []domain.LineInput{line(bread, "1", 15000)},
		Payments: []domain.PaymentInput{cash(5000, 5000), {Method: domain.PaymentDebt, Amount: 10000}}}
	_, err := domain.NewOrderDraft(kernel.NewID(), in)
	if got := fieldsOf(t, err, "BR-19"); !slices.Equal(got, []string{"payments[1].method"}) {
		t.Errorf("fields = %v", got)
	}
	in.Note = strings.Repeat("x", 501)
	if _, err := domain.NewOrderDraft(kernel.NewID(), in); fieldsOf(t, err, kernel.CodeValidation)[0] != "note" {
		t.Errorf("err = %v, want the form error first", err)
	}
}

// TestOrder_UC20_Cancel: a cancellation reverses every line in full, at the
// cost it was sold with, and only once (BR-15, BR-29).
func TestOrder_UC20_Cancel(t *testing.T) {
	p, err := draft(t, domain.OrderInput{Discount: domain.DiscountInput{Type: domain.DiscountAmount, Value: 5000},
		Lines:    []domain.LineInput{line(bread, "2", 15000), line(tea, "1", 35000)},
		Payments: []domain.PaymentInput{cash(60000, 100000)}}).Price(catalog, domain.NoDiscountLimit)
	if err != nil {
		t.Fatal(err)
	}
	o := complete(t, p, map[int]domain.LineCost{1: {UnitCost: 9000}})
	before := o.State()
	id, by, at := kernel.NewID(), kernel.NewID(), soldAt.Add(24*time.Hour)

	cancelled, r, err := o.Cancel(id, by, "  Khách đổi ý ", at)
	if err != nil {
		t.Fatal(err)
	}
	rs := r.State()
	if rs.ID != id || rs.OrderID != before.ID || rs.HouseholdID != household || rs.StoreID != store ||
		rs.Reason != "Khách đổi ý" || rs.Total != 60000 || rs.CreatedBy != by || !rs.CreatedAt.Equal(at) {
		t.Errorf("reversal = %+v", rs)
	}
	want := []domain.ReversalLine{{LineNo: 1, Quantity: 2000, Amount: 30000, UnitCost: 9000}, {LineNo: 2, Quantity: 1000, Amount: 35000}}
	if !slices.Equal(rs.Lines, want) {
		t.Errorf("reversal lines = %+v", rs.Lines)
	}
	c := cancelled.State()
	if c.Status != domain.StatusCancelled || !c.CancelledAt.Equal(at) || *c.ReversalID != id {
		t.Errorf("cancelled = %+v", c)
	}
	// Nothing else of the order changes, and the original is untouched.
	c.Status, c.CancelledAt, c.ReversalID = before.Status, nil, nil
	if fmt.Sprint(c) != fmt.Sprint(before) || o.State().Status != domain.StatusCompleted {
		t.Errorf("cancel changed more than its status:\n%+v\n%+v", c, before)
	}
	if got := domain.RestoreReversal(rs).State(); got.ID != id || !slices.Equal(got.Lines, want) {
		t.Errorf("restore = %+v", got)
	}

	if _, _, err := cancelled.Cancel(kernel.NewID(), by, "lần hai", at); !errors.Is(err, domain.ErrOrderNotCompleted) {
		t.Errorf("second cancel: err = %v, want ORDER_NOT_COMPLETED", err)
	}
	for _, reason := range []string{"", "   ", strings.Repeat("x", 501)} {
		if _, _, err := o.Cancel(kernel.NewID(), by, reason, at); fieldsOf(t, err, kernel.CodeValidation)[0] != "reason" {
			t.Errorf("reason %q: err = %v", reason, err)
		}
	}
}

// TestOrder_PriceLimits: lines that cannot be priced and a discount over the
// subtotal are input errors.
func TestOrder_PriceLimits(t *testing.T) {
	odd, dear := kernel.NewID(), kernel.NewID()
	products := map[uuid.UUID]domain.Product{
		odd:  {ID: odd, Name: "x", SellPrice: 1, Sellable: true},
		dear: {ID: dear, Name: "y", SellPrice: 100_000_000_000, Sellable: true, Tracking: domain.TrackingNone},
	}
	_, err := draft(t, domain.OrderInput{Lines: []domain.LineInput{line(odd, "1", 1), line(dear, "1.001", 100_000_000_000)},
		Payments: []domain.PaymentInput{cash(1, 1)}}).Price(products, 0)
	if got := fieldsOf(t, err, kernel.CodeValidation); !slices.Equal(got, []string{"lines[0].productId", "lines[1].quantity"}) {
		t.Errorf("fields = %v", got)
	}
	_, err = draft(t, domain.OrderInput{Discount: domain.DiscountInput{Type: domain.DiscountAmount, Value: 15001},
		Lines: []domain.LineInput{line(bread, "1", 15000)}, Payments: []domain.PaymentInput{cash(1, 1)}}).Price(catalog, domain.NoDiscountLimit)
	if got := fieldsOf(t, err, kernel.CodeValidation); !slices.Equal(got, []string{"discount.value"}) {
		t.Errorf("fields = %v", got)
	}
}

// TestOrderDraft_Accessors: what the use case reads before completing.
func TestOrderDraft_Accessors(t *testing.T) {
	account := kernel.NewID()
	d := draft(t, domain.OrderInput{Lines: []domain.LineInput{line(tea, "1", 35000), line(bread, "0.5", 15000)},
		Payments: []domain.PaymentInput{{Method: domain.PaymentEWallet, AccountID: &account, Amount: 42500}}})
	if !slices.Equal(d.ProductIDs(), []uuid.UUID{tea, bread}) {
		t.Errorf("product ids = %v", d.ProductIDs())
	}
	if ps := d.Payments(); len(ps) != 1 || !ps[0].Method.NeedsAccount() || *ps[0].AccountID != account {
		t.Errorf("payments = %+v", ps)
	}
	p, err := d.Price(catalog, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ls := p.Lines(); len(ls) != 2 || ls[1].Tracking != domain.TrackingQuantity || ls[1].LineTotal != 7500 || ls[1].Quantity != 500 {
		t.Errorf("lines = %+v", ls)
	}
	for m, want := range map[domain.PaymentMethod]bool{domain.PaymentCash: false, domain.PaymentBankTransfer: true,
		domain.PaymentEWallet: true, domain.PaymentDebt: false} {
		if m.NeedsAccount() != want {
			t.Errorf("%d.NeedsAccount() = %v", m, !want)
		}
	}
}

// TestOrder_BR19_Q1_SplitDebt: 100.000 paid 20.000 in cash, 10.000 by
// transfer and 70.000 on credit, in two DEBT payments of 50.000 and 20.000:
// the order owes 70.000 and keeps the customer as they were when sold (M5
// plan Q1, Q14).
func TestOrder_BR19_Q1_SplitDebt(t *testing.T) {
	lan := domain.Customer{ID: kernel.NewID(), Name: "Chị Lan", Phone: ptr(kernel.Phone("0912345678"))}
	in := domain.OrderInput{CustomerID: &lan.ID, Lines: []domain.LineInput{line(tea, "2", 35000), line(bread, "2", 15000)},
		Payments: []domain.PaymentInput{cash(20000, 20000), {Method: domain.PaymentBankTransfer, Amount: 10000},
			{Method: domain.PaymentDebt, Amount: 50000},
			{Method: domain.PaymentDebt, Amount: 20000}}}
	d := draft(t, in)
	if d.CustomerID() == nil || *d.CustomerID() != lan.ID {
		t.Fatalf("customer = %v", d.CustomerID())
	}
	p, err := d.Price(catalog, domain.NoDiscountLimit)
	if err != nil {
		t.Fatal(err)
	}
	costs := map[int]domain.LineCost{2: {UnitCost: 9000}}
	c := domain.Completion{HouseholdID: household, StoreID: store, By: seller, At: soldAt, Seq: 1, Costs: costs, Customer: &lan}
	o, err := p.Complete(c)
	if err != nil {
		t.Fatal(err)
	}
	if s := o.State(); s.Customer != &lan || s.Debt() != 70000 {
		t.Errorf("customer = %+v, debt = %d", s.Customer, s.Debt())
	}

	// Complete refuses a customer other than the draft's, or none.
	other := domain.Customer{ID: kernel.NewID(), Name: "Anh Minh"}
	for _, cu := range []*domain.Customer{nil, &other} {
		c.Customer = cu
		if _, err := p.Complete(c); err == nil {
			t.Errorf("customer %v: completed", cu)
		}
	}
	// And a customer on a draft that has none.
	in.CustomerID, in.Payments = nil, []domain.PaymentInput{cash(100000, 100000)}
	c.Customer = &lan
	p, err = draft(t, in).Price(catalog, domain.NoDiscountLimit)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Complete(c); err == nil {
		t.Error("customer on a draft without one: completed")
	}
	c.Customer = nil
	if o, err := p.Complete(c); err != nil || o.State().Debt() != 0 || o.State().Customer != nil {
		t.Errorf("cash sale: debt %d, customer %v, err %v", o.State().Debt(), o.State().Customer, err)
	}
}

// TestOrderDraft_BR17_CustomerInHash: the customer is part of the order, so
// a resend for another customer is another order; an order without one
// hashes as it did in M4, so its resends still match.
func TestOrderDraft_BR17_CustomerInHash(t *testing.T) {
	id := kernel.NewID()
	in := domain.OrderInput{Lines: []domain.LineInput{line(bread, "1", 15000)}, Payments: []domain.PaymentInput{cash(15000, 20000)}}
	plain, err := domain.NewOrderDraft(id, in)
	if err != nil {
		t.Fatal(err)
	}
	// The M4 fingerprint of this form: Note, Discount, Lines, Payments.
	m4 := fmt.Sprintf(`{"Note":"","Discount":{"Type":0,"Value":0},"Lines":[{"LineNo":1,"ProductID":"%s","Quantity":1000,"UnitPrice":15000}],`+
		`"Payments":[{"PaymentNo":1,"Method":1,"AccountID":null,"Amount":15000,"Tendered":20000}]}`, bread)
	if want := sha256.Sum256([]byte(m4)); !bytes.Equal(plain.Hash(), want[:]) {
		t.Error("an order without a customer no longer hashes as in M4")
	}
	a, b := kernel.NewID(), kernel.NewID()
	in.CustomerID = &a
	withA, _ := domain.NewOrderDraft(id, in)
	in.CustomerID = &b
	withB, _ := domain.NewOrderDraft(id, in)
	if bytes.Equal(withA.Hash(), plain.Hash()) || bytes.Equal(withA.Hash(), withB.Hash()) {
		t.Error("the customer is not in the hash")
	}
}
