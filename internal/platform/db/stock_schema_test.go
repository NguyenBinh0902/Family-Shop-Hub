package db_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/db/dbtest"
)

// The schema is the last line of defence for M3's rules: these tests show
// what it refuses whatever the Go code does.

// rejects runs each statement as the owner and fails unless the database
// refuses it for breaking a constraint (SQLSTATE class 23). Any other error,
// such as a typo in the statement, would hide a missing constraint.
func rejects(t *testing.T, d *dbtest.DB, cases map[string]string, args ...any) {
	t.Helper()
	for name, sql := range cases {
		_, err := d.Owner.Exec(context.Background(), sql, args...)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || !strings.HasPrefix(pgErr.Code, "23") {
			t.Errorf("%s: err = %v, want a constraint violation", name, err)
		}
	}
}

// lit quotes an id for use inside a statement, for cases that do not share
// the same parameters.
func lit(id uuid.UUID) string { return "'" + id.String() + "'" }

func addProduct(t *testing.T, d *dbtest.DB, f tenantFixture, name, status string, sku *string) uuid.UUID {
	t.Helper()
	id := kernel.NewID()
	mustExec(t, d, `INSERT INTO products (id, household_id, store_id, name, sku, unit, sell_price, is_sellable, stock_tracking,
		status, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, 'ly', 25000, true, 'NONE', $6, now(), now())`,
		id, f.household, f.store, name, sku, status)
	return id
}

func TestSchema_ProductChecks(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	rejects(t, d, map[string]string{
		"unknown stock tracking":       "UPDATE products SET stock_tracking = 'BATCH' WHERE id = $1",
		"negative price":               "UPDATE products SET sell_price = -1 WHERE id = $1",
		"empty name":                   "UPDATE products SET name = '' WHERE id = $1",
		"unknown status":               "UPDATE products SET status = 'GONE' WHERE id = $1",
		"negative min stock":           "UPDATE products SET min_stock = -1 WHERE id = $1",
		"min stock on a NONE product":  "UPDATE products SET stock_tracking = 'NONE', min_stock = 1000 WHERE id = $1",
		"warranty on a QUANTITY item":  "UPDATE products SET warranty_months = 12 WHERE id = $1",
		"attributes that are an array": "UPDATE products SET attributes = '[]' WHERE id = $1",
	}, a.product)
	mustExec(t, d, "UPDATE products SET min_stock = 0 WHERE id = $1", a.product)
}

// TestSchema_UC09_ProductNamesAndSKU: a name is unique among products on
// sale, case aside but accents kept; a SKU is unique in the store, even
// among discontinued products.
func TestSchema_UC09_ProductNamesAndSKU(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	b := seedHousehold(t, d, "0902222222")
	ctx := context.Background()
	sku := "TS01"
	addProduct(t, d, a, "Trà sữa", "ACTIVE", &sku)

	insert := func(f tenantFixture, name, status string, sku *string) error {
		_, err := d.Owner.Exec(ctx, `INSERT INTO products (id, household_id, store_id, name, sku, unit, sell_price, is_sellable,
			stock_tracking, status, created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, 'ly', 0, true, 'NONE', $5, now(), now())`,
			f.household, f.store, name, sku, status)
		return err
	}
	if insert(a, "TRÀ SỮA", "ACTIVE", nil) == nil {
		t.Error("an active name differing only in case was accepted")
	}
	if err := insert(a, "Tra sua", "ACTIVE", nil); err != nil {
		t.Errorf("a name differing in accents was refused: %v", err)
	}
	if err := insert(a, "Trà sữa", "DISCONTINUED", nil); err != nil {
		t.Errorf("a discontinued product with the same name was refused: %v", err)
	}
	if err := insert(b, "Trà sữa", "ACTIVE", nil); err != nil {
		t.Errorf("the same name in another store was refused: %v", err)
	}
	other := "TS02"
	if insert(a, "Hồng trà", "DISCONTINUED", &sku) == nil {
		t.Error("a discontinued product reusing a SKU was accepted")
	}
	if err := insert(a, "Hồng trà", "ACTIVE", &other); err != nil {
		t.Errorf("a new SKU was refused: %v", err)
	}
	if err := insert(b, "Hồng trà", "ACTIVE", &sku); err != nil {
		t.Errorf("the same SKU in another store was refused: %v", err)
	}
}

