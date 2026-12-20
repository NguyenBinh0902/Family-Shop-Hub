package kernel_test

import (
	"testing"

	"familyshop-hub/internal/kernel"
)

func TestMoney_Text(t *testing.T) {
	for m, want := range map[kernel.Money]string{
		0: "0 đ", 500: "500 đ", 1000: "1.000 đ", 150000: "150.000 đ", 1234567: "1.234.567 đ", -1500000: "-1.500.000 đ",
		-999: "-999 đ",
	} {
		if got := m.Text(); got != want {
			t.Errorf("%d: %q, want %q", m, got, want)
		}
	}
}
