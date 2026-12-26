// Package postgres implements the inventory repositories with sqlc.
package postgres

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"familyshop-hub/internal/inventory/app"
	"familyshop-hub/internal/inventory/domain"
)

// Constraint names from db/migrations, turned into the errors use cases
// expect.
var constraintErrors = map[string]error{
	"purchase_receipts_pkey": app.ErrDuplicate,
	"stock_counts_pkey":      app.ErrDuplicate,
	"serial_units_live":      app.ErrSerialTaken, // BR-11
}

func wrap(op string, err error) error {
	var pgErr *pgconn.PgError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("%s: %w", op, app.ErrNotFound)
	case errors.As(err, &pgErr) && constraintErrors[pgErr.ConstraintName] != nil:
		return fmt.Errorf("%s: %w", op, constraintErrors[pgErr.ConstraintName])
	default:
		return fmt.Errorf("%s: %w", op, err)
	}
}

var (
	paymentCode = map[domain.PaymentMethod]string{
		domain.PaymentCash: "CASH", domain.PaymentBankTransfer: "BANK_TRANSFER", domain.PaymentEWallet: "EWALLET",
	}
	serialCode = map[domain.SerialStatus]string{
		domain.SerialInStock: "IN_STOCK", domain.SerialReserved: "RESERVED", domain.SerialSold: "SOLD",
		domain.SerialReturned: "RETURNED",
	}
	movementCode = map[domain.MovementType]string{
		domain.MovementReceipt: "RECEIPT", domain.MovementSale: "SALE", domain.MovementRecipeConsumption: "RECIPE_CONSUMPTION",
		domain.MovementSaleReversal: "SALE_REVERSAL", domain.MovementAdjustment: "ADJUSTMENT",
	}
)

// decode looks a database code up in a code table.
func decode[K comparable](codes map[K]string, code string) (K, error) {
	for k, c := range codes {
		if c == code {
			return k, nil
		}
	}
	var zero K
	return zero, fmt.Errorf("unknown code %q", code)
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
