package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/sales/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/sales/app"
)

// Labels implements app.SaleLabels.
type Labels struct{ q *sqlcgen.Queries }

// NewLabels returns the sale labels running on tx.
func NewLabels(tx pgx.Tx) Labels { return Labels{sqlcgen.New(tx)} }

// Labels implements app.SaleLabels.
func (r Labels) Labels(ctx context.Context, householdID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]app.OrderLabel, error) {
	rows, err := r.q.ListOrderLabels(ctx, sqlcgen.ListOrderLabelsParams{HouseholdID: householdID, Ids: ids})
	if err != nil {
		return nil, wrap("list order labels", err)
	}
	out := make(map[uuid.UUID]app.OrderLabel, len(rows))
	for _, row := range rows {
		out[row.ID] = app.OrderLabel{Number: row.Number, CustomerName: value(row.CustomerName), CustomerPhone: value(row.CustomerPhone)}
	}
	return out, nil
}

// Holds implements app.SaleLabels.
func (r Labels) Holds(ctx context.Context, householdID uuid.UUID, unitIDs []uuid.UUID) (map[uuid.UUID]app.DepositHold, error) {
	rows, err := r.q.ListDepositsByUnit(ctx, sqlcgen.ListDepositsByUnitParams{HouseholdID: householdID, UnitIds: unitIDs})
	if err != nil {
		return nil, wrap("list deposits by unit", err)
	}
	out := make(map[uuid.UUID]app.DepositHold, len(rows))
	for _, row := range rows {
		out[row.SerialUnitID] = app.DepositHold{DepositID: row.ID, Amount: kernel.Money(row.Amount), CustomerName: row.CustomerName,
			CustomerPhone: value(row.CustomerPhone)}
	}
	return out, nil
}
