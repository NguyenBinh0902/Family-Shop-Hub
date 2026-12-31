// Package postgres implements the sales repositories with sqlc.
package postgres

import (
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/sales/app"
	"familyshop-hub/internal/sales/domain"
)

// Constraint names from db/migrations, turned into the errors use cases
// expect.
var constraintErrors = map[string]error{
	"sales_orders_pkey": app.ErrDuplicate,
	"deposits_pkey":     app.ErrDuplicate,
	// UC-17: a resend of the same open order, or another one opened on the
	// table at the same time.
	"open_orders_pkey":          app.ErrDuplicate,
	"open_orders_table":         app.ErrDuplicate,
	"dining_tables_active_name": domain.ErrTableNameTaken,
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
	statusCode = map[domain.Status]string{
		domain.StatusOpen: "OPEN", domain.StatusCompleted: "COMPLETED", domain.StatusCancelled: "CANCELLED",
	}
	discountCode = map[domain.DiscountType]string{
		domain.DiscountNone: "NONE", domain.DiscountAmount: "AMOUNT", domain.DiscountPercent: "PERCENT",
	}
	paymentCode = map[domain.PaymentMethod]string{
		domain.PaymentCash: "CASH", domain.PaymentBankTransfer: "BANK_TRANSFER", domain.PaymentEWallet: "EWALLET",
		domain.PaymentDebt: "DEBT", domain.PaymentDeposit: "DEPOSIT",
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

// pgDate is how pgx passes a date column: midnight UTC of the day.
func pgDate(d kernel.Date) time.Time { return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC) }

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
