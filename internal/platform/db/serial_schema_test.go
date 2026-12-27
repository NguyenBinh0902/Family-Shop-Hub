package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"familyshop-hub/db/migrations"
	"familyshop-hub/internal/platform/db/dbtest"
)

// These tests check the schema of migration 0011 (M6) directly, as the
// owner or the application role, whatever the Go code does.

func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

// TestSchema_BR11_SerialUnits: a serial is in a household's stock once at a
// time, normalized, and a unit's columns agree with its status.
func TestSchema_BR11_SerialUnits(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	ctx := context.Background()
	unit := func(serial, status, extra string) string {
		cols, vals := "", ""
		if extra != "" {
			cols, vals = ", sold_order_id, sold_line_no, sold_at", ", "+lit(a.order)+", 1, now()"
			if extra == "warranty" {
				cols, vals = ", warranty_until", ", '2027-01-15'"
			}
		}
		return "INSERT INTO serial_units (id, household_id, store_id, product_id, serial, unit_cost, status, receipt_id, created_at" +
			cols + ") VALUES (gen_random_uuid(), " + lit(a.household) + ", " + lit(a.store) + ", " + lit(a.phone) + ", '" + serial +
			"', 18000000, '" + status + "', " + lit(a.receipt) + ", now()" + vals + ")"
	}
	for name, c := range map[string]struct{ sql, code string }{
		// The seeded unit IMEI0901111111 is held by a deposit.
		"live twice":          {unit("IMEI0901111111", "IN_STOCK", ""), "23505"},
		"spaces":              {unit("35 1234", "IN_STOCK", ""), "23514"},
		"lower case":          {unit("abc123", "IN_STOCK", ""), "23514"},
		"too short":           {unit("AB1", "IN_STOCK", ""), "23514"},
		"sold without line":   {unit("SOLD0001", "SOLD", ""), "23514"},
		"held without one":    {unit("HELD0001", "RESERVED", ""), "23514"},
		"line while in stock": {unit("STOCK0001", "IN_STOCK", "sold"), "23514"},
		"warranty unsold":     {unit("STOCK0002", "IN_STOCK", "warranty"), "23514"},
		"negative cost": {"INSERT INTO serial_units (id, household_id, store_id, product_id, serial, unit_cost, status, receipt_id, created_at) " +
			"VALUES (gen_random_uuid(), " + lit(a.household) + ", " + lit(a.store) + ", " + lit(a.phone) + ", 'COST0001', -1, 'IN_STOCK', " +
			lit(a.receipt) + ", now())", "23514"},
	} {
		if _, err := d.Owner.Exec(ctx, c.sql); pgCode(err) != c.code {
			t.Errorf("%s: err = %v, want %s", name, err, c.code)
		}
	}
	// A serial sold before may be in stock again: a phone coming back (UC-13).
	mustExec(t, d, unit("IMEI0901111111", "SOLD", "sold"))
	mustExec(t, d, unit("BACK0001", "SOLD", "sold"))
	mustExec(t, d, unit("BACK0001", "IN_STOCK", ""))
}

