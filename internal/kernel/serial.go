package kernel

import (
	"errors"
	"strings"
	"unicode"
)

// Serial is a normalized IMEI or frame number (M6 plan Q6): no spaces or
// dashes, upper case, 4 to 40 letters and digits. Construct it with
// ParseSerial; the zero value means "no serial".
type Serial string

// ErrInvalidSerial reports input that does not normalize to a valid serial.
var ErrInvalidSerial = errors.New("kernel: invalid serial")

// ParseSerial normalizes s as a scanner or a person types it: "35 1234
// 5678 90123" and "35-1234-5678-90123" are both "351234567890123". It does
// not check an IMEI's Luhn digit, since frame numbers have none.
func ParseSerial(s string) (Serial, error) {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '-' {
			return -1
		}
		return unicode.ToUpper(r)
	}, s)
	if len(s) < 4 || len(s) > 40 {
		return "", ErrInvalidSerial
	}
	for _, r := range s {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return "", ErrInvalidSerial
		}
	}
	return Serial(s), nil
}

// String returns the normalized serial.
func (s Serial) String() string { return string(s) }
