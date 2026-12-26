package domain_test

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
)

var (
	household, store, user = kernel.NewID(), kernel.NewID(), kernel.NewID()
	milk, sugar            = kernel.NewID(), kernel.NewID()
)

func receipt(lines ...domain.ReceiptLineInput) domain.ReceiptInput {
	return domain.ReceiptInput{PaymentMethod: domain.PaymentCash, Lines: lines}
}

func TestNewPurchaseReceipt_UC12(t *testing.T) {
	id := kernel.NewID()
	r, err := domain.NewPurchaseReceipt(id, household, store, user, receipt(
		domain.ReceiptLineInput{ProductID: milk, Quantity: "5000", LineTotal: 180000},
		domain.ReceiptLineInput{ProductID: sugar, Quantity: "0.3", LineTotal: 1000},
	), now)
	if err != nil {
		t.Fatal(err)
	}
	s := r.State()
	if s.ID != id || s.Total != 181000 || s.ReceivedAt != now || s.CreatedBy != user || len(s.Lines) != 2 {
		t.Fatalf("state = %+v", s)
	}
	want := []domain.ReceiptLine{
		{LineNo: 1, ProductID: milk, Quantity: 5000_000, UnitCost: 36, LineTotal: 180000},
		{LineNo: 2, ProductID: sugar, Quantity: 300, UnitCost: 3333, LineTotal: 1000}, // BR-34
	}
	if !reflect.DeepEqual(s.Lines, want) {
		t.Errorf("lines = %+v", s.Lines)
	}
	if !slices.Equal(r.ProductIDs(), []uuid.UUID{milk, sugar}) {
		t.Errorf("product ids = %v", r.ProductIDs())
	}
	if got := domain.RestoreReceipt(s).State(); got.ID != id || !reflect.DeepEqual(got.Lines, want) {
		t.Errorf("restore = %+v", got)
	}
}

func TestNewPurchaseReceipt_Validation(t *testing.T) {
	account := kernel.NewID()
	line := func(q string, total int64) domain.ReceiptLineInput {
		return domain.ReceiptLineInput{ProductID: kernel.NewID(), Quantity: q, LineTotal: total}
	}
	tooMany := make([]domain.ReceiptLineInput, 201)
	for i := range tooMany {
		tooMany[i] = line("1", 1)
	}
	tests := []struct {
		name string
		in   domain.ReceiptInput
		want []string
	}{
		{"no lines", receipt(), []string{"lines"}},
		{"BR-34 too many decimals", receipt(line("0.0005", 1)), []string{"lines[0].quantity"}},
		{"zero quantity", receipt(line("1", 1), line("0", 1)), []string{"lines[1].quantity"}},
		{"negative quantity", receipt(line("-1", 1)), []string{"lines[0].quantity"}},
		{"not a number", receipt(line("một", 1)), []string{"lines[0].quantity"}},
		{"negative total", receipt(line("1", -1)), []string{"lines[0].lineTotal"}},
		{"total too large", receipt(line("1", 100_000_000_001)), []string{"lines[0].lineTotal"}},
		{"Q19 same product twice", receipt(domain.ReceiptLineInput{ProductID: milk, Quantity: "1"},
			domain.ReceiptLineInput{ProductID: milk, Quantity: "2"}), []string{"lines[1].productId"}},
		{"cash with an account", domain.ReceiptInput{PaymentMethod: domain.PaymentCash, PaymentAccountID: &account,
			Lines: []domain.ReceiptLineInput{line("1", 1)}}, []string{"paymentAccountId"}},
		{"no payment method", domain.ReceiptInput{Lines: []domain.ReceiptLineInput{line("1", 1)}}, []string{"paymentMethod"}},
		{"note too long", domain.ReceiptInput{PaymentMethod: domain.PaymentCash, Note: strings.Repeat("ữ", 501),
			Lines: []domain.ReceiptLineInput{line("1", 1)}}, []string{"note"}},
		{"too many lines", receipt(tooMany...), []string{"lines"}},
		{"everything", domain.ReceiptInput{Lines: []domain.ReceiptLineInput{line("0", -1)}},
			[]string{"lines[0].lineTotal", "lines[0].quantity", "paymentMethod"}},
	}
	for _, tt := range tests {
		_, err := domain.NewPurchaseReceipt(kernel.NewID(), household, store, user, tt.in, now)
		if got := fieldsOf(t, err); !slices.Equal(got, tt.want) {
			t.Errorf("%s: fields %v, want %v", tt.name, got, tt.want)
		}
	}
	for _, ok := range []domain.ReceiptInput{
		{PaymentMethod: domain.PaymentBankTransfer, PaymentAccountID: &account, Lines: []domain.ReceiptLineInput{line("1", 0)}},
		{PaymentMethod: domain.PaymentEWallet, Lines: []domain.ReceiptLineInput{line("1", 100_000_000_000)}}, // Q23: account optional
		receipt(tooMany[:200]...),
	} {
		if _, err := domain.NewPurchaseReceipt(kernel.NewID(), household, store, user, ok, now); err != nil {
			t.Errorf("%+v: %v", ok.PaymentMethod, err)
		}
	}
}

func TestPurchaseReceipt_Apply_BR37(t *testing.T) {
	id := kernel.NewID()
	r, err := domain.NewPurchaseReceipt(id, household, store, user, receipt(
		domain.ReceiptLineInput{ProductID: milk, Quantity: "5000", LineTotal: 180000},
		domain.ReceiptLineInput{ProductID: sugar, Quantity: "2", LineTotal: 50000},
	), now)
	if err != nil {
		t.Fatal(err)
	}
	levels := map[uuid.UUID]*domain.StockLevel{milk: {OnHand: 10000_000, AvgCost: money(30)}, sugar: {}}
	moves, err := r.Apply(levels)
	if err != nil {
		t.Fatal(err)
	}
	if levels[milk].OnHand != 15000_000 || *levels[milk].AvgCost != 32 || levels[sugar].OnHand != 2000 || *levels[sugar].AvgCost != 25000 {
		t.Errorf("levels: milk %+v sugar %+v", *levels[milk], *levels[sugar])
	}
	if len(moves) != 2 {
		t.Fatalf("%d movements, want one per line", len(moves))
	}
	m := moves[0]
	if m.ProductID != milk || m.Type != domain.MovementReceipt || m.QuantityDelta != 5000_000 || m.UnitCost != 36 ||
		m.RefType != domain.RefPurchaseReceipt || m.RefID != id || m.OccurredAt != now || m.CreatedBy != user || m.ID == uuid.Nil {
		t.Errorf("movement = %+v", m)
	}
	if moves[1].ProductID != sugar || moves[1].ID == m.ID {
		t.Errorf("second movement = %+v", moves[1])
	}

	if _, err := r.Apply(map[uuid.UUID]*domain.StockLevel{milk: {}}); err == nil {
		t.Error("a missing stock level was not reported")
	}
	full := map[uuid.UUID]*domain.StockLevel{milk: {}, sugar: {OnHand: math.MaxInt64}}
	if _, err := r.Apply(full); !errors.Is(err, domain.ErrStockOverflow) {
		t.Errorf("overflow: %v", err)
	}
}
