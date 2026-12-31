// Package catalog implements setup's CatalogSeeder port with the catalog
// context's app layer, on the caller's transaction (ADR-0004).
package catalog

import (
	"context"

	"github.com/google/uuid"

	catalogapp "familyshop-hub/internal/catalog/app"
	"familyshop-hub/internal/setup/domain"
)

// Seeder adapts catalog's Seeder.
type Seeder struct{ catalog catalogapp.Seeder }

// New returns a Seeder.
func New(catalog catalogapp.Seeder) Seeder { return Seeder{catalog} }

// SeedCategories implements app.CatalogSeeder.
func (s Seeder) SeedCategories(ctx context.Context, householdID, storeID uuid.UUID, names []string) error {
	return s.catalog.SeedCategories(ctx, householdID, storeID, names)
}

// SeedOptionGroups implements app.CatalogSeeder: setup's seeds, read from
// checked store type files, become catalog's.
func (s Seeder) SeedOptionGroups(ctx context.Context, householdID, storeID uuid.UUID, groups []domain.OptionGroupSeed) (bool, error) {
	seeds := make([]catalogapp.OptionGroupSeed, 0, len(groups))
	for _, g := range groups {
		seed := catalogapp.OptionGroupSeed{Name: g.Name, Multi: g.Selection == "MULTI", Required: g.Required, MaxSelect: g.MaxSelect}
		for _, o := range g.Options {
			seed.Options = append(seed.Options, catalogapp.OptionSeed{Name: o.Name, PriceDelta: int64(o.PriceDelta)})
		}
		seeds = append(seeds, seed)
	}
	return s.catalog.SeedOptionGroups(ctx, householdID, storeID, seeds)
}
