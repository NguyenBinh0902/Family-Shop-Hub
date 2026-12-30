package db_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"familyshop-hub/db/migrations"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/db/dbtest"
)

// tenantTables maps each tenant table to its household column.
var tenantTables = map[string]string{
	"households":  "id",
	"memberships": "household_id",
	"invitations": "household_id",
	"audit_logs":  "household_id",
	// M2
	"business_entities":    "household_id",
	"entity_bank_accounts": "household_id",
	"entity_wallets":       "household_id",
	"stores":               "household_id",
	"categories":           "household_id",
	// M3
	"products":               "household_id",
	"suppliers":              "household_id",
	"stock_levels":           "household_id",
	"stock_movements":        "household_id",
	"purchase_receipts":      "household_id",
	"purchase_receipt_lines": "household_id",
	"stock_counts":           "household_id",
	"stock_count_lines":      "household_id",
	"cash_entries":           "household_id",
	// M4
	"sales_orders":         "household_id",
	"sales_order_lines":    "household_id",
	"sales_payments":       "household_id",
	"sales_reversals":      "household_id",
	"sales_reversal_lines": "household_id",
	"sales_order_counters": "household_id",
	// M5
	"customers":                   "household_id",
	"receivables":                 "household_id",
	"debt_collections":            "household_id",
	"debt_collection_allocations": "household_id",
	// M6
	"serial_units": "household_id",
	"deposits":     "household_id",
	// M7
	"option_groups":         "household_id",
	"options":               "household_id",
	"option_ingredients":    "household_id",
	"product_option_groups": "household_id",
	"option_group_seeds":    "household_id",
	"recipe_lines":          "household_id",
	"dining_tables":         "household_id",
	"open_orders":           "household_id",
	"open_order_lines":      "household_id",
}

// appendOnly lists the tenant tables the application may only insert into
// (BR-15, BR-23, BR-26, BR-37, immutable receipts and counts). Of a sales
// order only the cancellation columns may change, which
// TestSchema_BR15_OrderChanges covers.
var appendOnly = map[string]bool{
	"audit_logs":             true,
	"stock_movements":        true,
	"purchase_receipts":      true,
	"purchase_receipt_lines": true,
	"stock_counts":           true,
	"stock_count_lines":      true,
	"cash_entries":           true,
	"sales_orders":           true,
	"sales_order_lines":      true,
	"sales_payments":         true,
	"sales_reversals":        true,
	"sales_reversal_lines":   true,
	// Of a debt only what is left and how it ended may change, which
	// TestSchema_Q13_DebtChanges covers.
	"receivables":                 true,
	"debt_collections":            true,
	"debt_collection_allocations": true,
	// A unit changes only in where it is, a deposit only in how it ended,
	// which TestSchema_Q13_SerialChanges covers.
	"serial_units": true,
	"deposits":     true,
}

// deletable lists the tenant tables whose rows may be deleted, with the
// statement that deletes as much as RLS allows. Everything else is history:
// its status changes instead (BR-05, BR-15, NFR-07).
var deletable = map[string]string{
	// An entity still referenced by a store cannot go (UC-05).
	"business_entities": "DELETE FROM business_entities WHERE id NOT IN (SELECT business_entity_id FROM stores)",
	"categories":        "DELETE FROM categories",
	// A product with no stock history may be deleted (BR-06); the fixture's
	// drink has a recipe and is kept out so that only the spare one goes.
	"products": `DELETE FROM products WHERE id NOT IN (SELECT product_id FROM stock_levels)
		AND id NOT IN (SELECT product_id FROM serial_units) AND id NOT IN (SELECT product_id FROM recipe_lines)`,
	// M7: options, links and recipes are settings; open orders are drafts
	// (BR-35). A table is archived and a seed mark stays.
	"option_groups":         "DELETE FROM option_groups",
	"options":               "DELETE FROM options",
	"option_ingredients":    "DELETE FROM option_ingredients",
	"product_option_groups": "DELETE FROM product_option_groups",
	"recipe_lines":          "DELETE FROM recipe_lines",
	"open_orders":           "DELETE FROM open_orders",
	"open_order_lines":      "DELETE FROM open_order_lines",
}

type tenantFixture struct {
	household, user, store, entity    uuid.UUID
	product, supplier, receipt, count uuid.UUID
	order                             uuid.UUID
	customer, receivable, collection  uuid.UUID
	phone, unit, deposit              uuid.UUID
	drink, group, option, table       uuid.UUID
	openOrder                         uuid.UUID
	codeHash                          []byte
}

