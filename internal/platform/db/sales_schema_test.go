package db_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/db/dbtest"
)

// The schema is the last line of defence for M4's rules: what it refuses
// whatever the Go code does.

// orderSQL is an INSERT of a valid completed order of household f, with some
// columns replaced by the SQL expressions in set.
func orderSQL(f tenantFixture, set map[string]string) string {
	cols := []string{"id", "household_id", "store_id", "number", "business_date", "status", "subtotal", "discount_type",
		"discount_value", "discount_amount", "total", "request_hash", "created_by", "created_at", "completed_by",
		"completed_at", "cancelled_at", "customer_id", "customer_name", "customer_phone"}
	vals := map[string]string{
		"id": "gen_random_uuid()", "household_id": lit(f.household), "store_id": lit(f.store),
		"number": "'261201-009'", "business_date": "'2026-12-01'", "status": "'COMPLETED'",
		"subtotal": "100000", "discount_type": "'PERCENT'", "discount_value": "15", "discount_amount": "15000",
		"total": "85000", "request_hash": "sha256('x')", "created_by": lit(f.user),
		"created_at": "'2026-12-01 16:30+00'", "completed_by": lit(f.user), "completed_at": "'2026-12-01 16:30+00'",
		"cancelled_at": "NULL", "customer_id": "NULL", "customer_name": "NULL", "customer_phone": "NULL",
	}
	for k, v := range set {
		vals[k] = v
	}
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = vals[c]
	}
	return "INSERT INTO sales_orders (" + strings.Join(cols, ", ") + ") VALUES (" + strings.Join(out, ", ") + ")"
}

func TestSchema_SalesOrderChecks(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	// The template itself is valid: 23:30 on 01/12 in Vietnam (BR-25).
	mustExec(t, d, orderSQL(a, nil))
	rejects(t, d, map[string]string{
		"total is not subtotal less discount": orderSQL(a, map[string]string{"number": "'261201-010'", "total": "90000"}),
		"discount over the subtotal": orderSQL(a, map[string]string{"number": "'261201-010'", "discount_type": "'AMOUNT'",
			"discount_value": "120000", "discount_amount": "120000", "total": "-20000"}),
		"over 100 percent": orderSQL(a, map[string]string{"number": "'261201-010'", "discount_value": "101"}),
		"no discount with a value": orderSQL(a, map[string]string{"number": "'261201-010'", "discount_type": "'NONE'",
			"discount_value": "15", "discount_amount": "0", "total": "100000"}),
		"badly formed number":         orderSQL(a, map[string]string{"number": "'2612-1'"}),
		"number of another day":       orderSQL(a, map[string]string{"number": "'261202-001'"}),
		"duplicate number in a store": orderSQL(a, nil),
		// 17:30 UTC is already 02/12 in Vietnam.
		"BR-25 business day in UTC": orderSQL(a, map[string]string{"number": "'261201-010'",
			"completed_at": "'2026-12-01 17:30+00'"}),
		"completed without a time": orderSQL(a, map[string]string{"number": "'261201-010'", "completed_at": "NULL",
			"completed_by": "NULL"}),
		"cancelled without a reversal": orderSQL(a, map[string]string{"number": "'261201-010'", "status": "'CANCELLED'",
			"cancelled_at": "now()"}),
		"bad request hash": orderSQL(a, map[string]string{"number": "'261201-010'", "request_hash": "'\\x00'::bytea"}),
	})

	line := func(set string) string {
		return `INSERT INTO sales_order_lines (household_id, store_id, order_id, line_no, product_id, product_name, unit, quantity,
			unit_price, line_total, unit_cost, cost_missing, options) VALUES (` + lit(a.household) + `, ` + lit(a.store) + `, ` +
			lit(a.order) + `, ` + set + `)`
	}
	pay := func(set string) string {
		return `INSERT INTO sales_payments (household_id, store_id, order_id, payment_no, method, account_id, amount, tendered)
			VALUES (` + lit(a.household) + `, ` + lit(a.store) + `, ` + lit(a.order) + `, ` + set + `)`
	}
	p := lit(a.product)
	rejects(t, d, map[string]string{
		"BR-28 missing cost with a cost": line("2, " + p + ", 'x', 'ly', 1000, 1, 1, 5, true, '[]'"),
		"zero quantity":                  line("2, " + p + ", 'x', 'ly', 0, 1, 0, 0, false, '[]'"),
		"options that are an object":     line("2, " + p + ", 'x', 'ly', 1000, 1, 1, 0, false, '{}'"),
		"product of another store":       line("2, gen_random_uuid(), 'x', 'ly', 1000, 1, 1, 0, false, '[]'"),
		"cash short of the amount":       pay("2, 'CASH', NULL, 30000, 20000"),
		"tendered by transfer":           pay("2, 'BANK_TRANSFER', NULL, 30000, 50000"),
		"account on cash":                pay("2, 'CASH', gen_random_uuid(), 30000, NULL"),
		"zero payment":                   pay("2, 'CASH', NULL, 0, NULL"),
		"unknown method":                 pay("2, 'VOUCHER', NULL, 1, NULL"),
		"duplicate payment number":       pay("1, 'EWALLET', NULL, 1, NULL"),
	})
	mustExec(t, d, line("2, "+p+", 'x', 'ly', 500, 0, 0, 0, true, '[]'"))
	mustExec(t, d, pay("2, 'DEBT', NULL, 1, NULL"))
}

