package domain_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/sales/domain"
)

var iphone = kernel.NewID()

// iphones sells at 21.000.000 with 12 months of warranty (UC-18).
var iphones = map[uuid.UUID]domain.Product{
	iphone: {ID: iphone, Name: "iPhone 15", Unit: "máy", SellPrice: 21000000, Sellable: true,
		Tracking: domain.TrackingSerial, WarrantyMonths: 12},
	bread: catalog[bread],
}

func unitLine(unit uuid.UUID) domain.LineInput {
	return domain.LineInput{ProductID: iphone, Quantity: "1", UnitPrice: 21000000, SerialUnitID: &unit}
}

func payDeposit(deposit uuid.UUID, amount int64) domain.PaymentInput {
	return domain.PaymentInput{Method: domain.PaymentDeposit, Amount: amount, DepositID: &deposit}
}

func sellUnit(t *testing.T, products map[uuid.UUID]domain.Product, at time.Time) domain.Line {
	t.Helper()
	unit := kernel.NewID()
	p, err := draft(t, domain.OrderInput{Lines: []domain.LineInput{unitLine(unit)},
		Payments: []domain.PaymentInput{{Method: domain.PaymentBankTransfer, Amount: 21000000}}}).Price(products, 0)
	if err != nil {
		t.Fatal(err)
	}
	o, err := p.Complete(domain.Completion{HouseholdID: household, StoreID: store, By: seller, At: at, Seq: 1,
		Serials: map[int]domain.SerialCost{1: {Serial: "351234567890123", UnitCost: 18000000}}})
	if err != nil {
		t.Fatal(err)
	}
	l := o.State().Lines[0]
	if l.SerialUnitID == nil || *l.SerialUnitID != unit {
		t.Errorf("unit %v, want %v", l.SerialUnitID, unit)
	}
	return l
}

// vn is a moment of a business day in Vietnam.
func vn(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 9, 0, 0, 0, kernel.Vietnam)
}

// TestOrder_UC18_BR12_SerialSale: a unit is sold at its own cost (BR-09,
// BR-10), with a warranty from the day of sale (BR-12).
func TestOrder_UC18_BR12_SerialSale(t *testing.T) {
	l := sellUnit(t, iphones, vn(2027, 1, 15))
	if l.UnitCost != 18000000 || l.CostMissing || l.Serial != "351234567890123" || l.Quantity != 1000 || l.LineTotal != 21000000 ||
		l.WarrantyUntil == nil || *l.WarrantyUntil != (kernel.Date{Year: 2028, Month: 1, Day: 15}) {
		t.Errorf("line = %+v, warranty %v", l, l.WarrantyUntil)
	}
	short := map[uuid.UUID]domain.Product{iphone: iphones[iphone]}
	p := short[iphone]
	p.WarrantyMonths = 1
	short[iphone] = p
	if l := sellUnit(t, short, vn(2027, 1, 31)); *l.WarrantyUntil != (kernel.Date{Year: 2027, Month: 2, Day: 28}) {
		t.Errorf("31/01 + 1 month = %v, want 28/02/2027", l.WarrantyUntil)
	}
	// 23:30 on 14/01 UTC is 06:30 on 15/01 in Vietnam: the business day counts.
	if l := sellUnit(t, iphones, time.Date(2027, 1, 14, 23, 30, 0, 0, time.UTC)); *l.WarrantyUntil != (kernel.Date{Year: 2028, Month: 1, Day: 15}) {
		t.Errorf("warranty from the UTC day: %v", l.WarrantyUntil)
	}
	p.WarrantyMonths = 0
	short[iphone] = p
	if l := sellUnit(t, short, vn(2027, 1, 15)); l.WarrantyUntil != nil {
		t.Errorf("no warranty months, warranty %v", l.WarrantyUntil)
	}
}

