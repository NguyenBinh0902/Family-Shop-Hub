package domain_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/google/uuid"

	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
)

var iphone, caseItem = kernel.NewID(), kernel.NewID()

func serials(pairs ...any) []domain.SerialInput {
	var out []domain.SerialInput
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, domain.SerialInput{Serial: pairs[i].(string), UnitCost: int64(pairs[i+1].(int))})
	}
	return out
}

// TestNewPurchaseReceipt_UC13_Serials: three iPhones, each at its own cost,
// beside cases counted by quantity.
func TestNewPurchaseReceipt_UC13_Serials(t *testing.T) {
	id := kernel.NewID()
	r, err := domain.NewPurchaseReceipt(id, household, store, user, receipt(
		domain.ReceiptLineInput{ProductID: iphone, Serials: serials(
			"35 1234 5678 90123", 18000000, "35-1234-5678-90124", 18200000, "351234567890125", 17900000)},
		domain.ReceiptLineInput{ProductID: caseItem, Quantity: "10", LineTotal: 500000},
	), now)
	if err != nil {
		t.Fatal(err)
	}
	s := r.State()
	if s.Total != 54600000 || len(s.Lines) != 2 {
		t.Fatalf("state = %+v", s)
	}
	want := domain.ReceiptLine{LineNo: 1, ProductID: iphone, Quantity: 3000, UnitCost: 18033333, LineTotal: 54100000,
		Serials: []domain.ReceiptSerial{
			{Serial: "351234567890123", UnitCost: 18000000},
			{Serial: "351234567890124", UnitCost: 18200000},
			{Serial: "351234567890125", UnitCost: 17900000},
		}}
	if !reflect.DeepEqual(s.Lines[0], want) || !s.Lines[0].IsSerial() || s.Lines[1].IsSerial() {
		t.Errorf("serial line = %+v", s.Lines[0])
	}
	if got := r.QuantityProductIDs(); !slices.Equal(got, []uuid.UUID{caseItem}) {
		t.Errorf("quantity products = %v", got)
	}

	units, moves := r.SerialUnits()
	if len(units) != 3 || len(moves) != 3 {
		t.Fatalf("%d units, %d movements, want 3 of each", len(units), len(moves))
	}
	for i, u := range units {
		us, m := u.State(), moves[i]
		if us.ID == uuid.Nil || us.HouseholdID != household || us.StoreID != store || us.ProductID != iphone ||
			us.Serial != want.Serials[i].Serial || us.UnitCost != want.Serials[i].UnitCost || us.Status != domain.SerialInStock ||
			us.ReceiptID != id || us.CreatedAt != now || us.SoldOrderID != nil || us.ReservedDepositID != nil {
			t.Errorf("unit %d = %+v", i, us)
		}
		// BR-37: +1 at the unit's own cost (BR-09).
		if m.SerialUnitID == nil || *m.SerialUnitID != us.ID || m.ProductID != iphone || m.Type != domain.MovementReceipt ||
			m.QuantityDelta != 1000 || m.UnitCost != us.UnitCost || m.RefType != domain.RefPurchaseReceipt || m.RefID != id ||
			m.OccurredAt != now || m.CreatedBy != user || m.ID == uuid.Nil {
			t.Errorf("movement %d = %+v", i, m)
		}
	}
	if units[0].State().ID == units[1].State().ID || moves[0].ID == moves[1].ID {
		t.Error("units or movements share an id")
	}

	// Apply leaves the serial line alone: it has no stock level.
	levels := map[uuid.UUID]*domain.StockLevel{caseItem: {}}
	qmoves, err := r.Apply(levels)
	if err != nil || len(qmoves) != 1 || qmoves[0].ProductID != caseItem || qmoves[0].SerialUnitID != nil || levels[caseItem].OnHand != 10000 {
		t.Errorf("apply: %v %+v %+v", err, qmoves, levels[caseItem])
	}
}

