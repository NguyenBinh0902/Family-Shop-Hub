package app

import (
	"context"
	"fmt"

	"familyshop-hub/internal/setup/domain"
)

// SeedOptionGroups gives the stores created before option groups existed
// the sample groups of their store type, once (M7 plan Q13). The API runs
// it at startup. Each store is seeded in its household's own transaction,
// so one failing leaves the others seeded; it returns how many were.
func (s *Service) SeedOptionGroups(ctx context.Context) (int, error) {
	var stores []StoreTypeRef
	err := s.tx.InSystemTx(ctx, func(ctx context.Context, r Repos) error {
		var err error
		stores, err = r.Stores.AwaitingOptionSeeds(ctx)
		return err
	})
	if err != nil {
		return 0, err
	}
	seeded := 0
	for _, st := range stores {
		// A store keeps the version of its type it was created with
		// (ADR-0002): its sample groups are that version's.
		t, ok := s.types.Get(st.TypeCode, st.TypeVersion)
		if !ok || !t.Capabilities.Has(domain.FnbOptions) {
			continue
		}
		var done bool
		err := s.tx.InTx(ctx, st.HouseholdID, func(ctx context.Context, r Repos) error {
			var err error
			done, err = r.Catalog.SeedOptionGroups(ctx, st.HouseholdID, st.StoreID, t.Seed.OptionGroups)
			return err
		})
		if err != nil {
			return seeded, fmt.Errorf("seed option groups of store %s: %w", st.StoreID, err)
		}
		if done {
			seeded++
		}
	}
	return seeded, nil
}
