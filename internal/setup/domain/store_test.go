package domain

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

func TestParseStoreInfo(t *testing.T) {
	tests := []struct {
		name                         string
		storeName, address, phone, c string
		want                         []string
	}{
		{"valid", "Trà sữa Q1", "1 Lê Lợi", "0901234567", "blue", nil},
		{"no phone", "A", "", "", "pink", nil},
		{"phone normalized", "A", "", "+84 901 234 567", "red", nil},
		{"bad phone", "A", "", "12345", "red", []string{"phone"}},
		{"unknown color", "A", "", "", "black", []string{"color"}},
		{"no color", "A", "", "", "", []string{"color"}},
		{"blank name", " ", "", "", "red", []string{"name"}},
		{"name of 121", strings.Repeat("a", 121), "", "", "red", []string{"name"}},
		{"everything wrong", "", strings.Repeat("a", 301), "x", "x", []string{"name", "address", "phone", "color"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseStoreInfo(tt.storeName, tt.address, tt.phone, tt.c)
			if got := badFields(t, err); !slices.Equal(got, tt.want) {
				t.Errorf("bad fields %v, want %v", got, tt.want)
			}
		})
	}
	info, err := ParseStoreInfo(" A ", " B ", "+84 901 234 567", "teal")
	if want := (StoreInfo{"A", "B", "0901234567", ColorTeal}); err != nil || info != want {
		t.Errorf("got %+v, %v", info, err)
	}
	for _, c := range Colors {
		if _, err := ParseStoreInfo("A", "", "", string(c)); err != nil {
			t.Errorf("color %s refused", c)
		}
	}
	if len(Colors) != 8 {
		t.Errorf("%d colors, want 8 (domain/setup.md)", len(Colors))
	}
}

func storeType(allowNegative, available bool) StoreType {
	return StoreType{Code: "fnb.milk_tea", Version: 3, Available: available, AllowNegativeStock: allowNegative}
}

