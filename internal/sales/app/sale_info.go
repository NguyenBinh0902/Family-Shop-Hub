package app

import (
	"context"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// OrderLabel names the order that sold a unit (UC-25).
type OrderLabel struct {
	Number                      string
	CustomerName, CustomerPhone string // "" when sold to no one in particular
}

// DepositHold is the active deposit holding a unit (UC-25).
type DepositHold struct {
	DepositID                   uuid.UUID
	Amount                      kernel.Money
	CustomerName, CustomerPhone string
}

// SaleLabels reads what the warranty lookup shows of sales.
type SaleLabels interface {
	// Labels returns the household's orders among ids, by id.
	Labels(ctx context.Context, householdID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]OrderLabel, error)
	// Holds returns the active deposit holding each of the units, by unit.
	Holds(ctx context.Context, householdID uuid.UUID, unitIDs []uuid.UUID) (map[uuid.UUID]DepositHold, error)
}

// SaleInfo is what inventory's warranty lookup reads of sales, on the
// caller's transaction (ADR-0004). The caller has checked who may look.
type SaleInfo struct{ labels SaleLabels }

// NewSaleInfo returns a SaleInfo on the repositories of one transaction.
func NewSaleInfo(labels SaleLabels) SaleInfo { return SaleInfo{labels} }

// Orders returns the household's orders among ids, by id.
func (s SaleInfo) Orders(ctx context.Context, householdID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]OrderLabel, error) {
	if len(ids) == 0 {
		return map[uuid.UUID]OrderLabel{}, nil
	}
	return s.labels.Labels(ctx, householdID, ids)
}

// Holds returns the active deposit holding each of the units, by unit.
func (s SaleInfo) Holds(ctx context.Context, householdID uuid.UUID, unitIDs []uuid.UUID) (map[uuid.UUID]DepositHold, error) {
	if len(unitIDs) == 0 {
		return map[uuid.UUID]DepositHold{}, nil
	}
	return s.labels.Holds(ctx, householdID, unitIDs)
}
