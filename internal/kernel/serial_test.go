package kernel

import (
	"errors"
	"testing"
)

func TestParseSerial_Q6(t *testing.T) {
	for in, want := range map[string]Serial{
		"351234567890123":    "351234567890123",
		"35 1234 5678 90123": "351234567890123", // UC-13: as typed
		"35-1234-5678-90123": "351234567890123",
		" rlhjc1234k\t":      "RLHJC1234K", // a frame number, lower case
		"ab12":               "AB12",
		"1234567890123456789012345678901234567890": "1234567890123456789012345678901234567890",
	} {
		got, err := ParseSerial(in)
		if err != nil || got != want {
			t.Errorf("ParseSerial(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{
		"", "   ", "AB1", "12345678901234567890123456789012345678901", // length
		"35.1234", "IMEI/1", "ĐẶC1234", "35_1234", // only letters and digits
	} {
		if got, err := ParseSerial(in); !errors.Is(err, ErrInvalidSerial) {
			t.Errorf("ParseSerial(%q) = %q, %v; want ErrInvalidSerial", in, got, err)
		}
	}
}

// TestAddMonthsClamped_BR12_Warranty: the warranty dates of UC-18.
func TestAddMonthsClamped_BR12_Warranty(t *testing.T) {
	for _, c := range []struct {
		from   Date
		months int
		want   Date
	}{
		{Date{2027, 1, 15}, 12, Date{2028, 1, 15}},
		{Date{2027, 1, 31}, 1, Date{2027, 2, 28}},
		{Date{2027, 1, 31}, 13, Date{2028, 2, 29}}, // leap year
		{Date{2027, 12, 31}, 6, Date{2028, 6, 30}},
	} {
		if got := c.from.AddMonthsClamped(c.months); got != c.want {
			t.Errorf("%v + %d months = %v, want %v", c.from, c.months, got, c.want)
		}
	}
}
