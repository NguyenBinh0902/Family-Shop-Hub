package kernel

import (
	"errors"
	"math"
	"testing"
)

func TestDivRound_BR33_HalfAwayFromZero(t *testing.T) {
	tests := []struct {
		name     string
		num, den int64
		want     int64
	}{
		{"exact", 10, 2, 5},
		{"below half rounds down", 74_000, 7, 10_571}, // 10.571,43 (inventory.md example)
		{"half rounds up", 5, 2, 3},
		{"above half rounds up", 7, 4, 2},
		{"negative half rounds away from zero", -5, 2, -3},
		{"negative divisor half", 5, -2, -3},
		{"both negative half", -5, -2, 3},
		{"negative below half", -74_000, 7, -10_571},
		{"zero numerator", 0, 7, 0},
		{"large divisor no overflow", math.MaxInt64, math.MaxInt64 - 1, 1},
		{"min int64 numerator", math.MinInt64, 2, math.MinInt64 / 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DivRound(tt.num, tt.den); got != tt.want {
				t.Errorf("DivRound(%d, %d) = %d, want %d", tt.num, tt.den, got, tt.want)
			}
		})
	}
}

func TestDivRound_ReversalIsExactNegation(t *testing.T) {
	// The reason for rounding away from zero: reversing an entry must give
	// exactly the negated amount.
	for num := int64(-50); num <= 50; num++ {
		if DivRound(-num, 4) != -DivRound(num, 4) {
			t.Fatalf("DivRound(%d, 4) is not symmetric", num)
		}
	}
}

func TestMulDivRound_BR33(t *testing.T) {
	tests := []struct {
		name      string
		a, b, den int64
		want      int64
		wantErr   error
	}{
		{"simple", 3, 10_000, 1000, 30, nil},
		{"half up", 1, 1500, 1000, 2, nil},
		{"negative half away from zero", -1, 1500, 1000, -2, nil},
		{"intermediate exceeds int64 but result fits", math.MaxInt64, 1000, 1000, math.MaxInt64, nil},
		{"result overflows", math.MaxInt64, 2, 1, 0, ErrOverflow},
		{"negative result overflows", math.MinInt64, 2, 1, 0, ErrOverflow},
		{"min int64 fits", math.MinInt64, 1, 1, math.MinInt64, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MulDivRound(tt.a, tt.b, tt.den)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("MulDivRound(%d, %d, %d) = %d, want %d", tt.a, tt.b, tt.den, got, tt.want)
			}
		})
	}
}

func TestMulAddDivRound_BR33(t *testing.T) {
	tests := []struct {
		name          string
		a, b, c, d, n int64
		want          int64
		overflow      bool
	}{
		// domain/inventory.md: 10 kg at 50.000 plus 5 kg for 280.000, in
		// thousandths of a kg: (10000×50000 + 1000×280000) / 15000.
		{"BR-09 example", 10000, 50000, 1000, 280000, 15000, 52000, false},
		// 3 cups at 10.000 plus 4 cups for 44.000: 74.000 / 7 = 10.571,43.
		{"BR-33 rounds down below half", 3000, 10000, 1000, 44000, 7000, 10571, false},
		{"exact half rounds up", 1, 1, 0, 0, 2, 1, false},
		{"just below half", 2, 1, 0, 0, 5, 0, false},
		{"zero numerator", 0, 5, 0, 7, 3, 0, false},
		// Each product alone overflows int64; the average fits.
		{"128-bit numerator", math.MaxInt64, 4, math.MaxInt64, 4, 8, math.MaxInt64, false},
		{"result too large", math.MaxInt64, 2, 0, 0, 1, 0, true},
		{"largest numerator", math.MaxInt64, math.MaxInt64, math.MaxInt64, math.MaxInt64, math.MaxInt64, 0, true},
		// 2^32 × 2^32 = 2^64: the high word equals the divisor.
		{"quotient of exactly 2^64", 1 << 32, 1 << 32, 0, 0, 1, 0, true},
		{"quotient 2^63 is past int64", 1 << 32, 1 << 32, 0, 0, 2, 0, true},
		{"quotient 2^62 fits", 1 << 32, 1 << 32, 0, 0, 4, 1 << 62, false},
	}
	for _, tt := range tests {
		got, err := MulAddDivRound(tt.a, tt.b, tt.c, tt.d, tt.n)
		if tt.overflow {
			if !errors.Is(err, ErrOverflow) {
				t.Errorf("%s: got %d, %v; want ErrOverflow", tt.name, got, err)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("%s: got %d, %v; want %d", tt.name, got, err, tt.want)
		}
	}
}

func TestMulAddDivRound_PanicsOnNegative(t *testing.T) {
	for _, args := range [][5]int64{{-1, 1, 1, 1, 1}, {1, 1, 1, -1, 1}, {1, 1, 1, 1, 0}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%v did not panic", args)
				}
			}()
			_, _ = MulAddDivRound(args[0], args[1], args[2], args[3], args[4])
		}()
	}
}
