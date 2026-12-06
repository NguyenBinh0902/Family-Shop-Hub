package domain

import (
	"errors"
	"testing"
)

func TestCheckCanAddStore_BR27(t *testing.T) {
	for _, tt := range []struct {
		open, max int
		ok        bool
	}{{0, 5, true}, {4, 5, true}, {5, 5, false}, {6, 5, false}, {1, 1, false}, {0, 1, true}} {
		err := CheckCanAddStore(tt.open, tt.max)
		if (err == nil) != tt.ok || (!tt.ok && !errors.Is(err, ErrStoreLimit)) {
			t.Errorf("CheckCanAddStore(%d, %d) = %v", tt.open, tt.max, err)
		}
	}
}
