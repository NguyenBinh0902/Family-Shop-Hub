package kernel

import (
	"errors"
	"math"
	"math/bits"
)

// ErrOverflow reports that an arithmetic result does not fit in an int64.
var ErrOverflow = errors.New("kernel: arithmetic overflow")

// DivRound returns num/den rounded to the nearest integer, with halves rounded
// away from zero (BR-33): 5/2 = 3 and -5/2 = -3. Rounding away from zero keeps
// a reversal exactly equal to the negation of the original entry.
//
// Like the / operator, it panics if den is zero.
func DivRound(num, den int64) int64 {
	q, r := num/den, num%den
	if r == 0 {
		return q
	}
	absR, absDen := absUint(r), absUint(den)
	// Compare r with den-r instead of 2r with den so the check cannot overflow.
	if absR >= absDen-absR {
		if (num < 0) != (den < 0) {
			q--
		} else {
			q++
		}
	}
	return q
}

// MulDivRound returns a*b/den rounded half away from zero (BR-33). The product
// is computed with 128 bits, so it is exact even when a*b alone would overflow
// an int64; ErrOverflow is returned only when the final result does not fit.
//
// It panics if den is zero.
func MulDivRound(a, b, den int64) (int64, error) {
	if den == 0 {
		panic("kernel: MulDivRound by zero")
	}
	negative := (a < 0) != (b < 0) != (den < 0)

	hi, lo := bits.Mul64(absUint(a), absUint(b))
	d := absUint(den)
	if hi >= d {
		// The quotient would need more than 64 bits; bits.Div64 would panic.
		return 0, ErrOverflow
	}
	q, r := bits.Div64(hi, lo, d)
	if r >= d-r {
		q++
	}
	return signed(q, negative)
}

// signed converts a magnitude plus sign back to int64, rejecting values that
// do not fit.
func signed(mag uint64, negative bool) (int64, error) {
	if negative {
		if mag > uint64(math.MaxInt64)+1 {
			return 0, ErrOverflow
		}
		// -mag wraps around in uint64; converting that to int64 yields the
		// intended negative value (two's complement), range checked above.
		return int64(-mag), nil
	}
	if mag > math.MaxInt64 {
		return 0, ErrOverflow
	}
	return int64(mag), nil
}

// absUint returns |v| as uint64; it is exact even for math.MinInt64.
func absUint(v int64) uint64 {
	if v < 0 {
		return uint64(-(v + 1)) + 1
	}
	return uint64(v)
}

// MulAddDivRound returns (a*b + c*d)/den rounded half up (BR-33), with the
// two products and their sum kept in 128 bits. It serves weighted averages
// such as the average cost (Q×C + q×c)/(Q+q), whose numerator can exceed
// int64 while the result does not; ErrOverflow is returned only when the
// result itself does not fit.
//
// Every argument must be non-negative and den positive, as in an average;
// anything else is a programming error and panics.
func MulAddDivRound(a, b, c, d, den int64) (int64, error) {
	if a < 0 || b < 0 || c < 0 || d < 0 || den <= 0 {
		panic("kernel: MulAddDivRound needs non-negative terms and a positive divisor")
	}
	hi1, lo1 := bits.Mul64(uint64(a), uint64(b))
	hi2, lo2 := bits.Mul64(uint64(c), uint64(d))
	// Both products are below 2^126, so their sum cannot carry out of
	// 128 bits.
	lo, carry := bits.Add64(lo1, lo2, 0)
	hi, _ := bits.Add64(hi1, hi2, carry)
	// The quotient fits in 64 bits only when hi < den (bits.Div64 panics
	// otherwise).
	if hi >= uint64(den) {
		return 0, ErrOverflow
	}
	q, r := bits.Div64(hi, lo, uint64(den))
	if r >= uint64(den)-r {
		q++
	}
	return signed(q, false)
}