// TestSchema_BR15_OrderChanges: the application may not change an order,
// its lines, payments or reversal; it may only cancel a completed order,
// once.
func TestSchema_BR15_OrderChanges(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	runner := newRunner(d)
	ctx := context.Background()
	order := kernel.NewID()
	seedOrder(t, d, a, order, "000101-002", "2000-01-01 04:00:00+00")
	reversal := kernel.NewID()
	mustExec(t, d, `INSERT INTO sales_reversals (id, household_id, store_id, order_id, reason, total, created_by, created_at)
		VALUES ($1, $2, $3, $4, 'Nhầm món', 30000, $5, now())`, reversal, a.household, a.store, order, a.user)

	// asApp runs sql as household A's application role and rolls back.
	asApp := func(sql string, args ...any) error {
		var execErr error
		err := runner.InTx(ctx, a.household, func(ctx context.Context, tx pgx.Tx) error {
			_, execErr = tx.Exec(ctx, sql, args...)
			return errRollback
		})
		if !errors.Is(err, errRollback) {
			t.Fatal(err)
		}
		return execErr
	}
	for name, sql := range map[string]string{
		"total":         "UPDATE sales_orders SET total = 0",
		"number":        "UPDATE sales_orders SET number = number",
		"line price":    "UPDATE sales_order_lines SET unit_price = 0",
		"payment":       "UPDATE sales_payments SET amount = amount",
		"reversal":      "UPDATE sales_reversals SET reason = 'x'",
		"reversal line": "UPDATE sales_reversal_lines SET amount = 0",
		"delete order":  "DELETE FROM sales_orders",
	} {
		if err := asApp(sql); !isDenied(err) {
			t.Errorf("%s: err = %v, want denied", name, err)
		}
	}

	cancel := "UPDATE sales_orders SET status = 'CANCELLED', cancelled_at = now(), reversal_id = $1 WHERE id = $2"
	if err := asApp(cancel, reversal, order); err != nil {
		t.Fatalf("cancelling a completed order: %v", err)
	}
	mustExec(t, d, cancel, reversal, order)
	for name, sql := range map[string]string{
		"cancel twice":  cancel,
		"back to sale":  "UPDATE sales_orders SET status = 'COMPLETED', cancelled_at = NULL, reversal_id = NULL WHERE id = $2 AND $1::uuid IS NOT NULL",
		"move reversal": "UPDATE sales_orders SET reversal_id = $1 WHERE id = $2",
	} {
		err := asApp(sql, reversal, order)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
			t.Errorf("%s: err = %v, want the trigger's check_violation", name, err)
		}
	}
}

// TestSchema_Q11_OrderNumbers: numbers count from 1 per store and business
// day, and a rolled back order gives its number back.
func TestSchema_Q11_OrderNumbers(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	b := seedHousehold(t, d, "0902222222")
	runner := newRunner(d)
	ctx := context.Background()
	next := func(f tenantFixture, day string, commit bool) int {
		t.Helper()
		var n int
		err := runner.InTx(ctx, f.household, func(ctx context.Context, tx pgx.Tx) error {
			err := tx.QueryRow(ctx, `INSERT INTO sales_order_counters (household_id, store_id, business_date, last_no)
				VALUES ($1, $2, $3, 1) ON CONFLICT (store_id, business_date)
				DO UPDATE SET last_no = sales_order_counters.last_no + 1 RETURNING last_no`, f.household, f.store, day).Scan(&n)
			if err == nil && !commit {
				return errRollback
			}
			return err
		})
		if err != nil && !errors.Is(err, errRollback) {
			t.Fatal(err)
		}
		return n
	}
	got := []int{
		next(a, "2026-12-01", true), next(a, "2026-12-01", true),
		next(a, "2026-12-01", false), next(a, "2026-12-01", true),
		next(a, "2026-12-02", true), next(b, "2026-12-01", true),
	}
	if want := []int{1, 2, 3, 3, 1, 1}; !slices.Equal(got, want) {
		t.Errorf("numbers = %v, want %v", got, want)
	}
}