// seedHousehold inserts, as the owner role, one row in every tenant table.
func seedHousehold(t *testing.T, d *dbtest.DB, phone string) tenantFixture {
	t.Helper()
	sum := sha256.Sum256([]byte(phone))
	f := tenantFixture{
		household: kernel.NewID(), user: kernel.NewID(), store: kernel.NewID(), entity: kernel.NewID(), codeHash: sum[:],
		product: kernel.NewID(), supplier: kernel.NewID(), receipt: kernel.NewID(), count: kernel.NewID(),
		order: kernel.NewID(), customer: kernel.NewID(), receivable: kernel.NewID(), collection: kernel.NewID(),
		phone: kernel.NewID(), unit: kernel.NewID(), deposit: kernel.NewID(),
		drink: kernel.NewID(), group: kernel.NewID(), option: kernel.NewID(), table: kernel.NewID(), openOrder: kernel.NewID(),
	}
	now := time.Now()
	mustExec(t, d, "INSERT INTO users VALUES ($1, $2, 'Test', 'hash', 'ACTIVE', $3)", f.user, phone, now)
	mustExec(t, d, "INSERT INTO households (id, name, created_at) VALUES ($1, 'Hộ', $2)", f.household, now)
	mustExec(t, d, `INSERT INTO memberships (id, household_id, user_id, role, created_at)
		VALUES ($1, $2, $3, 'OWNER', $4)`, kernel.NewID(), f.household, f.user, now)
	mustExec(t, d, `INSERT INTO invitations (id, household_id, role, code_hash, created_by, created_at, expires_at)
		VALUES ($1, $2, 'OWNER', $3, $4, $5, $6)`,
		kernel.NewID(), f.household, f.codeHash, f.user, now, now.Add(time.Hour))
	mustExec(t, d, `INSERT INTO audit_logs (id, household_id, actor_id, action, target_type, target_id, occurred_at)
		VALUES ($1, $2, $3, 'test', 'test', $3, $4)`, kernel.NewID(), f.household, f.user, now)
	// Two entities: one with the store, one spare that may be deleted.
	for _, id := range []uuid.UUID{f.entity, kernel.NewID()} {
		mustExec(t, d, `INSERT INTO business_entities (id, household_id, legal_name, owner_name, created_at, updated_at)
			VALUES ($1, $2, 'HKD', 'Chủ', $3, $3)`, id, f.household, now)
	}
	mustExec(t, d, `INSERT INTO entity_bank_accounts (id, household_id, business_entity_id, bank_name, account_number, account_holder, created_at)
		VALUES ($1, $2, $3, 'VCB', '0123456789', 'Chủ', $4)`, kernel.NewID(), f.household, f.entity, now)
	mustExec(t, d, `INSERT INTO entity_wallets (id, household_id, business_entity_id, provider, account, created_at)
		VALUES ($1, $2, $3, 'MoMo', '0901234567', $4)`, kernel.NewID(), f.household, f.entity, now)
	mustExec(t, d, `INSERT INTO stores (id, household_id, business_entity_id, name, color, store_type_code, store_type_version,
		allow_negative_stock, created_at, updated_at) VALUES ($1, $2, $3, 'Cửa hàng', 'blue', 'fnb.milk_tea', 1, true, $4, $4)`,
		f.store, f.household, f.entity, now)
	mustExec(t, d, `INSERT INTO categories (id, household_id, store_id, name, created_at) VALUES ($1, $2, $3, 'Trà sữa', $4)`,
		kernel.NewID(), f.household, f.store, now)
	// M3: a received and counted product, and a spare one without history.
	for _, id := range []uuid.UUID{f.product, kernel.NewID()} {
		mustExec(t, d, `INSERT INTO products (id, household_id, store_id, name, unit, sell_price, is_sellable, stock_tracking,
			created_at, updated_at) VALUES ($1, $2, $3, $4, 'ml', 0, false, 'QUANTITY', $5, $5)`,
			id, f.household, f.store, "Sữa "+id.String(), now)
	}
	mustExec(t, d, "INSERT INTO suppliers (id, household_id, name, created_at) VALUES ($1, $2, 'NCC', $3)", f.supplier, f.household, now)
	mustExec(t, d, `INSERT INTO stock_levels (household_id, store_id, product_id, on_hand, avg_cost, updated_at)
		VALUES ($1, $2, $3, 1000, 30, $4)`, f.household, f.store, f.product, now)
	mustExec(t, d, `INSERT INTO purchase_receipts (id, household_id, store_id, supplier_id, received_at, created_by, total, payment_method)
		VALUES ($1, $2, $3, $4, $5, $6, 30000, 'CASH')`, f.receipt, f.household, f.store, f.supplier, now, f.user)
	mustExec(t, d, `INSERT INTO purchase_receipt_lines (household_id, store_id, receipt_id, line_no, product_id, quantity, unit_cost, line_total)
		VALUES ($1, $2, $3, 1, $4, 1000000, 30, 30000)`, f.household, f.store, f.receipt, f.product)
	mustExec(t, d, `INSERT INTO stock_movements (id, household_id, store_id, product_id, type, quantity_delta, unit_cost, ref_type, ref_id,
		occurred_at, created_by) VALUES ($1, $2, $3, $4, 'RECEIPT', 1000000, 30, 'purchase_receipt', $5, $6, $7)`,
		kernel.NewID(), f.household, f.store, f.product, f.receipt, now, f.user)
	mustExec(t, d, `INSERT INTO stock_counts (id, household_id, store_id, counted_at, created_by, reason)
		VALUES ($1, $2, $3, $4, $5, 'Đếm cuối tháng')`, f.count, f.household, f.store, now, f.user)
	mustExec(t, d, `INSERT INTO stock_count_lines (household_id, store_id, count_id, product_id, system_qty, counted_qty, delta)
		VALUES ($1, $2, $3, $4, 1000000, 1000000, 0)`, f.household, f.store, f.count, f.product)
	mustExec(t, d, `INSERT INTO cash_entries (id, household_id, store_id, direction, category, amount, method, occurred_on, source,
		ref_type, ref_id, created_by, created_at) VALUES ($1, $2, $3, 'EXPENSE', 'PURCHASE_PAYMENT', 30000, 'CASH', current_date, 'SYSTEM',
		'purchase_receipt', $5, $6, $4)`, kernel.NewID(), f.household, f.store, now, f.receipt, f.user)
	// M4: a sale of the product, cancelled.
	seedOrder(t, d, f, f.order, "000101-001", "2000-01-01 03:00:00+00")
	reversal := kernel.NewID()
	mustExec(t, d, `INSERT INTO sales_reversals (id, household_id, store_id, order_id, reason, total, created_by, created_at)
		VALUES ($1, $2, $3, $4, 'Khách đổi ý', 30000, $5, $6)`, reversal, f.household, f.store, f.order, f.user, now)
	mustExec(t, d, `INSERT INTO sales_reversal_lines (household_id, store_id, reversal_id, line_no, quantity, amount, unit_cost)
		VALUES ($1, $2, $3, 1, 2000, 30000, 30)`, f.household, f.store, reversal)
	mustExec(t, d, "UPDATE sales_orders SET status = 'CANCELLED', cancelled_at = $1, reversal_id = $2 WHERE id = $3", now, reversal, f.order)
	mustExec(t, d, `INSERT INTO sales_order_counters (household_id, store_id, business_date, last_no)
		VALUES ($1, $2, '2000-01-01', 1)`, f.household, f.store)
	// M5: a customer with a debt, partly collected. The schema does not
	// tie the debt to the order's status; the application does (Q9).
	mustExec(t, d, `INSERT INTO customers (id, household_id, name, phone, created_in_store_id, created_by, created_at, updated_at)
		VALUES ($1, $2, 'Chị Lan', $3, $4, $5, $6, $6)`, f.customer, f.household, phone, f.store, f.user, now)
	mustExec(t, d, `INSERT INTO receivables (id, household_id, store_id, customer_id, order_id, order_number, original_amount,
		remaining_amount, status, created_at) VALUES ($1, $2, $3, $4, $5, '000101-001', 30000, 20000, 'OPEN', $6)`,
		f.receivable, f.household, f.store, f.customer, f.order, now)
	mustExec(t, d, `INSERT INTO debt_collections (id, household_id, store_id, customer_id, amount, method, debt_after, request_hash,
		created_by, created_at) VALUES ($1, $2, $3, $4, 10000, 'CASH', 20000, sha256('c'), $5, $6)`,
		f.collection, f.household, f.store, f.customer, f.user, now)
	mustExec(t, d, `INSERT INTO debt_collection_allocations (household_id, store_id, collection_id, receivable_id, amount)
		VALUES ($1, $2, $3, $4, 10000)`, f.household, f.store, f.collection, f.receivable)
	// M6: a phone received on the receipt and held by a deposit.
	mustExec(t, d, `INSERT INTO products (id, household_id, store_id, name, unit, sell_price, is_sellable, stock_tracking,
		warranty_months, created_at, updated_at) VALUES ($1, $2, $3, 'iPhone', 'máy', 21000000, true, 'SERIAL', 12, $4, $4)`,
		f.phone, f.household, f.store, now)
	mustExec(t, d, `INSERT INTO serial_units (id, household_id, store_id, product_id, serial, unit_cost, status, receipt_id, created_at)
		VALUES ($1, $2, $3, $4, $5, 18000000, 'IN_STOCK', $6, $7)`, f.unit, f.household, f.store, f.phone, "IMEI"+phone, f.receipt, now)
	mustExec(t, d, `INSERT INTO deposits (id, household_id, store_id, customer_id, serial_unit_id, amount, method, status, request_hash,
		created_by, created_at) VALUES ($1, $2, $3, $4, $5, 2000000, 'CASH', 'ACTIVE', sha256('d'), $6, $7)`,
		f.deposit, f.household, f.store, f.customer, f.unit, f.user, now)
	mustExec(t, d, "UPDATE serial_units SET status = 'RESERVED', reserved_deposit_id = $1 WHERE id = $2", f.deposit, f.unit)
	// M7: a drink made with the milk, a topping that takes some, and a
	// table with the drink ordered.
	mustExec(t, d, `INSERT INTO products (id, household_id, store_id, name, unit, sell_price, is_sellable, stock_tracking,
		created_at, updated_at) VALUES ($1, $2, $3, 'Trà đào', 'ly', 25000, true, 'NONE', $4, $4)`, f.drink, f.household, f.store, now)
	mustExec(t, d, `INSERT INTO option_groups (id, household_id, store_id, name, selection, required, max_select, sort_order, created_at)
		VALUES ($1, $2, $3, 'Topping', 'MULTI', false, 3, 0, $4)`, f.group, f.household, f.store, now)
	mustExec(t, d, `INSERT INTO options (id, household_id, store_id, group_id, name, price_delta, sort_order)
		VALUES ($1, $2, $3, $4, 'Trân châu', 5000, 0)`, f.option, f.household, f.store, f.group)
	mustExec(t, d, `INSERT INTO option_ingredients (household_id, store_id, option_id, product_id, quantity)
		VALUES ($1, $2, $3, $4, 30000)`, f.household, f.store, f.option, f.product)
	mustExec(t, d, `INSERT INTO product_option_groups (household_id, store_id, product_id, group_id, sort_order)
		VALUES ($1, $2, $3, $4, 0)`, f.household, f.store, f.drink, f.group)
	mustExec(t, d, "INSERT INTO option_group_seeds (household_id, store_id, seeded_at) VALUES ($1, $2, $3)", f.household, f.store, now)
	mustExec(t, d, `INSERT INTO recipe_lines (household_id, store_id, product_id, ingredient_id, quantity)
		VALUES ($1, $2, $3, $4, 200000)`, f.household, f.store, f.drink, f.product)
	mustExec(t, d, `INSERT INTO dining_tables (id, household_id, store_id, name, sort_order, created_at)
		VALUES ($1, $2, $3, 'Bàn 1', 0, $4)`, f.table, f.household, f.store, now)
	mustExec(t, d, `INSERT INTO open_orders (id, household_id, store_id, table_id, version, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 1, $5, $6, $6)`, f.openOrder, f.household, f.store, f.table, f.user, now)
	mustExec(t, d, `INSERT INTO open_order_lines (household_id, store_id, order_id, line_no, product_id, product_name, unit, quantity,
		unit_price, options) VALUES ($1, $2, $3, 1, $4, 'Trà đào', 'ly', 2000, 30000,
		jsonb_build_array(jsonb_build_object('optionId', $5::uuid, 'group', 'Topping', 'name', 'Trân châu', 'priceDelta', 5000)))`,
		f.household, f.store, f.openOrder, f.drink, f.option)
	return f
}