// TestSchema_Q13_SerialChanges: of a unit only where it is may change, along
// the moves of domain/inventory.md; of a deposit only how it ended.
func TestSchema_Q13_SerialChanges(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	runner := newRunner(d)
	ctx := context.Background()
	// asApp runs the statements in one transaction of the application role,
	// rolled back, and returns the first error.
	asApp := func(sqls ...string) error {
		var execErr error
		err := runner.InTx(ctx, a.household, func(ctx context.Context, tx pgx.Tx) error {
			for _, sql := range sqls {
				if _, execErr = tx.Exec(ctx, sql); execErr != nil {
					break
				}
			}
			return errRollback
		})
		if !errors.Is(err, errRollback) {
			t.Fatal(err)
		}
		return execErr
	}
	for name, sql := range map[string]string{
		"unit cost":      "UPDATE serial_units SET unit_cost = 1",
		"serial":         "UPDATE serial_units SET serial = 'OTHER0001'",
		"product":        "UPDATE serial_units SET product_id = product_id",
		"delete unit":    "DELETE FROM serial_units",
		"deposit amount": "UPDATE deposits SET amount = 1",
		"customer":       "UPDATE deposits SET customer_id = customer_id",
		"held unit":      "UPDATE deposits SET serial_unit_id = serial_unit_id",
		"delete deposit": "DELETE FROM deposits",
	} {
		if err := asApp(sql); !isDenied(err) {
			t.Errorf("%s: err = %v, want denied", name, err)
		}
	}

	sell := "UPDATE serial_units SET status = 'SOLD', reserved_deposit_id = NULL, sold_order_id = " + lit(a.order) +
		", sold_line_no = 1, sold_at = now(), warranty_until = '2028-01-15'"
	apply := "UPDATE deposits SET status = 'APPLIED', applied_order_id = " + lit(a.order)
	// UC-20: the sale from the deposit is cancelled.
	unsell := "UPDATE serial_units SET status = 'RESERVED', reserved_deposit_id = " + lit(a.deposit) +
		", sold_order_id = NULL, sold_line_no = NULL, sold_at = NULL, warranty_until = NULL"
	unapply := "UPDATE deposits SET status = 'ACTIVE', applied_order_id = NULL"
	cancel := "UPDATE deposits SET status = 'CANCELLED', cancel_mode = 'REFUND', cancel_reason = 'Khách đổi ý', " +
		"refund_method = 'CASH', cancelled_at = now(), cancelled_by = " + lit(a.user)
	release := "UPDATE serial_units SET status = 'IN_STOCK', reserved_deposit_id = NULL"
	if err := asApp(apply, sell, unsell, unapply, cancel, release); err != nil {
		t.Errorf("sell from the deposit, cancel the sale, cancel the deposit: %v", err)
	}
	for name, c := range map[string]struct {
		sqls []string
		code string
	}{
		"sold twice":           {[]string{apply, sell, "UPDATE serial_units SET sold_line_no = 2"}, "23514"},
		"returned":             {[]string{"UPDATE serial_units SET status = 'RETURNED', reserved_deposit_id = NULL"}, "23514"},
		"held without deposit": {[]string{"UPDATE serial_units SET reserved_deposit_id = NULL"}, "23514"},
		"applied twice":        {[]string{apply, apply}, "23514"},
		// The trigger refuses it, whatever the columns say.
		"cancelled comes back": {[]string{cancel, release, "UPDATE deposits SET status = 'ACTIVE', cancel_mode = NULL, " +
			"cancel_reason = NULL, refund_method = NULL, cancelled_at = NULL, cancelled_by = NULL"}, "23514"},
		"applied is cancelled": {[]string{apply, cancel}, "23514"},
		"applied to nothing":   {[]string{"UPDATE deposits SET status = 'APPLIED'"}, "23514"},
		"cancel without reason": {[]string{"UPDATE deposits SET status = 'CANCELLED', cancel_mode = 'FORFEIT', " +
			"cancelled_at = now(), cancelled_by = " + lit(a.user)}, "23514"},
		"refund without method": {[]string{"UPDATE deposits SET status = 'CANCELLED', cancel_mode = 'REFUND', " +
			"cancel_reason = 'x', cancelled_at = now(), cancelled_by = " + lit(a.user)}, "23514"},
		"kept with a method": {[]string{"UPDATE deposits SET status = 'CANCELLED', cancel_mode = 'FORFEIT', " +
			"cancel_reason = 'x', refund_method = 'CASH', cancelled_at = now(), cancelled_by = " + lit(a.user)}, "23514"},
	} {
		if err := asApp(c.sqls...); pgCode(err) != c.code {
			t.Errorf("%s: err = %v, want %s", name, err, c.code)
		}
	}
}

