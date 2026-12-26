package domain

import (
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// MovementType is why stock changed (domain/inventory.md). The zero value
// is invalid.
type MovementType int

// Movement types; the database checks the sign each one must have.
const (
	MovementUnknown           MovementType = iota
	MovementReceipt                        // + purchase receipt (UC-12)
	MovementSale                           // − sale of a QUANTITY product (M4)
	MovementRecipeConsumption              // − ingredients of a recipe (M7)
	MovementSaleReversal                   // + cancelled sale (M4)
	MovementAdjustment                     // ± stock count (UC-14)
)

// Reference types: the document a movement comes from.
const (
	RefPurchaseReceipt = "purchase_receipt"
	RefStockCount      = "stock_count"
	RefSalesOrder      = "sales_order"    // SALE movements (M4)
	RefSalesReversal   = "sales_reversal" // SALE_REVERSAL movements (M4, BR-15)
)

// Movement is one append-only change of stock (BR-37). Every change of
// on_hand has exactly one, so on_hand always equals the sum of deltas.
type Movement struct {
	ID            uuid.UUID
	ProductID     uuid.UUID
	Type          MovementType
	QuantityDelta kernel.Quantity
	UnitCost      kernel.Money
	RefType       string
	RefID         uuid.UUID
	OccurredAt    time.Time
	CreatedBy     uuid.UUID
	// SerialUnitID is the unit received, sold or put back: such a movement
	// is ±1 at the unit's cost (M6 plan Q8).
	SerialUnitID *uuid.UUID
}