func TestOrder_UC18_SerialChecks(t *testing.T) {
	a, b := kernel.NewID(), kernel.NewID()
	pay := []domain.PaymentInput{{Method: domain.PaymentBankTransfer, Amount: 42000000}}
	// Two units of one product are two lines; one unit twice is not.
	d := draft(t, domain.OrderInput{Lines: []domain.LineInput{unitLine(a), unitLine(b)}, Payments: pay})
	if got := d.SerialUnitIDs(); !slices.Equal(got, []uuid.UUID{a, b}) {
		t.Errorf("units = %v", got)
	}
	_, err := domain.NewOrderDraft(kernel.NewID(), domain.OrderInput{Lines: []domain.LineInput{unitLine(a), unitLine(a)}, Payments: pay})
	if got := fieldsOf(t, err, kernel.CodeValidation); !slices.Equal(got, []string{"lines[1].serialUnitId"}) {
		t.Errorf("same unit twice: %v", got)
	}
	two := unitLine(a)
	two.Quantity = "2"
	_, err = domain.NewOrderDraft(kernel.NewID(), domain.OrderInput{Lines: []domain.LineInput{two}, Payments: pay})
	if got := fieldsOf(t, err, kernel.CodeValidation); !slices.Equal(got, []string{"lines[0].quantity"}) {
		t.Errorf("two of a unit: %v", got)
	}
	// A unit on a product without serials, and a serial product without one.
	onBread := line(bread, "1", 15000)
	onBread.SerialUnitID = &a
	noUnit := unitLine(b)
	noUnit.SerialUnitID = nil
	_, err = draft(t, domain.OrderInput{Lines: []domain.LineInput{onBread, noUnit},
		Payments: []domain.PaymentInput{cash(21015000, 21015000)}}).Price(iphones, 0)
	if got := fieldsOf(t, err, kernel.CodeValidation); !slices.Equal(got, []string{"lines[0].serialUnitId", "lines[1].serialUnitId"}) {
		t.Errorf("units on the wrong lines: %v", got)
	}

	p, err := draft(t, domain.OrderInput{Lines: []domain.LineInput{unitLine(a), line(bread, "1", 15000)},
		Payments: []domain.PaymentInput{cash(21015000, 21015000)}}).Price(iphones, 0)
	if err != nil {
		t.Fatal(err)
	}
	c := domain.Completion{HouseholdID: household, StoreID: store, By: seller, At: soldAt, Seq: 1,
		Costs: map[int]domain.LineCost{2: {UnitCost: 9000}}}
	if _, err := p.Complete(c); err == nil {
		t.Error("completed without the unit")
	}
	c.Serials = map[int]domain.SerialCost{1: {Serial: "AB12", UnitCost: 18000000}, 2: {Serial: "CD34", UnitCost: 1}}
	if _, err := p.Complete(c); err == nil {
		t.Error("completed with a unit on the quantity line")
	}
	c.Serials = map[int]domain.SerialCost{1: {UnitCost: 18000000}}
	if _, err := p.Complete(c); err == nil {
		t.Error("completed with a unit without serial")
	}
	c.Serials = map[int]domain.SerialCost{1: {Serial: "AB12", UnitCost: -1}}
	if _, err := p.Complete(c); err == nil {
		t.Error("completed with a negative unit cost")
	}
	c.Serials = map[int]domain.SerialCost{1: {Serial: "AB12", UnitCost: 18000000}}
	o, err := p.Complete(c)
	if err != nil {
		t.Fatal(err)
	}
	if got := o.State().SerialLines(); len(got) != 1 || got[0].LineNo != 1 || o.State().Lines[1].SerialUnitID != nil {
		t.Errorf("serial lines = %+v", got)
	}
}

// TestOrder_BR17_SerialInHash: which unit is sold, and which deposit is
// taken off, is part of the order's content.
func TestOrder_BR17_SerialInHash(t *testing.T) {
	lan, dep := kernel.NewID(), kernel.NewID()
	in := func(unit uuid.UUID, deposit *uuid.UUID) domain.OrderInput {
		pays := []domain.PaymentInput{{Method: domain.PaymentBankTransfer, Amount: 21000000}}
		if deposit != nil {
			pays = []domain.PaymentInput{payDeposit(*deposit, 2000000), {Method: domain.PaymentBankTransfer, Amount: 19000000}}
		}
		return domain.OrderInput{CustomerID: &lan, Lines: []domain.LineInput{unitLine(unit)}, Payments: pays}
	}
	a, b := kernel.NewID(), kernel.NewID()
	hashes := [][]byte{
		draft(t, in(a, nil)).Hash(), draft(t, in(b, nil)).Hash(),
		draft(t, in(a, &dep)).Hash(), draft(t, in(a, ptr(kernel.NewID()))).Hash(),
	}
	for i := range hashes {
		for j := range i {
			if string(hashes[i]) == string(hashes[j]) {
				t.Errorf("orders %d and %d hash the same", i, j)
			}
		}
	}
	if string(draft(t, in(a, &dep)).Hash()) != string(hashes[2]) {
		t.Error("the same order hashes differently")
	}
}