func TestNewPurchaseReceipt_UC13_SerialChecks(t *testing.T) {
	// Serials is never nil here: a nil list means a quantity line.
	line := func(in ...domain.SerialInput) domain.ReceiptLineInput {
		return domain.ReceiptLineInput{ProductID: iphone, Serials: append([]domain.SerialInput{}, in...)}
	}
	for name, tt := range map[string]struct {
		in   domain.ReceiptInput
		want []string
	}{
		"no unit":            {receipt(line()), []string{"lines[0].serials"}},
		"bad serial":         {receipt(line(serials("35.12", 1, "AB", 1)...)), []string{"lines[0].serials[0].serial", "lines[0].serials[1].serial"}},
		"negative cost":      {receipt(line(serials("AB12", -1)...)), []string{"lines[0].serials[0].unitCost"}},
		"too dear":           {receipt(line(serials("AB12", 100_000_000_001)...)), []string{"lines[0].serials[0].unitCost"}},
		"with quantity":      {receipt(domain.ReceiptLineInput{ProductID: iphone, Quantity: "1", Serials: serials("AB12", 1)}), []string{"lines[0].quantity"}},
		"with a total":       {receipt(domain.ReceiptLineInput{ProductID: iphone, LineTotal: 1, Serials: serials("AB12", 1)}), []string{"lines[0].quantity"}},
		"product twice":      {receipt(line(serials("AB12", 1)...), line(serials("AB13", 1)...)), []string{"lines[1].productId"}},
		"format beats BR-11": {receipt(line(serials("AB12", 1, "ab-12", 1, "X", 1)...)), []string{"lines[0].serials[2].serial"}},
	} {
		_, err := domain.NewPurchaseReceipt(kernel.NewID(), household, store, user, tt.in, now)
		if got := fieldsOf(t, err); !slices.Equal(got, tt.want) {
			t.Errorf("%s: fields %v, want %v (%v)", name, got, tt.want, err)
		}
	}
	many := make([]domain.SerialInput, 201)
	for i := range many {
		many[i] = domain.SerialInput{Serial: "AB" + string(rune('A'+i%26)) + string(rune('A'+i/26)), UnitCost: 1}
	}
	if _, err := domain.NewPurchaseReceipt(kernel.NewID(), household, store, user, receipt(line(many...)), now); !slices.Equal(fieldsOf(t, err), []string{"lines[0].serials"}) {
		t.Errorf("201 units: %v", err)
	}

	// BR-11: the same serial twice, also across lines and however typed.
	_, err := domain.NewPurchaseReceipt(kernel.NewID(), household, store, user, receipt(
		line(serials("35 1234", 1, "AB12", 1, "351234", 1)...),
		domain.ReceiptLineInput{ProductID: caseItem, Serials: serials("ab-12", 1)},
	), now)
	if !errors.Is(err, domain.ErrSerialTaken) {
		t.Fatalf("err = %v, want BR-11", err)
	}
	var e *kernel.Error
	errors.As(err, &e)
	var got []string
	for _, f := range e.Fields {
		got = append(got, f.Field)
	}
	if !slices.Equal(got, []string{"lines[0].serials[2].serial", "lines[1].serials[0].serial"}) {
		t.Errorf("BR-11 fields %v", got)
	}
}

func unit(status domain.SerialStatus, deposit *uuid.UUID) domain.SerialUnit {
	return domain.RestoreSerialUnit(domain.SerialUnitState{
		ID: kernel.NewID(), HouseholdID: household, StoreID: store, ProductID: iphone, Serial: "351234567890123",
		UnitCost: 18000000, Status: status, ReceiptID: kernel.NewID(), ReservedDepositID: deposit, CreatedAt: now,
	})
}

