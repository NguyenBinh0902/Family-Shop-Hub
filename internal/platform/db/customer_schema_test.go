package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/db/dbtest"
)

// The schema's share of M5's rules (M5 plan Q13): what it refuses whatever
// the Go code does.

func TestSchema_BR20_CustomerChecks(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	b := seedHousehold(t, d, "0902222222")
	insert := func(f tenantFixture, name, phone string) string {
		return "INSERT INTO customers (id, household_id, name, phone, created_in_store_id, created_by, created_at, updated_at) " +
			"VALUES (gen_random_uuid(), " + lit(f.household) + ", " + name + ", " + phone + ", " + lit(f.store) + ", " +
			lit(f.user) + ", now(), now())"
	}
	// Another household may hold the same phone (BR-01, BR-20).
	mustExec(t, d, insert(b, "'Chị Lan'", "'0901111111'"))
	mustExec(t, d, insert(a, "'Anh Ba'", "NULL"))
	mustExec(t, d, insert(a, "'Anh Tư'", "NULL"))
	rejects(t, d, map[string]string{
		"BR-20 phone taken in the household": insert(a, "'Lan 2'", "'0901111111'"),
		"phone not normalized":               insert(a, "'x'", "'0912 345 678'"),
		"empty name":                         insert(a, "''", "NULL"),
		"store of another household": "INSERT INTO customers (id, household_id, name, created_in_store_id, created_by, created_at, updated_at) " +
			"VALUES (gen_random_uuid(), " + lit(a.household) + ", 'x', " + lit(b.store) + ", " + lit(a.user) + ", now(), now())",
		"order names a customer of another household": orderSQL(a, map[string]string{"number": "'261201-011'",
			"customer_id": lit(b.customer), "customer_name": "'Chị Lan'"}),
		"order without the customer's name": orderSQL(a, map[string]string{"number": "'261201-011'",
			"customer_id": lit(a.customer)}),
		"customer's name without a customer": orderSQL(a, map[string]string{"number": "'261201-011'",
			"customer_name": "'Chị Lan'"}),
	})
}

// TestSchema_Q13_DebtChanges: the application may only lower an open debt,
// close it as paid at zero or void it untouched, and never changes a
// collection.
func TestSchema_Q13_DebtChanges(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	runner := newRunner(d)
	ctx := context.Background()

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
	code := func(err error) string {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			return pgErr.Code
		}
		return ""
	}
	// The seeded debt: 30000, 20000 left, OPEN.
	for name, sql := range map[string]string{
		"original amount":   "UPDATE receivables SET original_amount = 1",
		"customer":          "UPDATE receivables SET customer_id = customer_id",
		"collection amount": "UPDATE debt_collections SET amount = 1",
		"allocation":        "UPDATE debt_collection_allocations SET amount = 1",
		"delete debt":       "DELETE FROM receivables",
		"delete collection": "DELETE FROM debt_collections",
		"delete customer":   "DELETE FROM customers",
	} {
		if err := asApp(sql); !isDenied(err) {
			t.Errorf("%s: err = %v, want denied", name, err)
		}
	}
	for name, c := range map[string]struct{ sql, code string }{
		"debt grows":          {"UPDATE receivables SET remaining_amount = 25000", "23514"},
		"paid with a balance": {"UPDATE receivables SET status = 'PAID', closed_at = now()", "23514"},
		"voided once collected": {
			"UPDATE receivables SET status = 'VOIDED', closed_at = now()", "23514"},
		"closed without a time": {"UPDATE receivables SET remaining_amount = 0, status = 'PAID'", "23514"},
		"over the original":     {"UPDATE receivables SET remaining_amount = -1", "23514"},
	} {
		if err := asApp(c.sql); code(err) != c.code {
			t.Errorf("%s: err = %v, want %s", name, err, c.code)
		}
	}
	if err := asApp("UPDATE receivables SET remaining_amount = 5000"); err != nil {
		t.Errorf("collecting part of a debt: %v", err)
	}
	mustExec(t, d, "UPDATE receivables SET remaining_amount = 0, status = 'PAID', closed_at = now() WHERE id = $1", a.receivable)
	for name, sql := range map[string]string{
		"reopen":          "UPDATE receivables SET status = 'OPEN', closed_at = NULL",
		"void once paid":  "UPDATE receivables SET status = 'VOIDED', remaining_amount = original_amount",
		"paid, untouched": "UPDATE receivables SET closed_at = now()",
	} {
		if err := asApp(sql); code(err) != "23514" {
			t.Errorf("%s: err = %v, want the trigger's check_violation", name, err)
		}
	}

	// A debt nothing was collected on may be voided.
	order, debt := kernel.NewID(), kernel.NewID()
	seedOrder(t, d, a, order, "000102-001", "2000-01-02 03:00:00+00")
	mustExec(t, d, `INSERT INTO receivables (id, household_id, store_id, customer_id, order_id, order_number, original_amount,
		remaining_amount, status, created_at) VALUES ($1, $2, $3, $4, $5, '000102-001', 30000, 30000, 'OPEN', now())`,
		debt, a.household, a.store, a.customer, order)
	if err := asApp("UPDATE receivables SET status = 'VOIDED', closed_at = now() WHERE id = $1", debt); err != nil {
		t.Errorf("voiding an untouched debt: %v", err)
	}
	rejects(t, d, map[string]string{
		"two debts for one order": `INSERT INTO receivables (id, household_id, store_id, customer_id, order_id, order_number,
			original_amount, remaining_amount, status, created_at) VALUES (gen_random_uuid(), ` + lit(a.household) + `, ` +
			lit(a.store) + `, ` + lit(a.customer) + `, ` + lit(order) + `, 'x', 1, 1, 'OPEN', now())`,
		"zero collection": `INSERT INTO debt_collections (id, household_id, store_id, customer_id, amount, method, debt_after,
			request_hash, created_by, created_at) VALUES (gen_random_uuid(), ` + lit(a.household) + `, ` + lit(a.store) + `, ` +
			lit(a.customer) + `, 0, 'CASH', 0, sha256('z'), ` + lit(a.user) + `, now())`,
		"debt collected as debt": `INSERT INTO debt_collections (id, household_id, store_id, customer_id, amount, method, debt_after,
			request_hash, created_by, created_at) VALUES (gen_random_uuid(), ` + lit(a.household) + `, ` + lit(a.store) + `, ` +
			lit(a.customer) + `, 1, 'DEBT', 0, sha256('z'), ` + lit(a.user) + `, now())`,
		"manual entry without a hash": `INSERT INTO cash_entries (id, household_id, store_id, direction, category, amount, method,
			occurred_on, source, created_by, created_at) VALUES (gen_random_uuid(), ` + lit(a.household) + `, ` + lit(a.store) +
			`, 'EXPENSE', 'RENT', 1, 'CASH', current_date, 'MANUAL', ` + lit(a.user) + `, now())`,
	})
}