// TestOrder_UC19_BR18_TakeDeposits: a deposit of 2.000.000 on a unit of
// 21.000.000, the rest by transfer.
func TestOrder_UC19_BR18_TakeDeposits(t *testing.T) {
	lan, other := kernel.NewID(), kernel.NewID()
	unit, dep := kernel.NewID(), kernel.NewID()
	ref := domain.DepositRef{ID: dep, CustomerID: lan, SerialUnitID: unit, Amount: 2000000, Active: true}
	price := func(customer *uuid.UUID, pays ...domain.PaymentInput) domain.PricedOrder {
		t.Helper()
		p, err := draft(t, domain.OrderInput{CustomerID: customer, Lines: []domain.LineInput{unitLine(unit), line(bread, "1", 15000)},
			Payments: pays}).Price(iphones, 0)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	transfer := func(amount int64) domain.PaymentInput {
		return domain.PaymentInput{Method: domain.PaymentBankTransfer, Amount: amount}
	}

	p := price(&lan, payDeposit(dep, 2000000), transfer(19015000))
	if err := p.TakeDeposits(map[uuid.UUID]domain.DepositRef{dep: ref}); err != nil {
		t.Fatal(err)
	}
	if got := p.DepositFor(unit); got == nil || *got != dep {
		t.Errorf("deposit for the unit = %v", got)
	}
	if p.DepositFor(kernel.NewID()) != nil {
		t.Error("a deposit for another unit")
	}
	o, err := p.Complete(domain.Completion{HouseholdID: household, StoreID: store, By: seller, At: soldAt, Seq: 1,
		Costs: map[int]domain.LineCost{2: {UnitCost: 9000}}, Serials: map[int]domain.SerialCost{1: {Serial: "AB12", UnitCost: 18000000}},
		Customer: &domain.Customer{ID: lan, Name: "Chị Lan"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := o.State().DepositIDs(); !slices.Equal(got, []uuid.UUID{dep}) || o.State().Total != 21015000 {
		t.Errorf("deposits %v, total %v", got, o.State().Total)
	}

	elsewhere, inactive := ref, ref
	elsewhere.SerialUnitID = kernel.NewID()
	inactive.Active = false
	for name, c := range map[string]struct {
		p     domain.PricedOrder
		refs  map[uuid.UUID]domain.DepositRef
		field string
	}{
		"missing":        {price(&lan, payDeposit(dep, 2000000), transfer(19015000)), nil, "payments[0].depositId"},
		"used":           {price(&lan, payDeposit(dep, 2000000), transfer(19015000)), map[uuid.UUID]domain.DepositRef{dep: inactive}, "payments[0].depositId"},
		"another unit":   {price(&lan, payDeposit(dep, 2000000), transfer(19015000)), map[uuid.UUID]domain.DepositRef{dep: elsewhere}, "payments[0].depositId"},
		"other amount":   {price(&lan, transfer(18515000), payDeposit(dep, 2500000)), map[uuid.UUID]domain.DepositRef{dep: ref}, "payments[1].amount"},
		"other customer": {price(&other, payDeposit(dep, 2000000), transfer(19015000)), map[uuid.UUID]domain.DepositRef{dep: ref}, "customerId"},
		"no customer":    {price(nil, payDeposit(dep, 2000000), transfer(19015000)), map[uuid.UUID]domain.DepositRef{dep: ref}, "customerId"},
	} {
		err := c.p.TakeDeposits(c.refs)
		if !errors.Is(err, domain.ErrDepositMismatch) {
			t.Errorf("%s: err = %v, want BR-18", name, err)
			continue
		}
		if got := fieldsOf(t, err, "BR-18"); !slices.Equal(got, []string{c.field}) {
			t.Errorf("%s: fields %v, want %s", name, got, c.field)
		}
		if c.p.DepositFor(unit) != nil {
			t.Errorf("%s: a refused deposit is taken", name)
		}
	}

	// The form itself: a deposit named, once, and only on a DEPOSIT payment.
	for name, c := range map[string]struct {
		pays  []domain.PaymentInput
		field string
	}{
		"deposit twice": {[]domain.PaymentInput{payDeposit(dep, 1000000), payDeposit(dep, 1000000), transfer(19015000)}, "payments[1].depositId"},
		"on cash":       {[]domain.PaymentInput{{Method: domain.PaymentCash, Amount: 21015000, DepositID: &dep}}, "payments[0].depositId"},
	} {
		_, err := domain.NewOrderDraft(kernel.NewID(), domain.OrderInput{CustomerID: &lan,
			Lines: []domain.LineInput{unitLine(unit), line(bread, "1", 15000)}, Payments: c.pays})
		if got := fieldsOf(t, err, kernel.CodeValidation); !slices.Equal(got, []string{c.field}) {
			t.Errorf("%s: fields %v, want %s", name, got, c.field)
		}
	}
}

func TestDeposit_UC19(t *testing.T) {
	lan, unit, account := kernel.NewID(), kernel.NewID(), kernel.NewID()
	in := domain.DepositInput{CustomerID: lan, SerialUnitID: unit, Amount: 2000000, Method: domain.PaymentBankTransfer, AccountID: &account}
	open := domain.DepositOpening{HouseholdID: household, StoreID: store, By: seller, At: soldAt, SellPrice: 21000000}
	id := kernel.NewID()
	d, err := domain.NewDepositDraft(id, in)
	if err != nil {
		t.Fatal(err)
	}
	dep, err := d.Open(open)
	if err != nil {
		t.Fatal(err)
	}
	s := dep.State()
	if s.ID != id || s.HouseholdID != household || s.StoreID != store || s.CustomerID != lan || s.SerialUnitID != unit ||
		s.Amount != 2000000 || s.Method != domain.PaymentBankTransfer || *s.AccountID != account || s.Status != domain.DepositActive ||
		s.CreatedBy != seller || s.CreatedAt != soldAt || s.AppliedOrderID != nil || s.Cancel != nil || len(s.RequestHash) != 32 {
		t.Errorf("deposit = %+v", s)
	}
	if r := dep.Ref(); r != (domain.DepositRef{ID: id, CustomerID: lan, SerialUnitID: unit, Amount: 2000000, Active: true}) {
		t.Errorf("ref = %+v", r)
	}
	// BR-17: the same deposit again, or another under its id.
	if err := dep.CheckResend(store, d); err != nil {
		t.Errorf("resend: %v", err)
	}
	more := in
	more.Amount = 2500000
	d2, _ := domain.NewDepositDraft(id, more)
	if err := dep.CheckResend(store, d2); !errors.Is(err, domain.ErrDocumentIDTaken) {
		t.Errorf("other amount: %v", err)
	}
	if err := dep.CheckResend(kernel.NewID(), d); !errors.Is(err, domain.ErrDocumentIDTaken) {
		t.Errorf("other store: %v", err)
	}
	// At most the price.
	whole := in
	whole.Amount = 21000000
	if d, _ := domain.NewDepositDraft(kernel.NewID(), whole); d.ID() == uuid.Nil {
		t.Fatal("no draft")
	} else if _, err := d.Open(open); err != nil {
		t.Errorf("the whole price: %v", err)
	}
	whole.Amount = 21000001
	d3, _ := domain.NewDepositDraft(kernel.NewID(), whole)
	if _, err := d3.Open(open); !slices.Equal(fieldsOf(t, err, kernel.CodeValidation), []string{"amount"}) {
		t.Errorf("over the price: %v", err)
	}

	for name, c := range map[string]struct {
		change func(*domain.DepositInput)
		want   []string
	}{
		"no amount":       {func(in *domain.DepositInput) { in.Amount = 0 }, []string{"amount"}},
		"debt":            {func(in *domain.DepositInput) { in.Method, in.AccountID = domain.PaymentDebt, nil }, []string{"method"}},
		"cash to account": {func(in *domain.DepositInput) { in.Method = domain.PaymentCash }, []string{"accountId"}},
		"no customer":     {func(in *domain.DepositInput) { in.CustomerID = uuid.Nil }, []string{"customerId"}},
	} {
		bad := in
		c.change(&bad)
		_, err := domain.NewDepositDraft(kernel.NewID(), bad)
		if got := fieldsOf(t, err, kernel.CodeValidation); !slices.Equal(got, c.want) {
			t.Errorf("%s: fields %v, want %v", name, got, c.want)
		}
	}

	// Taken off an order, given back when the order is cancelled (UC-20).
	order := kernel.NewID()
	if err := dep.Apply(order); err != nil || dep.State().Status != domain.DepositApplied || *dep.State().AppliedOrderID != order {
		t.Fatalf("apply: %v %+v", err, dep.State())
	}
	if dep.Ref().Active {
		t.Error("an applied deposit is active")
	}
	if err := dep.Apply(kernel.NewID()); !errors.Is(err, domain.ErrDepositNotActive) {
		t.Errorf("applied twice: %v", err)
	}
	if err := dep.Cancel(domain.CancelInput{Mode: domain.CancelForfeit, Reason: "x"}, seller, soldAt); !errors.Is(err, domain.ErrDepositNotActive) {
		t.Errorf("cancel while applied: %v", err)
	}
	if err := dep.Unapply(kernel.NewID()); err == nil {
		t.Error("unapplied by another order")
	}
	if err := dep.Unapply(order); err != nil || dep.State().Status != domain.DepositActive || dep.State().AppliedOrderID != nil {
		t.Fatalf("unapply: %v %+v", err, dep.State())
	}
	if err := dep.Unapply(order); err == nil {
		t.Error("unapplied twice")
	}

	// M6 plan Q5: a refund goes back as it came, unless the form says.
	refund := dep
	at := soldAt.Add(time.Hour)
	if err := refund.Cancel(domain.CancelInput{Mode: domain.CancelRefund, Reason: "  Khách đổi ý "}, seller, at); err != nil {
		t.Fatal(err)
	}
	c := refund.State().Cancel
	if refund.State().Status != domain.DepositCancelled || c.Mode != domain.CancelRefund || c.Reason != "Khách đổi ý" ||
		c.RefundMethod != domain.PaymentBankTransfer || *c.RefundAccountID != account || c.At != at || c.By != seller {
		t.Errorf("refund = %+v", c)
	}
	if err := refund.Cancel(domain.CancelInput{Mode: domain.CancelForfeit, Reason: "x"}, seller, at); !errors.Is(err, domain.ErrDepositNotActive) {
		t.Errorf("cancelled twice: %v", err)
	}
	inCash := dep
	if err := inCash.Cancel(domain.CancelInput{Mode: domain.CancelRefund, Reason: "x", RefundMethod: domain.PaymentCash}, seller, at); err != nil ||
		inCash.State().Cancel.RefundMethod != domain.PaymentCash || inCash.State().Cancel.RefundAccountID != nil {
		t.Errorf("refund in cash: %v %+v", err, inCash.State().Cancel)
	}
	kept := dep
	if err := kept.Cancel(domain.CancelInput{Mode: domain.CancelForfeit, Reason: "Quá hẹn"}, seller, at); err != nil ||
		kept.State().Cancel.RefundMethod != domain.PaymentUnknown || kept.State().Cancel.RefundAccountID != nil {
		t.Errorf("kept: %v %+v", err, kept.State().Cancel)
	}
	for name, c := range map[string]struct {
		in   domain.CancelInput
		want []string
	}{
		"no reason":          {domain.CancelInput{Mode: domain.CancelForfeit, Reason: " "}, []string{"reason"}},
		"no mode":            {domain.CancelInput{Reason: "x"}, []string{"mode"}},
		"kept and refunded":  {domain.CancelInput{Mode: domain.CancelForfeit, Reason: "x", RefundMethod: domain.PaymentCash}, []string{"refundMethod"}},
		"kept to an account": {domain.CancelInput{Mode: domain.CancelForfeit, Reason: "x", RefundAccountID: &account}, []string{"refundMethod"}},
		"refund as debt":     {domain.CancelInput{Mode: domain.CancelRefund, Reason: "x", RefundMethod: domain.PaymentDebt}, []string{"refundMethod"}},
		"cash to an account": {domain.CancelInput{Mode: domain.CancelRefund, Reason: "x", RefundMethod: domain.PaymentCash, RefundAccountID: &account}, []string{"refundAccountId"}},
		"account, no method": {domain.CancelInput{Mode: domain.CancelRefund, Reason: "x", RefundAccountID: &account}, []string{"refundAccountId"}},
	} {
		d := dep
		err := d.Cancel(c.in, seller, at)
		if got := fieldsOf(t, err, kernel.CodeValidation); !slices.Equal(got, c.want) {
			t.Errorf("%s: fields %v, want %v", name, got, c.want)
		}
		if d.State().Status != domain.DepositActive {
			t.Errorf("%s: cancelled anyway", name)
		}
	}
}
