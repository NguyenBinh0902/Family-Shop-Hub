// Package catalog implements setup's CatalogSeeder port with the catalog
// context's app layer, on the caller's transaction (ADR-0004).
package catalog

import (
	"context"

	"github.com/google/uuid"

	catalogapp "familyshop-hub/internal/catalog/app"
)

// Seeder adapts catalog's Seeder.
type Seeder struct{ catalog catalogapp.Seeder }

// New returns a Seeder.
func New(catalog catalogapp.Seeder) Seeder { return Seeder{catalog} }

// SeedCategories implements app.CatalogSeeder.
func (s Seeder) SeedCategories(ctx context.Context, householdID, storeID uuid.UUID, names []string) error {
	return s.catalog.SeedCategories(ctx, householdID, storeID, names)
}
