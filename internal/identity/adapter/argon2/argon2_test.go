package argon2

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

var cheap = Params{MemoryKiB: 64, Time: 1, Threads: 1}

func TestHasher(t *testing.T) {
	ctx := context.Background()
	h := New(cheap, 1)
	a, err := h.Hash(ctx, "mật khẩu")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := h.Hash(ctx, "mật khẩu")
	if a == b {
		t.Error("same hash twice: the salt is not random")
	}
	if !strings.HasPrefix(a, "$argon2id$v=19$m=64,t=1,p=1$") || strings.Contains(a, "mật") {
		t.Errorf("hash = %s", a)
	}
	for password, want := range map[string]bool{"mật khẩu": true, "mật khẩU": false, "": false, "mật khẩu ": false} {
		if ok, err := h.Verify(ctx, a, password); err != nil || ok != want {
			t.Errorf("Verify(%q) = %v, %v", password, ok, err)
		}
	}
	// Hashes made with older parameters stay valid after raising them.
	if ok, err := New(Params{MemoryKiB: 128, Time: 2, Threads: 1}, 1).Verify(ctx, a, "mật khẩu"); err != nil || !ok {
		t.Errorf("after changing parameters: %v, %v", ok, err)
	}
}

func TestDefaultParams_NFR06(t *testing.T) {
	if DefaultParams.MemoryKiB < 19*1024 || DefaultParams.Time < 2 || DefaultParams.Threads < 1 {
		t.Errorf("%+v is below the OWASP minimum", DefaultParams)
	}
}

func TestVerify_MalformedHashIsAnError(t *testing.T) {
	h := New(cheap, 1)
	good, _ := h.Hash(context.Background(), "x")
	p := strings.Split(good, "$")
	join := func(i int, v string) string {
		q := append([]string(nil), p...)
		q[i] = v
		return strings.Join(q, "$")
	}
	for _, bad := range []string{"", "plain", good + "$", join(0, "x"), join(1, "argon2i"), join(2, "v=16"), join(3, "m=64"),
		join(3, "m=64,t=0,p=1"), join(3, "m=64,t=1,p=0"), join(4, "!"), join(4, "AAAA"), join(5, "!"), join(5, "")} {
		if ok, err := h.Verify(context.Background(), bad, "x"); !errors.Is(err, errMalformed) || ok {
			t.Errorf("Verify(%q) = %v, %v", bad, ok, err)
		}
	}
}

func TestHasher_LimitsConcurrencyAndHonoursContext(t *testing.T) {
	h := New(cheap, 1)
	hash, err := h.Hash(context.Background(), "x")
	if err != nil {
		t.Fatal(err)
	}
	h.slots <- struct{}{} // the only slot is busy
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := h.Hash(ctx, "x"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Hash: %v", err)
	}
	if _, err := h.Verify(ctx, hash, "x"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Verify: %v", err)
	}
	<-h.slots
	if ok, err := h.Verify(context.Background(), hash, "x"); err != nil || !ok {
		t.Errorf("after the slot is free: %v, %v", ok, err)
	}
	if len(h.slots) != 0 {
		t.Error("a slot was not released")
	}
}
