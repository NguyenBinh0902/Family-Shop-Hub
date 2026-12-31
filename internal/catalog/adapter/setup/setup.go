// Package setup implements the catalog's StoreInfo port with the setup
// context's app layer, on the caller's transaction (ADR-0004).
package setup

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"familyshop-hub/internal/catalog/app"
	"familyshop-hub/internal/catalog/domain"
	setupapp "familyshop-hub/internal/setup/app"
	setupdomain "familyshop-hub/internal/setup/domain"
)

// Stores adapts setup's StoreInfo.
type Stores struct{ setup setupapp.StoreInfo }

// New returns a Stores.
func New(setup setupapp.StoreInfo) Stores { return Stores{setup} }

// Store implements app.StoreInfo: it translates setup's capabilities and
// attribute definitions into the catalog's own types.
func (s Stores) Store(ctx context.Context, householdID, storeID uuid.UUID) (app.Store, error) {
	snap, err := s.setup.Snapshot(ctx, householdID, storeID)
	if errors.Is(err, setupapp.ErrNotFound) {
		return app.Store{}, fmt.Errorf("store %s: %w", storeID, app.ErrNotFound)
	}
	if err != nil {
		return app.Store{}, err
	}
	rules := domain.StoreRules{
		QuantityStock: snap.Capabilities.Has(setupdomain.InvQuantity),
		SerialStock:   snap.Capabilities.Has(setupdomain.InvSerial),
		Warranty:      snap.Capabilities.Has(setupdomain.SerialWarranty),
		OptionGroups:  snap.Capabilities.Has(setupdomain.FnbOptions),
		Recipes:       snap.Capabilities.Has(setupdomain.FnbRecipe),
	}
	for _, d := range snap.ProductAttributes {
		rules.Attributes = append(rules.Attributes, domain.AttributeDef{
			Key: d.Key, Label: d.Label, Type: domain.AttributeType(d.Type), Required: d.Required,
			Options: d.Options, Deprecated: d.Deprecated,
		})
	}
	return app.Store{Rules: rules, ReadOnly: snap.CheckWritable()}, nil
}