// inUser runs fn as the application role with only app.user_id set.
func inUser(t *testing.T, d *dbtest.DB, user uuid.UUID, fn func(context.Context, pgx.Tx)) {
	t.Helper()
	ctx := context.Background()
	tx, err := d.App.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT set_config('app.user_id', $1, true)", user.String()); err != nil {
		t.Fatal(err)
	}
	fn(ctx, tx)
}

func isDenied(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "42501" // insufficient_privilege, RLS included
}

// TestRLS_BR01_EveryTenantTableIsProtected reads the catalog, so a table added
// by a later milestone fails here if its migration forgets RLS or this test
// file forgets to cover it.
func TestRLS_BR01_EveryTenantTableIsProtected(t *testing.T) {
	d := dbtest.NewDB(t)
	rows, err := d.Owner.Query(context.Background(), `
		SELECT c.relname, c.relrowsecurity,
		       EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid AND p.polcmd = '*' AND p.polwithcheck IS NOT NULL)
		FROM pg_class c
		WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p')
		  AND (c.relname = 'households' OR EXISTS (
		      SELECT 1 FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname = 'household_id' AND NOT a.attisdropped))`)
	if err != nil {
		t.Fatal(err)
	}
	type table struct {
		Name               string
		Enabled, HasTenant bool
	}
	tables, err := pgx.CollectRows(rows, pgx.RowToStructByPos[table])
	if err != nil {
		t.Fatal(err)
	}
	for _, tb := range tables {
		if !tb.Enabled || !tb.HasTenant {
			t.Errorf("%s: row security enabled=%v, tenant policy with check=%v", tb.Name, tb.Enabled, tb.HasTenant)
		}
		if _, ok := tenantTables[tb.Name]; !ok {
			t.Errorf("%s has household_id but is missing from tenantTables", tb.Name)
		}
	}
	if len(tables) != len(tenantTables) {
		t.Errorf("found %d tenant tables, want %d", len(tables), len(tenantTables))
	}
}

