package app

import (
	"cmp"
	"context"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/kernel"
)

// CategoryCreator is the part of CategoryRepository seeding needs.
type CategoryCreator interface {
	Create(ctx context.Context, c Category) error
}

// OptionGroupCreator is the part of OptionGroupRepository seeding needs.
type OptionGroupCreator interface {
	Create(ctx context.Context, g domain.OptionGroup) error
	MarkSeeded(ctx context.Context, householdID, storeID uuid.UUID, at time.Time) (bool, error)
}

// Seeder loads sample data inside the caller's transaction.
type Seeder struct {
	categories CategoryCreator
	options    OptionGroupCreator
	clock      kernel.Clock
}

// NewSeeder returns a Seeder over repositories of the caller's transaction.
func NewSeeder(categories CategoryCreator, options OptionGroupCreator, clock kernel.Clock) Seeder {
	return Seeder{categories: categories, options: options, clock: clock}
}

// SeedCategories creates the categories in the given order (UC-06). Names
// come from validated store type files.
func (s Seeder) SeedCategories(ctx context.Context, householdID, storeID uuid.UUID, names []string) error {
	now := s.clock.Now()
	for i, name := range names {
		err := s.categories.Create(ctx, Category{
			ID: kernel.NewID(), HouseholdID: householdID, StoreID: storeID, Name: name, SortOrder: i, CreatedAt: now,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// OptionGroupSeed is a sample option group of a store type, such as Size.
type OptionGroupSeed struct {
	Name      string
	Multi     bool
	Required  bool
	MaxSelect int // MULTI only; 0 allows every option
	Options   []OptionSeed
}

// OptionSeed is a sample option, such as L at 6.000 more.
type OptionSeed struct {
	Name       string
	PriceDelta int64
}

// SeedOptionGroups creates the sample option groups of a store once (M7 plan
// Q13): a store seeded before, even one whose groups were all deleted since,
// gets nothing. It reports whether it seeded.
func (s Seeder) SeedOptionGroups(ctx context.Context, householdID, storeID uuid.UUID, groups []OptionGroupSeed) (bool, error) {
	now := s.clock.Now()
	first, err := s.options.MarkSeeded(ctx, householdID, storeID, now)
	if err != nil || !first {
		return false, err
	}
	for i, seed := range groups {
		in := domain.OptionGroupInput{Name: seed.Name, Selection: domain.SelectionSingle, Required: seed.Required}
		if seed.Multi {
			in.Selection = domain.SelectionMulti
			limit := cmp.Or(seed.MaxSelect, len(seed.Options)) // the first non-zero
			in.MaxSelect = &limit
		}
		for _, o := range seed.Options {
			in.Options = append(in.Options, domain.OptionInput{Name: o.Name, PriceDelta: o.PriceDelta})
		}
		g, err := domain.NewOptionGroup(householdID, storeID, i, in, nil, now)
		if err != nil {
			return false, err // the store type file is checked at startup
		}
		if err := s.options.Create(ctx, g); err != nil {
			return false, err
		}
	}
	return true, nil
}