// TestSchema_Q14_Categories: names are unique in a store, and deleting a
// category leaves its products uncategorised in their store.
func TestSchema_Q14_Categories(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	b := seedHousehold(t, d, "0902222222")
	rejects(t, d, map[string]string{
		"duplicate name": "INSERT INTO categories (id, household_id, store_id, name, created_at) VALUES (gen_random_uuid(), $1, $2, 'TRÀ SỮA', now())",
	}, a.household, a.store)

	var category uuid.UUID
	if err := d.Owner.QueryRow(context.Background(), "SELECT id FROM categories WHERE store_id = $1", a.store).Scan(&category); err != nil {
		t.Fatal(err)
	}
	rejects(t, d, map[string]string{
		"category of another store": "UPDATE products SET category_id = $1 WHERE store_id = $2",
	}, category, b.store)
	mustExec(t, d, "UPDATE products SET category_id = $1 WHERE id = $2", category, a.product)
	mustExec(t, d, "DELETE FROM categories WHERE id = $1", category)

	var store uuid.UUID
	var cat *uuid.UUID
	if err := d.Owner.QueryRow(context.Background(), "SELECT store_id, category_id FROM products WHERE id = $1", a.product).Scan(&store, &cat); err != nil {
		t.Fatal(err)
	}
	if cat != nil || store != a.store {
		t.Errorf("after deleting the category: store %s category %v, want %s and none", store, cat, a.store)
	}
}