// TestSchema_M6_LinesPaymentsMovements: a sold unit is one unit, a DEPOSIT
// payment names its deposit (BR-18), a unit moves by one (BR-37).
func TestSchema_M6_LinesPaymentsMovements(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	ctx := context.Background()
	line := func(quantity, serialUnit, serial, warranty string) string {
		return "INSERT INTO sales_order_lines (household_id, store_id, order_id, line_no, product_id, product_name, unit, quantity, " +
			"unit_price, line_total, unit_cost, serial_unit_id, serial, warranty_until) VALUES (" + lit(a.household) + ", " + lit(a.store) +
			", " + lit(a.order) + ", 5, " + lit(a.phone) + ", 'iPhone', 'máy', " + quantity + ", 21000000, 21000000, 18000000, " +
			serialUnit + ", " + serial + ", " + warranty + ")"
	}
	payment := func(method, deposit string) string {
		return "INSERT INTO sales_payments (household_id, store_id, order_id, payment_no, method, amount, deposit_id) VALUES (" +
			lit(a.household) + ", " + lit(a.store) + ", " + lit(a.order) + ", 5, '" + method + "', 2000000, " + deposit + ")"
	}
	movement := func(delta string) string {
		return "INSERT INTO stock_movements (id, household_id, store_id, product_id, type, quantity_delta, unit_cost, ref_type, ref_id, " +
			"occurred_at, created_by, serial_unit_id) VALUES (gen_random_uuid(), " + lit(a.household) + ", " + lit(a.store) + ", " +
			lit(a.phone) + ", 'RECEIPT', " + delta + ", 18000000, 'purchase_receipt', " + lit(a.receipt) + ", now(), " + lit(a.user) +
			", " + lit(a.unit) + ")"
	}
	for name, c := range map[string]struct{ sql, code string }{
		"two units on a line":   {line("2000", lit(a.unit), "'IMEI0901111111'", "NULL"), "23514"},
		"unit without serial":   {line("1000", lit(a.unit), "NULL", "NULL"), "23514"},
		"warranty, no serial":   {line("1000", "NULL", "NULL", "'2028-01-15'"), "23514"},
		"deposit without one":   {payment("DEPOSIT", "NULL"), "23514"},
		"cash with a deposit":   {payment("CASH", lit(a.deposit)), "23514"},
		"unit moves by two":     {movement("2000"), "23514"},
		"unit of another store": {line("1000", "gen_random_uuid()", "'X1234'", "NULL"), "23503"},
	} {
		if _, err := d.Owner.Exec(ctx, c.sql); pgCode(err) != c.code {
			t.Errorf("%s: err = %v, want %s", name, err, c.code)
		}
	}
	mustExec(t, d, line("1000", lit(a.unit), "'IMEI0901111111'", "'2028-01-15'"))
	mustExec(t, d, payment("DEPOSIT", lit(a.deposit)))
	mustExec(t, d, movement("1000"))
}

// TestMigrations_DownWithSerials: rolling back 0011 keeps the sales of
// serial goods, with the serial each line printed, and applying it again
// works on that data. Deposit cash entries lose their document and go.
func TestMigrations_DownWithSerials(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	mustExec(t, d, `INSERT INTO sales_order_lines (household_id, store_id, order_id, line_no, product_id, product_name, unit, quantity,
		unit_price, line_total, unit_cost, serial_unit_id, serial, warranty_until) VALUES ($1, $2, $3, 2, $4, 'iPhone', 'máy', 1000,
		21000000, 21000000, 18000000, $5, 'IMEI0901111111', '2028-01-15')`, a.household, a.store, a.order, a.phone, a.unit)
	mustExec(t, d, `INSERT INTO sales_payments (household_id, store_id, order_id, payment_no, method, amount, deposit_id)
		VALUES ($1, $2, $3, 2, 'DEPOSIT', 2000000, $4)`, a.household, a.store, a.order, a.deposit)
	mustExec(t, d, `INSERT INTO stock_movements (id, household_id, store_id, product_id, type, quantity_delta, unit_cost, ref_type,
		ref_id, occurred_at, created_by, serial_unit_id) VALUES (gen_random_uuid(), $1, $2, $3, 'RECEIPT', 1000, 18000000,
		'purchase_receipt', $4, now(), $5, $6)`, a.household, a.store, a.phone, a.receipt, a.user, a.unit)
	mustExec(t, d, `INSERT INTO cash_entries (id, household_id, store_id, direction, category, amount, method, occurred_on, source,
		ref_type, ref_id, created_by, created_at) VALUES (gen_random_uuid(), $1, $2, 'INCOME', 'DEPOSIT_RECEIVED', 2000000, 'CASH',
		current_date, 'SYSTEM', 'deposit', $3, $4, now())`, a.household, a.store, a.deposit, a.user)
	entries, movements := count(t, d, "cash_entries"), count(t, d, "stock_movements")

	ctx := context.Background()
	sqlDB, err := migrations.OpenDB(d.OwnerURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sqlDB.Close() }()
	p, err := migrations.NewProvider(sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, 10); err != nil {
		t.Fatalf("down: %v", err)
	}
	if n := count(t, d, "sales_order_lines WHERE serial = 'IMEI0901111111' AND serial_unit_id IS NULL"); n != 1 {
		t.Errorf("%d lines keep their serial without the unit, want 1", n)
	}
	if n := count(t, d, "sales_payments WHERE method = 'DEPOSIT'"); n != 1 {
		t.Errorf("DEPOSIT payments = %d, want 1 (sales stay)", n)
	}
	if n := count(t, d, "cash_entries"); n != entries-1 {
		t.Errorf("cash entries = %d, want %d (the deposit's goes)", n, entries-1)
	}
	if n := count(t, d, "stock_movements"); n != movements {
		t.Errorf("movements = %d, want %d", n, movements)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
}