func newStore(t *testing.T, allowNegative bool) Store {
	t.Helper()
	s, err := NewStore(kernel.NewID(), kernel.NewID(), kernel.NewID(), storeType(allowNegative, true),
		StoreInfo{Name: "Trà sữa Q1", Color: ColorBlue}, t0)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNewStore_BR03_BR13(t *testing.T) {
	id, h, ent := kernel.NewID(), kernel.NewID(), kernel.NewID()
	info := StoreInfo{Name: "A", Color: ColorRed}
	for _, allow := range []bool{true, false} {
		s, err := NewStore(id, h, ent, storeType(allow, true), info, t0)
		if err != nil {
			t.Fatal(err)
		}
		want := StoreState{
			ID: id, HouseholdID: h, BusinessEntityID: ent, Info: info, TypeCode: "fnb.milk_tea", TypeVersion: 3,
			CostingMethod: "WEIGHTED_AVERAGE", AllowNegativeStock: allow, Status: StoreStatusActive, CreatedAt: t0, UpdatedAt: t0,
		}
		if got := s.State(); !equalState(got, want) {
			t.Errorf("state = %+v\nwant    %+v", got, want)
		}
		if !s.Open() || s.CheckWritable() != nil {
			t.Error("a new store is not open and writable")
		}
	}
	if _, err := NewStore(id, h, ent, storeType(true, false), info, t0); !errors.Is(err, ErrStoreTypeUnavailable) {
		t.Errorf("hidden type: %v", err)
	}
}

func equalState(a, b StoreState) bool {
	ptrEq := func(x, y *time.Time) bool { return (x == nil) == (y == nil) && (x == nil || x.Equal(*y)) }
	return ptrEq(a.CostingLockedAt, b.CostingLockedAt) && ptrEq(a.ClosedAt, b.ClosedAt) &&
		func() bool {
			a.CostingLockedAt, b.CostingLockedAt, a.ClosedAt, b.ClosedAt = nil, nil, nil, nil
			return a == b
		}()
}

func TestStore_Update_UC08(t *testing.T) {
	later := t0.Add(time.Hour)
	t.Run("all settings", func(t *testing.T) {
		s := newStore(t, false)
		set := StoreSettings{
			Info:             StoreInfo{Name: "Mới", Address: "B", Phone: "0901234567", Color: ColorPink},
			BusinessEntityID: kernel.NewID(), AllowNegativeStock: true, StaffDiscountCap: 15,
		}
		changed, err := s.Update(set, later)
		if err != nil || !changed || s.Settings() != set || !s.State().UpdatedAt.Equal(later) {
			t.Errorf("changed %v, err %v, settings %+v", changed, err, s.Settings())
		}
	})
	t.Run("no change", func(t *testing.T) {
		s := newStore(t, true)
		if changed, err := s.Update(s.Settings(), later); err != nil || changed || !s.State().UpdatedAt.Equal(t0) {
			t.Errorf("changed %v, err %v", changed, err)
		}
	})
	t.Run("discount cap bounds", func(t *testing.T) {
		for cap, ok := range map[int]bool{0: true, 100: true, -1: false, 101: false} {
			s := newStore(t, true)
			set := s.Settings()
			set.StaffDiscountCap = cap
			changed, err := s.Update(set, later)
			if !ok && changed {
				t.Errorf("cap %d: refused but reported as changed", cap)
			}
			if got := badFields(t, err); (got == nil) != ok || (!ok && !slices.Equal(got, []string{"staffDiscountCapPercent"})) {
				t.Errorf("cap %d: %v", cap, err)
			}
			if !ok && s.State().StaffDiscountCap != 0 {
				t.Errorf("cap %d was stored", cap)
			}
		}
	})
	t.Run("BR-04 entity locked after transactions", func(t *testing.T) {
		s := newStore(t, true)
		st := s.State()
		st.HasTransactions = true
		s = RestoreStore(st)
		set := s.Settings()
		set.BusinessEntityID = kernel.NewID()
		if changed, err := s.Update(set, later); changed || !errors.Is(err, ErrEntityLocked) || s.State().BusinessEntityID != st.BusinessEntityID {
			t.Errorf("err %v", err)
		}
		set = s.Settings()
		set.Info.Name = "Vẫn sửa được tên"
		if changed, err := s.Update(set, later); err != nil || !changed {
			t.Errorf("other settings must stay editable: %v", err)
		}
	})
	t.Run("read-only when not active", func(t *testing.T) {
		for status, want := range map[StoreStatus]error{StoreStatusSuspended: ErrStoreSuspended, StoreStatusClosed: ErrStoreClosed, StoreStatusUnknown: ErrStoreClosed} {
			fresh := newStore(t, true)
			st := fresh.State()
			st.Status = status
			s := RestoreStore(st)
			set := s.Settings()
			set.Info.Name = "x"
			if changed, err := s.Update(set, later); changed || !errors.Is(err, want) || s.State().Info.Name == "x" {
				t.Errorf("status %d: %v", status, err)
			}
		}
	})
}

func TestStore_Lifecycle_BR05(t *testing.T) {
	later := t0.Add(time.Hour)
	s := newStore(t, true)
	if err := s.Resume(later); !errors.Is(err, ErrStoreNotSuspended) {
		t.Errorf("resume an active store: %v", err)
	}
	if err := s.Suspend(later); err != nil || s.State().Status != StoreStatusSuspended || !s.State().UpdatedAt.Equal(later) {
		t.Fatalf("suspend: %v", err)
	}
	if err := s.Suspend(later); !errors.Is(err, ErrStoreSuspended) {
		t.Errorf("suspend twice: %v", err)
	}
	if !s.Open() {
		t.Error("BR-27: a suspended store still counts")
	}
	if err := s.Resume(later); err != nil || s.State().Status != StoreStatusActive {
		t.Fatalf("resume: %v", err)
	}
	if err := s.Suspend(later); err != nil {
		t.Fatal(err)
	}

	// Closing works from suspended, and needs the exact name.
	if got := badFields(t, s.Close("Trà sữa", later)); !slices.Equal(got, []string{"confirmName"}) || s.State().Status != StoreStatusSuspended {
		t.Errorf("wrong name: %v", got)
	}
	if got := badFields(t, s.Close("trà sữa q1", later)); !slices.Equal(got, []string{"confirmName"}) {
		t.Error("the name check ignores case")
	}
	if err := s.Close("  Trà sữa Q1 ", later); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	if st.Status != StoreStatusClosed || st.ClosedAt == nil || !st.ClosedAt.Equal(later) || s.Open() {
		t.Errorf("after close: %+v", st)
	}
	for name, op := range map[string]func() error{
		"resume":  func() error { return s.Resume(later) },
		"suspend": func() error { return s.Suspend(later) },
		"close":   func() error { return s.Close("Trà sữa Q1", later) },
		"write":   s.CheckWritable,
	} {
		if err := op(); !errors.Is(err, ErrStoreClosed) {
			t.Errorf("BR-05: %s a closed store: %v", name, err)
		}
	}
	if s.State().Status != StoreStatusClosed {
		t.Error("a closed store changed state")
	}

	active := newStore(t, true)
	if err := active.Close("Trà sữa Q1", later); err != nil || active.State().Status != StoreStatusClosed {
		t.Errorf("close from active: %v", err)
	}
	unknown := RestoreStore(StoreState{Info: StoreInfo{Name: "x"}})
	if err := unknown.Close("x", later); !errors.Is(err, ErrStoreClosed) {
		t.Errorf("close of unknown status: %v", err)
	}
	if err := unknown.Suspend(later); !errors.Is(err, ErrStoreClosed) {
		t.Errorf("suspend of unknown status: %v", err)
	}
}

func TestStore_RestoreKeepsEverything(t *testing.T) {
	locked, closed := t0.Add(1), t0.Add(2)
	st := StoreState{ID: uuid.New(), HouseholdID: uuid.New(), BusinessEntityID: uuid.New(), Info: StoreInfo{Name: "A", Color: ColorRed},
		TypeCode: "serial.phone", TypeVersion: 2, CostingMethod: CostingWeightedAverage, CostingLockedAt: &locked,
		AllowNegativeStock: false, StaffDiscountCap: 7, HasTransactions: true, Status: StoreStatusClosed,
		CreatedAt: t0, UpdatedAt: t0, ClosedAt: &closed}
	if restored := RestoreStore(st); !equalState(restored.State(), st) {
		got := restored.State()
		t.Errorf("restore lost data: %+v", got)
	}
}
