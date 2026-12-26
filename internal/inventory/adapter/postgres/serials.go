package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/inventory/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/inventory/app"
	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
)

// Serials implements app.SerialRepository.
type Serials struct{ q *sqlcgen.Queries }

// NewSerials returns the serial units repository running on tx.
func NewSerials(tx pgx.Tx) Serials { return Serials{sqlcgen.New(tx)} }

// Insert implements app.SerialRepository. The units come from one receipt.
func (r Serials) Insert(ctx context.Context, units []domain.SerialUnit) error {
	if len(units) == 0 {
		return nil
	}
	first := units[0].State()
	p := sqlcgen.InsertSerialUnitsParams{HouseholdID: first.HouseholdID, StoreID: first.StoreID, ReceiptID: first.ReceiptID,
		CreatedAt: first.CreatedAt}
	for _, u := range units {
		s := u.State()
		p.Ids = append(p.Ids, s.ID)
		p.ProductIds = append(p.ProductIds, s.ProductID)
		p.Serials = append(p.Serials, s.Serial.String())
		p.UnitCosts = append(p.UnitCosts, int64(s.UnitCost))
	}
	return wrap("insert serial units", r.q.InsertSerialUnits(ctx, p))
}

// Find implements app.SerialRepository.
func (r Serials) Find(ctx context.Context, householdID uuid.UUID, serials []kernel.Serial) ([]app.SerialMatch, error) {
	values := make([]string, len(serials))
	for i, s := range serials {
		values[i] = s.String()
	}
	rows, err := r.q.FindSerials(ctx, sqlcgen.FindSerialsParams{HouseholdID: householdID, Serials: values})
	if err != nil {
		return nil, wrap("find serials", err)
	}
	out := make([]app.SerialMatch, 0, len(rows))
	for _, row := range rows {
		status, err := decode(serialCode, row.Status)
		if err != nil {
			return nil, err
		}
		out = append(out, app.SerialMatch{Serial: kernel.Serial(row.Serial), Status: status, StoreID: row.StoreID})
	}
	return out, nil
}
