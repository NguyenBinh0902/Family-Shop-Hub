package domain_test

import (
	"errors"
	"math"
	"testing"

	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
)

func TestStockLevel_Receive_BR09_BR28_BR33(t *testing.T) {
	tests := []struct {
		name     string
		before   domain.StockLevel
		q        kernel.Quantity
		total    kernel.Money
		onHand   kernel.Quantity
		wantCost string
	}{
		{"BR-28 first receipt", domain.StockLevel{}, 10000_000, 300000, 10000_000, "30"},
		{"BR-09 domain/inventory.md example", domain.StockLevel{OnHand: 10000, AvgCost: money(50000)}, 5000, 280000, 15000, "52000"},
		// UC-12: 10.000 ml at 30 plus 5.000 ml for 180.000 = 480.000 / 15.000.
		{"UC-12 milk", domain.StockLevel{OnHand: 10000_000, AvgCost: money(30)}, 5000_000, 180000, 15000_000, "32"},
		{"BR-28 negative stock restarts the average", domain.StockLevel{OnHand: -200_000, AvgCost: money(20)}, 1000_000, 35000, 800_000, "35"},
		{"BR-28 zero stock restarts the average", domain.StockLevel{OnHand: 0, AvgCost: money(20)}, 1000, 35000, 1000, "35000"},
		{"BR-28 counted stock without a cost", domain.StockLevel{OnHand: 5000}, 1000, 7000, 6000, "7000"},
		{"BR-33 rounds below half down", domain.StockLevel{OnHand: 3000, AvgCost: money(10000)}, 4000, 44000, 7000, "10571"},
		{"BR-33 half rounds up", domain.StockLevel{OnHand: 1000, AvgCost: money(1)}, 1000, 2, 2000, "2"},
		{"BR-33 first receipt half rounds up", domain.StockLevel{}, 2000, 3, 2000, "2"},
		// The total, not a rounded unit price, enters the average: 0.3 kg
		// for 1.000 is 3.333,33 per kg; three of them make 1 kg at 3.333.
		{"BR-34 fraction", domain.StockLevel{OnHand: 600, AvgCost: money(3333)}, 300, 1000, 900, "3333"},
		{"free goods lower the average", domain.StockLevel{OnHand: 1000, AvgCost: money(100)}, 1000, 0, 2000, "50"},
	}
	for _, tt := range tests {
		s := tt.before
		if err := s.Receive(tt.q, tt.total); err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if s.OnHand != tt.onHand || costOf(s.AvgCost) != tt.wantCost {
			t.Errorf("%s: on hand %d cost %s, want %d %s", tt.name, s.OnHand, costOf(s.AvgCost), tt.onHand, tt.wantCost)
		}
	}
}

func TestStockLevel_Receive_Overflow(t *testing.T) {
	s := domain.StockLevel{OnHand: math.MaxInt64 - 999, AvgCost: money(1)}
	if err := s.Receive(1000, 1); !errors.Is(err, domain.ErrStockOverflow) {
		t.Errorf("err = %v", err)
	}
	if s.OnHand != math.MaxInt64-999 || *s.AvgCost != 1 {
		t.Errorf("level changed: %+v", s)
	}
	ok := domain.StockLevel{OnHand: math.MaxInt64 - 1000}
	if err := ok.Receive(1000, 1); err != nil || ok.OnHand != math.MaxInt64 {
		t.Errorf("at the limit: %v %d", err, ok.OnHand)
	}
}

func TestUnitCost_BR33(t *testing.T) {
	for _, tt := range []struct {
		q     kernel.Quantity
		total kernel.Money
		want  kernel.Money
	}{{5000_000, 180000, 36}, {3000, 10000, 3333}, {3000, 20000, 6667}, {500, 1000, 2000}, {1000, 0, 0}} {
		if got, err := domain.UnitCost(tt.q, tt.total); err != nil || got != tt.want {
			t.Errorf("UnitCost(%d, %d) = %d, %v; want %d", tt.q, tt.total, got, err, tt.want)
		}
	}
	if _, err := domain.UnitCost(1, math.MaxInt64); !errors.Is(err, domain.ErrStockOverflow) {
		t.Errorf("overflow: %v", err)
	}
}

func TestStockLevel_Consume_BR13(t *testing.T) {
	s := domain.StockLevel{OnHand: 2000, AvgCost: money(35)}
	if _, _, err := s.Consume(2001, false); !errors.Is(err, domain.ErrInsufficientStock) {
		t.Fatalf("err = %v, want BR-13", err)
	}
	if s.OnHand != 2000 {
		t.Errorf("BR-13 refusal changed the stock to %d", s.OnHand)
	}
	cost, missing, err := s.Consume(2000, false)
	if err != nil || cost != 35 || missing || s.OnHand != 0 || *s.AvgCost != 35 {
		t.Errorf("exact stock: cost %d missing %v err %v, level %+v", cost, missing, err, s)
	}
	if _, _, err := s.Consume(500, true); err != nil || s.OnHand != -500 {
		t.Errorf("BR-13 allowed: err %v on hand %d", err, s.OnHand)
	}
}

func TestStockLevel_Consume_BR28_NoCostYet(t *testing.T) {
	s := domain.StockLevel{}
	cost, missing, err := s.Consume(1000, true)
	if err != nil || cost != 0 || !missing || s.OnHand != -1000 || s.AvgCost != nil {
		t.Errorf("cost %d missing %v err %v, level %+v", cost, missing, err, s)
	}
	low := domain.StockLevel{OnHand: math.MinInt64 + 999}
	if _, _, err := low.Consume(1000, true); !errors.Is(err, domain.ErrStockOverflow) || low.OnHand != math.MinInt64+999 {
		t.Errorf("overflow: %v %d", err, low.OnHand)
	}
	edge := domain.StockLevel{OnHand: math.MinInt64 + 1000}
	if _, _, err := edge.Consume(1000, true); err != nil || edge.OnHand != math.MinInt64 {
		t.Errorf("at the limit: %v %d", err, edge.OnHand)
	}
}

func TestStockLevel_RestoreAndAdjust(t *testing.T) {
	s := domain.StockLevel{OnHand: -500, AvgCost: money(35)}
	if err := s.Restore(1500); err != nil || s.OnHand != 1000 || *s.AvgCost != 35 {
		t.Errorf("BR-15 restore: %v %+v", err, s)
	}
	full := domain.StockLevel{OnHand: math.MaxInt64}
	if err := full.Restore(1); !errors.Is(err, domain.ErrStockOverflow) {
		t.Errorf("restore overflow: %v", err)
	}
	if d := s.AdjustTo(700); d != -300 || s.OnHand != 700 || *s.AvgCost != 35 {
		t.Errorf("UC-14 adjust: delta %d level %+v", d, s)
	}
}

func TestStockLevel_PanicsOnBadInput(t *testing.T) {
	for name, fn := range map[string]func(){
		"receive zero": func() { _ = (&domain.StockLevel{OnHand: 1000, AvgCost: money(1)}).Receive(0, 1) },
		"receive debt": func() { _ = (&domain.StockLevel{}).Receive(1, -1) },
		"consume zero": func() { _, _, _ = (&domain.StockLevel{}).Consume(0, true) },
		"restore zero": func() { _ = (&domain.StockLevel{}).Restore(0) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s did not panic", name)
				}
			}()
			fn()
		}()
	}
}
