// Package app holds the catalog use cases. M2 only seeds the sample
// categories of a new store; products come with M3.
package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// Category is a product category of a store.
type Category struct {
	ID          uuid.UUID
	HouseholdID uuid.UUID
	StoreID     uuid.UUID
	Name        string
	SortOrder   int
	CreatedAt   time.Time
}

// CategoryRepository stores categories.
type CategoryRepository interface {
	Create(ctx context.Context, c Category) error
}

// Seeder loads sample categories inside the caller's transaction.
type Seeder struct {
	categories CategoryRepository
	clock      kernel.Clock
}

// NewSeeder returns a Seeder over a repository of the caller's transaction.
func NewSeeder(categories CategoryRepository, clock kernel.Clock) Seeder {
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
