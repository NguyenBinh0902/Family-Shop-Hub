package kernel

import "strconv"

// Money is an amount in Vietnamese đồng. It is always an integer: VND has no
// minor unit in practice and floating point is never used for money (NFR-09).
type Money int64

// Add returns m + o.
func (m Money) Add(o Money) Money { return m + o }

// Sub returns m - o.
func (m Money) Sub(o Money) Money { return m - o }

// Neg returns -m, used when writing reversal entries.
func (m Money) Neg() Money { return -m }

// String returns the plain integer amount, for logs and debugging only.
// Formatting for people is the frontend's job, except inside the Vietnamese
// messages of business errors, which use Text.
func (m Money) String() string { return strconv.FormatInt(int64(m), 10) }

// Text writes the amount as a message shows it: "-1.500.000 đ".
func (m Money) Text() string {
	digits := strconv.FormatInt(int64(m), 10)
	sign := ""
	if m < 0 {
		sign, digits = "-", digits[1:]
	}
	out := make([]byte, 0, len(digits)+len(digits)/3)
	for i := range len(digits) {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, digits[i])
	}
	return sign + string(out) + " đ"
}