func TestSearchKey_UC09(t *testing.T) {
	d := dbtest.NewDB(t)
	for in, want := range map[string]string{
		"Trà Sữa":         "tra sua",
		"ĐÁ BÀO đậu đỏ":   "da bao dau do",
		"Cà phê sữa đá":   "ca phe sua da",
		"Bánh mì 2 trứng": "banh mi 2 trung",
	} {
		var got string
		if err := d.App.QueryRow(context.Background(), "SELECT search_key($1)", in).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("search_key(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestSchema_StockBelongsToTheStore: stock rows can only name a product of
// their own store.
func TestSchema_StockBelongsToTheStore(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	b := seedHousehold(t, d, "0902222222")
	h, st, p := lit(a.household), lit(a.store), lit(b.product)
	rejects(t, d, map[string]string{
		"stock level": "INSERT INTO stock_levels (household_id, store_id, product_id, updated_at) VALUES (" + h + ", " + st + ", " + p + ", now())",
		"movement": `INSERT INTO stock_movements (id, household_id, store_id, product_id, type, quantity_delta, unit_cost, ref_type,
			ref_id, occurred_at, created_by) VALUES (gen_random_uuid(), ` + h + ", " + st + ", " + p + `, 'ADJUSTMENT', 1, 0, 'x',
			gen_random_uuid(), now(), ` + lit(a.user) + ")",
		"receipt line": `INSERT INTO purchase_receipt_lines (household_id, store_id, receipt_id, line_no, product_id, quantity, unit_cost,
			line_total) VALUES (` + h + ", " + st + ", " + lit(a.receipt) + ", 2, " + p + ", 1, 0, 0)",
		"count line": `INSERT INTO stock_count_lines (household_id, store_id, count_id, product_id, system_qty, counted_qty, delta)
			VALUES (` + h + ", " + st + ", " + lit(a.count) + ", " + p + ", 0, 0, 0)",
	})
}

func TestSchema_BR37_MovementSigns(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	insert := func(typ string, delta int64) error {
		_, err := d.Owner.Exec(context.Background(), `INSERT INTO stock_movements (id, household_id, store_id, product_id, type,
			quantity_delta, unit_cost, ref_type, ref_id, occurred_at, created_by)
			VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, 0, 'x', gen_random_uuid(), now(), $6)`,
			a.household, a.store, a.product, typ, delta, a.user)
		return err
	}
	for _, c := range []struct {
		typ   string
		delta int64
		ok    bool
	}{
		{"RECEIPT", 1, true}, {"RECEIPT", -1, false},
		{"SALE_REVERSAL", 1, true}, {"SALE_REVERSAL", -1, false},
		{"SALE", -1, true}, {"SALE", 1, false},
		{"RECIPE_CONSUMPTION", -1, true}, {"RECIPE_CONSUMPTION", 1, false},
		{"ADJUSTMENT", -1, true}, {"ADJUSTMENT", 1, true}, {"ADJUSTMENT", 0, false},
		{"TRANSFER", 1, false},
	} {
		if err := insert(c.typ, c.delta); (err == nil) != c.ok {
			t.Errorf("%s %+d: err = %v, want accepted=%v", c.typ, c.delta, err, c.ok)
		}
	}
}

func TestSchema_ReceiptAndCountChecks(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	h, st, user := lit(a.household), lit(a.store), lit(a.user)
	// line inserts a second line into a's receipt; spare is the product
	// without a line yet.
	line := func(product, quantity, lineTotal string) string {
		return `INSERT INTO purchase_receipt_lines (household_id, store_id, receipt_id, line_no, product_id, quantity, unit_cost,
			line_total) VALUES (` + h + ", " + st + ", " + lit(a.receipt) + ", 2, " + product + ", " + quantity + ", 0, " + lineTotal + ")"
	}
	spare := "(SELECT id FROM products WHERE store_id = " + st + " AND stock_tracking = 'QUANTITY' AND id <> " + lit(a.product) + ")"
	countLine := func(system, counted, delta string) string {
		return `INSERT INTO stock_count_lines (household_id, store_id, count_id, product_id, system_qty, counted_qty, delta)
			VALUES (` + h + ", " + st + ", " + lit(a.count) + ", " + spare + ", " + system + ", " + counted + ", " + delta + ")"
	}
	rejects(t, d, map[string]string{
		"Q19 second line of a product":   line(lit(a.product), "1", "0"),
		"zero quantity":                  line(spare, "0", "0"),
		"negative line total":            line(spare, "1", "-1"),
		"negative count":                 countLine("0", "-1", "-1"),
		"delta not counted minus system": countLine("5", "2", "3"),
		"account paid in cash": `INSERT INTO purchase_receipts (id, household_id, store_id, received_at, created_by, total,
			payment_method, payment_account_id) VALUES (gen_random_uuid(), ` + h + ", " + st + ", now(), " + user + ", 0, 'CASH', gen_random_uuid())",
		"count without reason": `INSERT INTO stock_counts (id, household_id, store_id, counted_at, created_by, reason)
			VALUES (gen_random_uuid(), ` + h + ", " + st + ", now(), " + user + ", '')",
	})
	mustExec(t, d, line(spare, "1", "0"))
	mustExec(t, d, countLine("5", "2", "-3"))
}

func TestSchema_BR23_CashEntryChecks(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	// $4 is the values that differ: direction, category, amount, method,
	// account_id, source, ref_type, ref_id.
	insert := func(values string) string {
		return `INSERT INTO cash_entries (id, household_id, store_id, direction, category, amount, method, account_id,
			source, ref_type, ref_id, occurred_on, request_hash, created_by, created_at)
			VALUES (gen_random_uuid(), $1, $2, ` + values + `, current_date, sha256(gen_random_uuid()::text::bytea), $3, now())`
	}
	rejects(t, d, map[string]string{
		"income category on an expense": insert("'EXPENSE', 'OTHER_INCOME', 1, 'CASH', NULL, 'MANUAL', NULL, NULL"),
		"unknown category":              insert("'EXPENSE', 'TAXES', 1, 'CASH', NULL, 'MANUAL', NULL, NULL"),
		"negative amount":               insert("'EXPENSE', 'RENT', -1, 'CASH', NULL, 'MANUAL', NULL, NULL"),
		"account paid in cash":          insert("'EXPENSE', 'RENT', 1, 'CASH', gen_random_uuid(), 'MANUAL', NULL, NULL"),
		"system entry without a ref":    insert("'EXPENSE', 'PURCHASE_PAYMENT', 1, 'CASH', NULL, 'SYSTEM', NULL, NULL"),
		"second system entry for a ref": insert("'EXPENSE', 'PURCHASE_PAYMENT', 1, 'CASH', NULL, 'SYSTEM', 'purchase_receipt', '" + a.receipt.String() + "'"),
	}, a.household, a.store, a.user)
	mustExec(t, d, insert("'EXPENSE', 'RENT', 1, 'BANK_TRANSFER', gen_random_uuid(), 'MANUAL', NULL, NULL"), a.household, a.store, a.user)
}