// TestRLS_BR01_UnfilteredQueries proves isolation even when a repository
// forgets its household condition.
func TestRLS_BR01_UnfilteredQueries(t *testing.T) {
	d := dbtest.NewDB(t)
	a, b := seedHousehold(t, d, "0901111111"), seedHousehold(t, d, "0902222222")
	runner := newRunner(d)

	for table, col := range tenantTables {
		t.Run(table, func(t *testing.T) {
			ctx := context.Background()
			err := runner.InTx(ctx, a.household, func(ctx context.Context, tx pgx.Tx) error {
				rows, err := tx.Query(ctx, fmt.Sprintf("SELECT %s FROM %s", col, table))
				if err != nil {
					return err
				}
				ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
				if err != nil {
					return err
				}
				if len(ids) != ownRows(t, d, table, col, a.household) || slices.ContainsFunc(ids, func(id uuid.UUID) bool { return id != a.household }) {
					t.Errorf("SELECT sees %v, want only %s", ids, a.household)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}

			// exec runs sql as household A and always rolls back.
			exec := func(sql string) (rows int64, execErr error) {
				err := runner.InTx(ctx, a.household, func(ctx context.Context, tx pgx.Tx) error {
					tag, err := tx.Exec(ctx, sql)
					rows, execErr = tag.RowsAffected(), err
					return errRollback
				})
				if !errors.Is(err, errRollback) {
					t.Fatal(err)
				}
				return rows, execErr
			}
			rows, err := exec(fmt.Sprintf("UPDATE %s SET %s = %s", table, col, col))
			if appendOnly[table] {
				if !isDenied(err) {
					t.Errorf("UPDATE of an append-only table: err = %v, want denied", err)
				}
			} else if want := ownRows(t, d, table, col, a.household); err != nil || int(rows) != want {
				t.Errorf("UPDATE reached %d rows (err %v), want household A's %d", rows, err, want)
			}
			if del, ok := deletable[table]; ok {
				if rows, err := exec(del); err != nil || rows != 1 {
					t.Errorf("DELETE reached %d rows (err %v), want household A's one", rows, err)
				}
			} else if _, err := exec("DELETE FROM " + table); !isDenied(err) {
				t.Errorf("DELETE: err = %v, want denied", err)
			}

			err = runner.InSystemTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
				var n int
				err := tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n)
				if n != 0 {
					t.Errorf("without a household %d rows are visible", n)
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}

	inserts := map[string]string{
		"households":                  "INSERT INTO households (id, name, created_at) VALUES (gen_random_uuid(), 'x', now())",
		"memberships":                 "INSERT INTO memberships (id, household_id, user_id, store_id, role, created_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + a.user.String() + "', gen_random_uuid(), 'STAFF', now())",
		"invitations":                 "INSERT INTO invitations (id, household_id, role, code_hash, created_by, created_at, expires_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', 'OWNER', sha256('x'), '" + a.user.String() + "', now(), now())",
		"business_entities":           "INSERT INTO business_entities (id, household_id, legal_name, owner_name, created_at, updated_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', 'x', 'x', now(), now())",
		"entity_bank_accounts":        "INSERT INTO entity_bank_accounts (id, household_id, business_entity_id, bank_name, account_number, account_holder, created_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.entity.String() + "', 'x', '1234', 'x', now())",
		"entity_wallets":              "INSERT INTO entity_wallets (id, household_id, business_entity_id, provider, account, created_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.entity.String() + "', 'x', 'x', now())",
		"stores":                      "INSERT INTO stores (id, household_id, business_entity_id, name, color, store_type_code, store_type_version, allow_negative_stock, created_at, updated_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.entity.String() + "', 'x', 'red', 'fnb.bakery', 1, true, now(), now())",
		"categories":                  "INSERT INTO categories (id, household_id, store_id, name, created_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.store.String() + "', 'x', now())",
		"products":                    "INSERT INTO products (id, household_id, store_id, name, unit, sell_price, is_sellable, stock_tracking, created_at, updated_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.store.String() + "', 'x', 'ly', 0, true, 'NONE', now(), now())",
		"suppliers":                   "INSERT INTO suppliers (id, household_id, name, created_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', 'x', now())",
		"stock_levels":                "INSERT INTO stock_levels (household_id, store_id, product_id, updated_at) VALUES ('" + b.household.String() + "', '" + b.store.String() + "', '" + b.product.String() + "', now())",
		"stock_movements":             "INSERT INTO stock_movements (id, household_id, store_id, product_id, type, quantity_delta, unit_cost, ref_type, ref_id, occurred_at, created_by) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.store.String() + "', '" + b.product.String() + "', 'ADJUSTMENT', 1, 0, 'x', gen_random_uuid(), now(), '" + a.user.String() + "')",
		"purchase_receipts":           "INSERT INTO purchase_receipts (id, household_id, store_id, received_at, created_by, total, payment_method) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.store.String() + "', now(), '" + a.user.String() + "', 0, 'CASH')",
		"purchase_receipt_lines":      "INSERT INTO purchase_receipt_lines (household_id, store_id, receipt_id, line_no, product_id, quantity, unit_cost, line_total) VALUES ('" + b.household.String() + "', '" + b.store.String() + "', '" + b.receipt.String() + "', 2, gen_random_uuid(), 1, 0, 0)",
		"stock_counts":                "INSERT INTO stock_counts (id, household_id, store_id, counted_at, created_by, reason) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.store.String() + "', now(), '" + a.user.String() + "', 'x')",
		"stock_count_lines":           "INSERT INTO stock_count_lines (household_id, store_id, count_id, product_id, system_qty, counted_qty, delta) VALUES ('" + b.household.String() + "', '" + b.store.String() + "', '" + b.count.String() + "', gen_random_uuid(), 0, 0, 0)",
		"cash_entries":                "INSERT INTO cash_entries (id, household_id, store_id, direction, category, amount, method, occurred_on, source, request_hash, created_by, created_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.store.String() + "', 'EXPENSE', 'RENT', 1, 'CASH', now(), 'MANUAL', sha256('x'), '" + a.user.String() + "', now())",
		"sales_orders":                "INSERT INTO sales_orders (id, household_id, store_id, number, business_date, status, subtotal, discount_type, discount_value, discount_amount, total, request_hash, created_by, created_at, completed_by, completed_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.store.String() + "', '000101-002', '2000-01-01', 'COMPLETED', 0, 'NONE', 0, 0, 0, sha256('x'), '" + a.user.String() + "', '2000-01-01 03:00+00', '" + a.user.String() + "', '2000-01-01 03:00+00')",
		"sales_order_lines":           "INSERT INTO sales_order_lines (household_id, store_id, order_id, line_no, product_id, product_name, unit, quantity, unit_price, line_total, unit_cost) VALUES ('" + b.household.String() + "', '" + b.store.String() + "', '" + b.order.String() + "', 2, '" + b.product.String() + "', 'x', 'ly', 1, 0, 0, 0)",
		"sales_payments":              "INSERT INTO sales_payments (household_id, store_id, order_id, payment_no, method, amount) VALUES ('" + b.household.String() + "', '" + b.store.String() + "', '" + b.order.String() + "', 2, 'CASH', 1)",
		"sales_reversals":             "INSERT INTO sales_reversals (id, household_id, store_id, order_id, reason, total, created_by, created_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.store.String() + "', gen_random_uuid(), 'x', 0, '" + a.user.String() + "', now())",
		"sales_reversal_lines":        "INSERT INTO sales_reversal_lines (household_id, store_id, reversal_id, line_no, quantity, amount, unit_cost) VALUES ('" + b.household.String() + "', '" + b.store.String() + "', gen_random_uuid(), 1, 1, 0, 0)",
		"sales_order_counters":        "INSERT INTO sales_order_counters (household_id, store_id, business_date, last_no) VALUES ('" + b.household.String() + "', '" + b.store.String() + "', '2000-01-02', 1)",
		"customers":                   "INSERT INTO customers (id, household_id, name, created_in_store_id, created_by, created_at, updated_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', 'x', '" + b.store.String() + "', '" + a.user.String() + "', now(), now())",
		"receivables":                 "INSERT INTO receivables (id, household_id, store_id, customer_id, order_id, order_number, original_amount, remaining_amount, status, created_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.store.String() + "', '" + b.customer.String() + "', gen_random_uuid(), 'x', 1, 1, 'OPEN', now())",
		"debt_collections":            "INSERT INTO debt_collections (id, household_id, store_id, customer_id, amount, method, debt_after, request_hash, created_by, created_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.store.String() + "', '" + b.customer.String() + "', 1, 'CASH', 0, sha256('x'), '" + a.user.String() + "', now())",
		"debt_collection_allocations": "INSERT INTO debt_collection_allocations (household_id, store_id, collection_id, receivable_id, amount) VALUES ('" + b.household.String() + "', '" + b.store.String() + "', '" + b.collection.String() + "', gen_random_uuid(), 1)",
		"serial_units":                "INSERT INTO serial_units (id, household_id, store_id, product_id, serial, unit_cost, status, receipt_id, created_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.store.String() + "', '" + b.phone.String() + "', 'XYZ123', 0, 'IN_STOCK', '" + b.receipt.String() + "', now())",
		"deposits":                    "INSERT INTO deposits (id, household_id, store_id, customer_id, serial_unit_id, amount, method, status, request_hash, created_by, created_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.store.String() + "', '" + b.customer.String() + "', '" + b.unit.String() + "', 1, 'CASH', 'CANCELLED', sha256('x'), '" + a.user.String() + "', now())",
		"option_groups":               "INSERT INTO option_groups (id, household_id, store_id, name, selection, required, sort_order, created_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.store.String() + "', 'x', 'SINGLE', false, 1, now())",
		"options":                     "INSERT INTO options (id, household_id, store_id, group_id, name, price_delta, sort_order) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.store.String() + "', '" + b.group.String() + "', 'x', 0, 1)",
		"option_ingredients":          "INSERT INTO option_ingredients (household_id, store_id, option_id, product_id, quantity) VALUES ('" + b.household.String() + "', '" + b.store.String() + "', '" + b.option.String() + "', '" + b.drink.String() + "', 1)",
		"product_option_groups":       "INSERT INTO product_option_groups (household_id, store_id, product_id, group_id, sort_order) VALUES ('" + b.household.String() + "', '" + b.store.String() + "', '" + b.product.String() + "', '" + b.group.String() + "', 1)",
		"option_group_seeds":          "INSERT INTO option_group_seeds (household_id, store_id, seeded_at) VALUES ('" + b.household.String() + "', gen_random_uuid(), now())",
		"recipe_lines":                "INSERT INTO recipe_lines (household_id, store_id, product_id, ingredient_id, quantity) VALUES ('" + b.household.String() + "', '" + b.store.String() + "', '" + b.phone.String() + "', '" + b.product.String() + "', 1)",
		"dining_tables":               "INSERT INTO dining_tables (id, household_id, store_id, name, sort_order, created_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.store.String() + "', 'x', 1, now())",
		"open_orders":                 "INSERT INTO open_orders (id, household_id, store_id, version, created_by, created_at, updated_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + b.store.String() + "', 1, '" + a.user.String() + "', now(), now())",
		"open_order_lines":            "INSERT INTO open_order_lines (household_id, store_id, order_id, line_no, product_id, product_name, unit, quantity, unit_price) VALUES ('" + b.household.String() + "', '" + b.store.String() + "', '" + b.openOrder.String() + "', 2, '" + b.drink.String() + "', 'x', 'ly', 1, 0)",
		"audit_logs":                  "INSERT INTO audit_logs (id, household_id, actor_id, action, target_type, target_id, occurred_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + a.user.String() + "', 'x', 'x', gen_random_uuid(), now())",
	}
	for table := range tenantTables {
		t.Run("insert into other household: "+table, func(t *testing.T) {
			err := runner.InTx(context.Background(), a.household, func(ctx context.Context, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, inserts[table])
				return err
			})
			if !isDenied(err) {
				t.Errorf("err = %v, want a row-level security violation", err)
			}
		})
	}
}

var errRollback = errors.New("roll back on purpose")

// ownRows counts, as the owner role, the rows of household h in table.
func ownRows(t *testing.T, d *dbtest.DB, table, col string, h uuid.UUID) int {
	t.Helper()
	var n int
	if err := d.Owner.QueryRow(context.Background(), fmt.Sprintf("SELECT count(*) FROM %s WHERE %s = $1", table, col), h).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestRLS_OwnStores: a user sees the stores they may enter, nothing more,
// and cannot change them through this view (ADR-0005).
func TestRLS_OwnStores(t *testing.T) {
	d := dbtest.NewDB(t)
	a, b := seedHousehold(t, d, "0901111111"), seedHousehold(t, d, "0902222222")
	storeA2 := kernel.NewID()
	mustExec(t, d, `INSERT INTO stores (id, household_id, business_entity_id, name, color, store_type_code, store_type_version,
		allow_negative_stock, created_at, updated_at) VALUES ($1, $2, $3, 'Cửa hàng 2', 'red', 'fnb.bakery', 1, true, now(), now())`,
		storeA2, a.household, a.entity)
	// b's owner is also staff at a's first store only.
	mustExec(t, d, `INSERT INTO memberships (id, household_id, user_id, store_id, role, created_at)
		VALUES (gen_random_uuid(), $1, $2, $3, 'STAFF', now())`, a.household, b.user, a.store)

	visible := func(user uuid.UUID) []uuid.UUID {
		var ids []uuid.UUID
		inUser(t, d, user, func(ctx context.Context, tx pgx.Tx) {
			rows, err := tx.Query(ctx, "SELECT id FROM stores ORDER BY id")
			if err != nil {
				t.Fatal(err)
			}
			if ids, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID]); err != nil {
				t.Fatal(err)
			}
		})
		return ids
	}
	sorted := func(ids ...uuid.UUID) []uuid.UUID {
		slices.SortFunc(ids, func(x, y uuid.UUID) int { return slices.Compare(x[:], y[:]) })
		return ids
	}
	if got := visible(a.user); !slices.Equal(got, sorted(a.store, storeA2)) {
		t.Errorf("owner of A sees %v, want both stores of A", got)
	}
	if got := visible(b.user); !slices.Equal(got, sorted(a.store, b.store)) {
		t.Errorf("owner of B, staff at A's first store, sees %v", got)
	}

	inUser(t, d, b.user, func(ctx context.Context, tx pgx.Tx) {
		tag, err := tx.Exec(ctx, "UPDATE stores SET name = 'hijacked'")
		if err != nil || tag.RowsAffected() != 0 {
			t.Errorf("update through the user view: rows %d, err %v", tag.RowsAffected(), err)
		}
	})

	mustExec(t, d, "UPDATE memberships SET status = 'REVOKED', revoked_at = now(), revoked_by = $1 WHERE user_id = $1 AND store_id IS NOT NULL", b.user)
	if got := visible(b.user); !slices.Equal(got, []uuid.UUID{b.store}) {
		t.Errorf("after revocation b sees %v, want only their own store", got)
	}
}

// TestSchema_StoreOfAnotherHousehold: a role or invitation can only name a
// store of its own household, whatever the code does.
func TestSchema_StoreOfAnotherHousehold(t *testing.T) {
	d := dbtest.NewDB(t)
	a, b := seedHousehold(t, d, "0901111111"), seedHousehold(t, d, "0902222222")
	ctx := context.Background()
	var pgErr *pgconn.PgError
	_, err := d.Owner.Exec(ctx, `INSERT INTO memberships (id, household_id, user_id, store_id, role, created_at)
		VALUES (gen_random_uuid(), $1, $2, $3, 'STAFF', now())`, a.household, a.user, b.store)
	if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
		t.Errorf("membership: err = %v, want a foreign key violation", err)
	}
	_, err = d.Owner.Exec(ctx, `INSERT INTO invitations (id, household_id, store_id, role, code_hash, created_by, created_at, expires_at)
		VALUES (gen_random_uuid(), $1, $2, 'STAFF', sha256('y'), $3, now(), now())`, a.household, b.store, a.user)
	if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
		t.Errorf("invitation: err = %v, want a foreign key violation", err)
	}
	_, err = d.Owner.Exec(ctx, `INSERT INTO stores (id, household_id, business_entity_id, name, color, store_type_code, store_type_version,
		allow_negative_stock, created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 'x', 'red', 'fnb.bakery', 1, true, now(), now())`,
		a.household, b.entity)
	if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
		t.Errorf("BR-03: store of A with B's entity: err = %v", err)
	}
}

