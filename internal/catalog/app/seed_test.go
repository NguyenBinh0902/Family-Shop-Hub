package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/catalog/app"
	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/kernel"
)

type fakeOptions struct {
	seeded  map[uuid.UUID]bool
	created []domain.OptionGroup
}

func (f *fakeOptions) Create(_ context.Context, g domain.OptionGroup) error {
	f.created = append(f.created, g)
	return nil
}

func (f *fakeOptions) MarkSeeded(_ context.Context, _, storeID uuid.UUID, _ time.Time) (bool, error) {
	first := !f.seeded[storeID]
	f.seeded[storeID] = true
	return first, nil
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

// TestSeedOptionGroups_Q13: a store gets its sample groups once, even when
// two seedings race for it; MULTI without a limit allows every option.
func TestSeedOptionGroups_Q13(t *testing.T) {
	opts := &fakeOptions{seeded: map[uuid.UUID]bool{}}
	s := app.NewSeeder(nil, opts, fixedClock{time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)})
	household, store := kernel.NewID(), kernel.NewID()
	seeds := []app.OptionGroupSeed{
		{Name: "Size", Required: true, Options: []app.OptionSeed{{Name: "M"}, {Name: "L", PriceDelta: 6000}}},
		{Name: "Yêu cầu thêm", Multi: true, Options: []app.OptionSeed{{Name: "Không hành"}, {Name: "Ít cay"}}},
	}
	for i, want := range []bool{true, false} {
		done, err := s.SeedOptionGroups(context.Background(), household, store, seeds)
		if err != nil || done != want {
			t.Errorf("seeding %d: %v, %v", i, done, err)
		}
	}
	if len(opts.created) != 2 {
		t.Fatalf("created %d groups", len(opts.created))
	}
	size, extra := opts.created[0], opts.created[1]
	if size.Selection != domain.SelectionSingle || size.MaxSelect != nil || size.Options[1].PriceDelta != 6000 || size.SortOrder != 0 ||
		extra.Selection != domain.SelectionMulti || *extra.MaxSelect != 2 || extra.SortOrder != 1 || extra.StoreID != store {
		t.Errorf("groups = %+v", opts.created)
	}
}