// TestSerialUnit_BR11_Moves walks the moves of domain/inventory.md.
func TestSerialUnit_BR11_Moves(t *testing.T) {
	deposit, other, order := kernel.NewID(), kernel.NewID(), kernel.NewID()
	warranty := kernel.Date{Year: 2028, Month: 1, Day: 15}

	u := unit(domain.SerialInStock, nil)
	if err := u.CanSell(nil); err != nil {
		t.Errorf("in stock: %v", err)
	}
	if err := u.CanSell(&deposit); !errors.Is(err, domain.ErrSerialUnavailable) {
		t.Errorf("in stock, sold from a deposit: %v", err)
	}
	if err := u.Reserve(deposit); err != nil || u.State().Status != domain.SerialReserved || *u.State().ReservedDepositID != deposit {
		t.Fatalf("reserve: %v %+v", err, u.State())
	}
	if err := u.Reserve(other); !errors.Is(err, domain.ErrSerialUnavailable) {
		t.Errorf("held twice: %v", err)
	}
	// UC-19: held, it is sold only from its own deposit.
	for _, d := range []*uuid.UUID{nil, &other} {
		if err := u.CanSell(d); !errors.Is(err, domain.ErrSerialUnavailable) {
			t.Errorf("held, sold with deposit %v: %v", d, err)
		}
		if err := u.Sell(order, 1, now, nil, d); !errors.Is(err, domain.ErrSerialUnavailable) || u.State().Status != domain.SerialReserved {
			t.Errorf("held, sold with deposit %v: %v", d, err)
		}
	}
	if err := u.Release(other); err == nil {
		t.Error("released by another deposit")
	}
	if err := u.Sell(order, 0, now, nil, &deposit); err == nil {
		t.Error("sold on line 0")
	}
	if err := u.Sell(order, 2, now, &warranty, &deposit); err != nil {
		t.Fatal(err)
	}
	s := u.State()
	if s.Status != domain.SerialSold || s.ReservedDepositID != nil || *s.SoldOrderID != order || s.SoldLineNo != 2 ||
		*s.SoldAt != now || *s.WarrantyUntil != warranty {
		t.Errorf("sold = %+v", s)
	}
	if err := u.Sell(order, 2, now, nil, nil); !errors.Is(err, domain.ErrSerialUnavailable) {
		t.Errorf("sold twice: %v", err)
	}
	if err := u.Reserve(deposit); !errors.Is(err, domain.ErrSerialUnavailable) {
		t.Errorf("sold, then held: %v", err)
	}
	if err := u.Unsell(kernel.NewID(), nil); err == nil {
		t.Error("unsold from another order")
	}
	// UC-20: the sale from the deposit is cancelled: held again.
	if err := u.Unsell(order, &deposit); err != nil {
		t.Fatal(err)
	}
	s = u.State()
	if s.Status != domain.SerialReserved || *s.ReservedDepositID != deposit || s.SoldOrderID != nil || s.SoldLineNo != 0 ||
		s.SoldAt != nil || s.WarrantyUntil != nil {
		t.Errorf("unsold to the deposit = %+v", s)
	}
	if err := u.Unsell(order, nil); err == nil {
		t.Error("unsold while held")
	}
	if err := u.Release(deposit); err != nil || u.State().Status != domain.SerialInStock || u.State().ReservedDepositID != nil {
		t.Errorf("release: %v %+v", err, u.State())
	}
	if err := u.Release(deposit); err == nil {
		t.Error("released while in stock")
	}
	// Sold without a deposit and cancelled: back in stock.
	if err := u.Sell(order, 1, now, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := u.Unsell(order, nil); err != nil || u.State().Status != domain.SerialInStock || u.State().ReservedDepositID != nil {
		t.Errorf("unsold: %v %+v", err, u.State())
	}
	for _, st := range []domain.SerialStatus{domain.SerialReturned, domain.SerialUnknown} {
		u := unit(st, nil)
		if u.CanSell(nil) == nil || u.Reserve(deposit) == nil {
			t.Errorf("status %d can be sold or held", st)
		}
	}
}