func TestSchema_StoreChecks(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	for name, sql := range map[string]string{
		"unknown color":         "UPDATE stores SET color = 'black'",
		"discount over 100":     "UPDATE stores SET staff_discount_cap_percent = 101",
		"negative discount":     "UPDATE stores SET staff_discount_cap_percent = -1",
		"closed without date":   "UPDATE stores SET status = 'CLOSED'",
		"date while open":       "UPDATE stores SET closed_at = now()",
		"unknown status":        "UPDATE stores SET status = 'GONE'",
		"other costing method":  "UPDATE stores SET costing_method = 'FIFO'",
		"bad phone":             "UPDATE stores SET phone = '+84901234567'",
		"tax code with letters": "UPDATE business_entities SET tax_code = '01234567AB'",
		"tax code too short":    "UPDATE business_entities SET tax_code = '012345678'",
		"tax code too long":     "UPDATE business_entities SET tax_code = '01234567890123'",
	} {
		if _, err := d.Owner.Exec(context.Background(), sql); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for _, ok := range []string{"0123456789", "0123456789012"} {
		mustExec(t, d, "UPDATE business_entities SET tax_code = $1 WHERE household_id = $2", ok, a.household)
	}
	mustExec(t, d, "UPDATE stores SET status = 'CLOSED', closed_at = now()")
}

func TestRLS_OwnMembershipsAreReadOnly(t *testing.T) {
	d := dbtest.NewDB(t)
	a, b := seedHousehold(t, d, "0901111111"), seedHousehold(t, d, "0902222222")

	counts := func(ctx context.Context, tx pgx.Tx) (m, h, inv, logs int) {
		err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM memberships), (SELECT count(*) FROM households),
			(SELECT count(*) FROM invitations), (SELECT count(*) FROM audit_logs)`).Scan(&m, &h, &inv, &logs)
		if err != nil {
			t.Fatal(err)
		}
		return
	}

	inUser(t, d, a.user, func(ctx context.Context, tx pgx.Tx) {
		if m, h, inv, logs := counts(ctx, tx); m != 1 || h != 1 || inv != 0 || logs != 0 {
			t.Errorf("user sees memberships=%d households=%d invitations=%d audit=%d, want 1 1 0 0", m, h, inv, logs)
		}
		for _, sql := range []string{
			"UPDATE memberships SET created_at = now()",
			"UPDATE households SET name = 'hijacked'",
		} {
			tag, err := tx.Exec(ctx, sql)
			if err != nil || tag.RowsAffected() != 0 {
				t.Errorf("%s: rows=%d err=%v, want 0 rows", sql, tag.RowsAffected(), err)
			}
		}
	})
	inUser(t, d, a.user, func(ctx context.Context, tx pgx.Tx) {
		_, err := tx.Exec(ctx, `INSERT INTO memberships (id, household_id, user_id, role, created_at)
			VALUES (gen_random_uuid(), $1, $2, 'OWNER', now())`, b.household, a.user)
		if !isDenied(err) {
			t.Errorf("user made themselves owner of another household: err=%v", err)
		}
	})

	mustExec(t, d, "UPDATE memberships SET status = 'REVOKED', revoked_at = now(), revoked_by = $1 WHERE user_id = $1", a.user)
	inUser(t, d, a.user, func(ctx context.Context, tx pgx.Tx) {
		if m, h, _, _ := counts(ctx, tx); m != 0 || h != 0 {
			t.Errorf("after revocation user sees memberships=%d households=%d, want 0 0", m, h)
		}
	})
}

func TestFindInvitationHousehold(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	ctx := context.Background()

	var got *uuid.UUID
	if err := d.App.QueryRow(ctx, "SELECT find_invitation_household($1)", a.codeHash).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got == nil || *got != a.household {
		t.Errorf("known code gives %v, want %s", got, a.household)
	}
	if err := d.App.QueryRow(ctx, "SELECT find_invitation_household(sha256('nope'))").Scan(&got); err != nil || got != nil {
		t.Errorf("unknown code gives %v, %v", got, err)
	}

	var public bool
	err := d.Owner.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM pg_proc p, aclexplode(p.proacl) acl
		WHERE p.proname = 'find_invitation_household' AND acl.grantee = 0)`).Scan(&public)
	if err != nil || public {
		t.Errorf("function is executable by PUBLIC=%v, err=%v", public, err)
	}
}

