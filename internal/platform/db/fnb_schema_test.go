package db_test

import (
	"context"
	"testing"

	"familyshop-hub/db/migrations"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/db/dbtest"
)

// These tests check the schema of migration 0012 (M7) directly, as the
// owner role, whatever the Go code does.

// TestSchema_UC10_UC11_OptionsAndRecipes: groups say how many options a line
// takes, names are unique among the ones in use, and an ingredient in use
// stays (M7 plan Q5, Q7).
func TestSchema_UC10_UC11_OptionsAndRecipes(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	ctx := context.Background()
	group := func(name, selection, maxSelect, status string) string {
		return "INSERT INTO option_groups (id, household_id, store_id, name, selection, required, max_select, sort_order, status, created_at) " +
			"VALUES (gen_random_uuid(), " + lit(a.household) + ", " + lit(a.store) + ", '" + name + "', '" + selection + "', false, " +
			maxSelect + ", 1, '" + status + "', now())"
	}
	for name, c := range map[string]struct{ sql, code string }{
		"multi without a maximum": {group("Thêm", "MULTI", "NULL", "ACTIVE"), "23514"},
		"single with a maximum":   {group("Đá", "SINGLE", "2", "ACTIVE"), "23514"},
		"name in use, any case":   {group("topping", "SINGLE", "NULL", "ACTIVE"), "23505"},
		"option name in use": {"INSERT INTO options (id, household_id, store_id, group_id, name, price_delta, sort_order) VALUES " +
			"(gen_random_uuid(), " + lit(a.household) + ", " + lit(a.store) + ", " + lit(a.group) + ", 'TRÂN CHÂU', 0, 1)", "23505"},
		"negative price": {"INSERT INTO options (id, household_id, store_id, group_id, name, price_delta, sort_order) VALUES " +
			"(gen_random_uuid(), " + lit(a.household) + ", " + lit(a.store) + ", " + lit(a.group) + ", 'Thạch', -1, 1)", "23514"},
		"zero ingredient": {"INSERT INTO option_ingredients (household_id, store_id, option_id, product_id, quantity) VALUES (" +
			lit(a.household) + ", " + lit(a.store) + ", " + lit(a.option) + ", " + lit(a.drink) + ", 0)", "23514"},
		"recipe of itself": {"INSERT INTO recipe_lines (household_id, store_id, product_id, ingredient_id, quantity) VALUES (" +
			lit(a.household) + ", " + lit(a.store) + ", " + lit(a.drink) + ", " + lit(a.drink) + ", 1)", "23514"},
		"ingredient in use deleted": {"DELETE FROM products WHERE id = " + lit(a.product), "23503"},
	} {
		if _, err := d.Owner.Exec(ctx, c.sql); pgCode(err) != c.code {
			t.Errorf("%s: err = %v, want %s", name, err, c.code)
		}
	}
	// An archived name may be used again.
	mustExec(t, d, "UPDATE option_groups SET status = 'ARCHIVED' WHERE id = $1", a.group)
	mustExec(t, d, group("Topping", "MULTI", "3", "ACTIVE"))
	// A product's links and recipe go with it.
	mustExec(t, d, "DELETE FROM open_orders WHERE id = $1", a.openOrder)
	mustExec(t, d, "DELETE FROM products WHERE id = $1", a.drink)
	if n := count(t, d, "recipe_lines") + count(t, d, "product_option_groups"); n != 0 {
		t.Errorf("%d recipe lines and links left of a deleted product", n)
	}
}

