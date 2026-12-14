package app

import (
	"context"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// CategoryCreator is the part of CategoryRepository seeding needs.
type CategoryCreator interface {
	Create(ctx context.Context, c Category) error
}

// Seeder loads sample categories inside the caller's transaction.
type Seeder struct {
	categories CategoryCreator
	clock      kernel.Clock
}

// NewSeeder returns a Seeder over a repository of the caller's transaction.
func NewSeeder(categories CategoryCreator, clock kernel.Clock) Seeder {
	return Seeder{categories: categories, clock: clock}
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