func TestSchema_UniqueActiveMembership(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	insert := func() error {
		_, err := d.Owner.Exec(context.Background(), `INSERT INTO memberships (id, household_id, user_id, role, created_at)
			VALUES (gen_random_uuid(), $1, $2, 'OWNER', now())`, a.household, a.user)
		return err
	}
	// store_id is NULL for owners: without NULLS NOT DISTINCT this would pass.
	if insert() == nil {
		t.Error("a second active OWNER membership for the same user was accepted")
	}
	mustExec(t, d, "UPDATE memberships SET status = 'REVOKED', revoked_at = now(), revoked_by = $1", a.user)
	if err := insert(); err != nil {
		t.Errorf("a revoked member could not be added again: %v", err)
	}
}

// TestMigrations_DownWithStoreRoles: rolling back the setup migration drops
// stores, so store-level roles and invitations must go too, or applying it
// again fails on the foreign keys it adds.
func TestMigrations_DownWithStoreRoles(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	mustExec(t, d, `INSERT INTO memberships (id, household_id, user_id, store_id, role, created_at)
		VALUES (gen_random_uuid(), $1, $2, $3, 'STAFF', now())`, a.household, a.user, a.store)
	mustExec(t, d, `INSERT INTO invitations (id, household_id, store_id, role, code_hash, created_by, created_at, expires_at)
		VALUES (gen_random_uuid(), $1, $2, 'STAFF', sha256('y'), $3, now(), now())`, a.household, a.store, a.user)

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
	if _, err := p.DownTo(ctx, 3); err != nil {
		t.Fatalf("down: %v", err)
	}
	if n := count(t, d, "memberships WHERE store_id IS NOT NULL") + count(t, d, "invitations WHERE store_id IS NOT NULL"); n != 0 {
		t.Errorf("%d store-level rows left without stores", n)
	}
	if n := count(t, d, "memberships WHERE role = 'OWNER'"); n != 1 {
		t.Errorf("owner memberships = %d, want 1 (household roles stay)", n)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
}

// TestMigrations_DownWithCustomers: rolling back 0010 drops customers, so
// orders must forget theirs (as every M4 order was), or applying it again
// fails on the foreign key it adds; the order guard allows no other UPDATE,
// so the rollback lifts it for that. Manual cash entries lose their
// request hash, which 0010 requires of them, and collections their
// document, so both go.
func TestMigrations_DownWithCustomers(t *testing.T) {
	d := dbtest.NewDB(t)
	a := seedHousehold(t, d, "0901111111")
	mustExec(t, d, orderSQL(a, map[string]string{
		"number": "'261201-010'", "customer_id": lit(a.customer), "customer_name": "'Chị Lan'",
	}))
	// A manual entry with its adjustment, and the entry of a collection (M5).
	rent, fix := kernel.NewID(), kernel.NewID()
	mustExec(t, d, `INSERT INTO cash_entries (id, household_id, store_id, direction, category, amount, method, occurred_on, source,
		request_hash, created_by, created_at) VALUES ($1, $2, $3, 'EXPENSE', 'RENT', 5000000, 'CASH', '2026-12-01', 'MANUAL',
		sha256('a'), $4, now())`, rent, a.household, a.store, a.user)
	mustExec(t, d, `INSERT INTO cash_entries (id, household_id, store_id, direction, category, amount, method, occurred_on, source,
		request_hash, adjusts_entry_id, note, created_by, created_at) VALUES ($1, $2, $3, 'EXPENSE', 'RENT', -500000, 'CASH',
		'2026-12-02', 'MANUAL', sha256('b'), $4, 'Ghi nhầm', $5, now())`, fix, a.household, a.store, rent, a.user)
	mustExec(t, d, `INSERT INTO cash_entries (id, household_id, store_id, direction, category, amount, method, occurred_on, source,
		ref_type, ref_id, created_by, created_at) VALUES (gen_random_uuid(), $1, $2, 'INCOME', 'DEBT_COLLECTION', 50000, 'CASH',
		'2026-12-02', 'SYSTEM', 'debt_collection', $3, $4, now())`, a.household, a.store, a.collection, a.user)
	systemBefore := count(t, d, "cash_entries WHERE ref_type IS DISTINCT FROM 'debt_collection'")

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
	if _, err := p.DownTo(ctx, 9); err != nil {
		t.Fatalf("down: %v", err)
	}
	if n := count(t, d, "sales_orders WHERE customer_id IS NOT NULL"); n != 0 {
		t.Errorf("%d orders keep a customer that is gone", n)
	}
	if n := count(t, d, "sales_orders"); n != 2 {
		t.Errorf("orders = %d, want 2 (rolling back keeps the sales)", n)
	}
	// Manual entries and collections are M5's and go with it; the rest stay.
	if n := count(t, d, "cash_entries"); n != systemBefore-2 {
		t.Errorf("cash entries = %d, want %d", n, systemBefore-2)
	}
	// The guard is back: an order still cannot be edited.
	if _, err := d.Owner.Exec(ctx, "UPDATE sales_orders SET total = 1"); err == nil {
		t.Error("the order guard is off after the rollback")
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
}

func TestMigrations_DownThenUp(t *testing.T) {
	d := dbtest.NewDB(t)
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
	// Down to 1, not 0: the template's app role is shared by other tests.
	if _, err := p.DownTo(ctx, 1); err != nil {
		t.Fatalf("down: %v", err)
	}
	if n := count(t, d, "pg_tables WHERE schemaname = 'public' AND tablename <> 'goose_db_version'"); n != 0 {
		t.Errorf("%d tables left after down", n)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
}

// seedOrder inserts, as the owner role, a completed order of two units of
// the fixture's product at 15.000, paid in cash, completed at completedAt.
func seedOrder(t *testing.T, d *dbtest.DB, f tenantFixture, id uuid.UUID, number, completedAt string) {
	t.Helper()
	hash := sha256.Sum256(id[:])
	mustExec(t, d, `INSERT INTO sales_orders (id, household_id, store_id, number, business_date, status, subtotal, discount_type,
		discount_value, discount_amount, total, request_hash, created_by, created_at, completed_by, completed_at)
		VALUES ($1, $2, $3, $4, ($5::timestamptz AT TIME ZONE 'Asia/Ho_Chi_Minh')::date, 'COMPLETED', 30000, 'NONE', 0, 0, 30000,
		$6, $7, $5, $7, $5)`, id, f.household, f.store, number, completedAt, hash[:], f.user)
	mustExec(t, d, `INSERT INTO sales_order_lines (household_id, store_id, order_id, line_no, product_id, product_name, unit, quantity,
		unit_price, line_total, unit_cost) VALUES ($1, $2, $3, 1, $4, 'Sữa', 'ml', 2000, 15000, 30000, 30)`,
		f.household, f.store, id, f.product)
	mustExec(t, d, `INSERT INTO sales_payments (household_id, store_id, order_id, payment_no, method, amount, tendered)
		VALUES ($1, $2, $3, 1, 'CASH', 30000, 50000)`, f.household, f.store, id)
}