// TestSchema_UC17_OpenOrders: a table has one open order at a time, of its
// own store, and an open order's lines go with it (BR-35).
func TestSchema_UC17_OpenOrders(t *testing.T) {
	d := dbtest.NewDB(t)
	a, b := seedHousehold(t, d, "0901111111"), seedHousehold(t, d, "0902222222")
	ctx := context.Background()
	other := kernel.NewID()
	mustExec(t, d, `INSERT INTO dining_tables (id, household_id, store_id, name, sort_order, created_at)
		VALUES ($1, $2, $3, 'Bàn 2', 1, now())`, other, b.household, b.store)
	order := func(table string) string {
		return "INSERT INTO open_orders (id, household_id, store_id, table_id, version, created_by, created_at, updated_at) VALUES " +
			"(gen_random_uuid(), " + lit(a.household) + ", " + lit(a.store) + ", " + table + ", 1, " + lit(a.user) + ", now(), now())"
	}
	for name, c := range map[string]struct{ sql, code string }{
		"second order on a table":  {order(lit(a.table)), "23505"},
		"table of another store":   {order(lit(other)), "23503"},
		"version zero":             {"UPDATE open_orders SET version = 0 WHERE id = " + lit(a.openOrder), "23514"},
		"table name in use":        {"INSERT INTO dining_tables (id, household_id, store_id, name, sort_order, created_at) VALUES (gen_random_uuid(), " + lit(a.household) + ", " + lit(a.store) + ", 'BÀN 1', 1, now())", "23505"},
		"line without a quantity":  {"UPDATE open_order_lines SET quantity = 0 WHERE order_id = " + lit(a.openOrder), "23514"},
		"options not a list":       {"UPDATE open_order_lines SET options = '{}' WHERE order_id = " + lit(a.openOrder), "23514"},
		"customer of another home": {"UPDATE open_orders SET customer_id = " + lit(b.customer) + " WHERE id = " + lit(a.openOrder), "23503"},
	} {
		if _, err := d.Owner.Exec(ctx, c.sql); pgCode(err) != c.code {
			t.Errorf("%s: err = %v, want %s", name, err, c.code)
		}
	}
	// Orders without a table are many: split off to be paid (M7 plan Q4).
	mustExec(t, d, order("NULL"))
	mustExec(t, d, order("NULL"))
	mustExec(t, d, "DELETE FROM open_orders WHERE id = $1", a.openOrder)
	if n := count(t, d, "open_order_lines WHERE order_id = "+lit(a.openOrder)); n != 0 {
		t.Errorf("%d lines left of a deleted open order", n)
	}
	mustExec(t, d, order(lit(a.table)))
}

// TestMigrations_DownWithFnb: rolling 0012 back keeps the sales, their
// option snapshots and the stock history; settings and drafts go.
func TestMigrations_DownWithFnb(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	mustExec(t, d, `INSERT INTO sales_order_lines (household_id, store_id, order_id, line_no, product_id, product_name, unit, quantity,
		unit_price, line_total, unit_cost, options) VALUES ($1, $2, $3, 2, $4, 'Trà sữa', 'ly', 1000, 30000, 30000, 6000,
		'[{"group": "Topping", "name": "Trân châu", "priceDelta": 5000}]')`, a.household, a.store, a.order, a.drink)
	mustExec(t, d, `INSERT INTO stock_movements (id, household_id, store_id, product_id, type, quantity_delta, unit_cost, ref_type,
		ref_id, occurred_at, created_by) VALUES (gen_random_uuid(), $1, $2, $3, 'RECIPE_CONSUMPTION', -200000, 30, 'sales_order',
		$4, now(), $5)`, a.household, a.store, a.product, a.order, a.user)
	lines, movements := count(t, d, "sales_order_lines"), count(t, d, "stock_movements")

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
	if _, err := p.DownTo(ctx, 11); err != nil {
		t.Fatalf("down: %v", err)
	}
	if n := count(t, d, "sales_order_lines"); n != lines {
		t.Errorf("order lines = %d, want %d", n, lines)
	}
	if n := count(t, d, `sales_order_lines WHERE options @> '[{"name": "Trân châu"}]'`); n != 1 {
		t.Errorf("%d lines keep their options, want 1", n)
	}
	if n := count(t, d, "stock_movements"); n != movements {
		t.Errorf("movements = %d, want %d", n, movements)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
}
