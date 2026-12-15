package domain_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
)

func countLine(p uuid.UUID, counted, expected string) domain.CountLineInput {
	return domain.CountLineInput{ProductID: p, Counted: counted, ExpectedSystem: expected}
}

func TestNewCountDraft_Validation(t *testing.T) {
	tests := []struct {
		name   string
		reason string
		lines  []domain.CountLineInput
		want   []string
	}{
		{"BR-26 reason required", " ", []domain.CountLineInput{countLine(milk, "1", "1")}, []string{"reason"}},
		{"no lines", "Cuối tháng", nil, []string{"lines"}},
		{"UC-14 negative count", "Cuối tháng", []domain.CountLineInput{countLine(milk, "-1", "1")}, []string{"lines[0].countedQty"}},
		{"BR-34 too many decimals", "Cuối tháng", []domain.CountLineInput{countLine(milk, "0.0001", "1")}, []string{"lines[0].countedQty"}},
		{"bad expected", "Cuối tháng", []domain.CountLineInput{countLine(milk, "1", "x")}, []string{"lines[0].expectedSystemQty"}},
		{"same product twice", "Cuối tháng", []domain.CountLineInput{countLine(milk, "1", "1"), countLine(milk, "2", "1")},
			[]string{"lines[1].productId"}},
	}
	for _, tt := range tests {
		_, err := domain.NewCountDraft(kernel.NewID(), household, store, user, tt.reason, tt.lines)
		if got := fieldsOf(t, err); !slices.Equal(got, tt.want) {
			t.Errorf("%s: fields %v, want %v", tt.name, got, tt.want)
		}
	}
	tooMany := make([]domain.CountLineInput, 1001)
	for i := range tooMany {
		tooMany[i] = countLine(kernel.NewID(), "0", "-2.5") // stock may be negative (BR-13)
	}
	if got := fieldsOf(t, func() error {
		_, err := domain.NewCountDraft(kernel.NewID(), household, store, user, "x", tooMany)
		return err
	}()); !slices.Equal(got, []string{"lines"}) {
		t.Errorf("1001 lines: %v", got)
	}
	if _, err := domain.NewCountDraft(kernel.NewID(), household, store, user, "x", tooMany[:1000]); err != nil {
		t.Errorf("1000 lines: %v", err)
	}
}

func TestCountDraft_Confirm_UC14(t *testing.T) {
	id, tea := kernel.NewID(), kernel.NewID()
	d, err := domain.NewCountDraft(id, household, store, user, " Kiểm kê cuối tháng ", []domain.CountLineInput{
		countLine(milk, "2000", "2300"), // 2.300 → 2.000
		countLine(sugar, "1.5", "1.5"),  // matches
		countLine(tea, "3", "0"),        // never received: no cost (Q21)
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(d.ProductIDs(), []uuid.UUID{milk, sugar, tea}) {
		t.Errorf("product ids = %v", d.ProductIDs())
	}
	levels := map[uuid.UUID]*domain.StockLevel{
		milk: {OnHand: 2300_000, AvgCost: money(32)}, sugar: {OnHand: 1500, AvgCost: money(20000)}, tea: {},
	}
	c, moves, err := d.Confirm(levels, now)
	if err != nil {
		t.Fatal(err)
	}
	s := c.State()
	if s.ID != id || s.Reason != "Kiểm kê cuối tháng" || s.CountedAt != now || s.HouseholdID != household || s.StoreID != store || s.CreatedBy != user {
		t.Errorf("count = %+v", s)
	}
	wantLines := []domain.CountLine{
		{ProductID: milk, SystemQty: 2300_000, CountedQty: 2000_000, Delta: -300_000},
		{ProductID: sugar, SystemQty: 1500, CountedQty: 1500, Delta: 0},
		{ProductID: tea, SystemQty: 0, CountedQty: 3000, Delta: 3000},
	}
	if !slices.Equal(s.Lines, wantLines) {
		t.Errorf("lines = %+v", s.Lines)
	}
	if levels[milk].OnHand != 2000_000 || *levels[milk].AvgCost != 32 || levels[tea].OnHand != 3000 || levels[tea].AvgCost != nil {
		t.Errorf("levels: milk %+v tea %+v", *levels[milk], *levels[tea])
	}
	if len(moves) != 2 {
		t.Fatalf("movements = %+v, want only the lines that differ", moves)
	}
	m := moves[0]
	if m.ProductID != milk || m.Type != domain.MovementAdjustment || m.QuantityDelta != -300_000 || m.UnitCost != 32 ||
		m.RefType != domain.RefStockCount || m.RefID != id || m.OccurredAt != now || m.CreatedBy != user || m.ID == uuid.Nil {
		t.Errorf("milk movement = %+v", m)
	}
	if moves[1].ProductID != tea || moves[1].QuantityDelta != 3000 || moves[1].UnitCost != 0 {
		t.Errorf("Q21 tea movement = %+v", moves[1])
	}
	if got := domain.RestoreStockCount(s).State(); !slices.Equal(got.Lines, wantLines) {
		t.Errorf("restore = %+v", got)
	}
}

func TestCountDraft_Confirm_Q6_StockChanged(t *testing.T) {
	d, err := domain.NewCountDraft(kernel.NewID(), household, store, user, "x", []domain.CountLineInput{
		countLine(milk, "2000", "2300"), countLine(sugar, "1", "1"), countLine(kernel.NewID(), "1", "1"),
	})
	if err != nil {
		t.Fatal(err)
	}
	third := d.ProductIDs()[2]
	levels := map[uuid.UUID]*domain.StockLevel{milk: {OnHand: 2300_000}, sugar: {OnHand: 1000}, third: {OnHand: -500}}
	_, moves, err := d.Confirm(levels, now)
	var e *kernel.Error
	if !errors.As(err, &e) || !errors.Is(err, domain.ErrStockChanged) || moves != nil {
		t.Fatalf("err = %v, moves %v", err, moves)
	}
	if len(e.Fields) != 1 || e.Fields[0].Field != "lines[2].expectedSystemQty" || e.Fields[0].Message != "Tồn hiện tại: -0.5" {
		t.Errorf("fields = %+v", e.Fields)
	}
	// Nothing changed, not even the lines that matched.
	if levels[milk].OnHand != 2300_000 || levels[sugar].OnHand != 1000 {
		t.Errorf("levels changed: milk %d sugar %d", levels[milk].OnHand, levels[sugar].OnHand)
	}
	if _, _, err := d.Confirm(map[uuid.UUID]*domain.StockLevel{milk: {}}, now); err == nil || errors.Is(err, domain.ErrStockChanged) {
		t.Errorf("missing level: %v", err)
	}
}
