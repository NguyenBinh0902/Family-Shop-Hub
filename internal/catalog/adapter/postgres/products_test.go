package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/catalog/adapter/postgres"
	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/db/dbtest"
)

func TestMain(m *testing.M) { dbtest.Main(m) }

// TestProducts_Delete_BR06_TransactionRecordedMeanwhile: the use case checks
// has_transactions on the product it read, but a stock receipt may mark the
// product between that read and the DELETE. The DELETE repeats the
// condition, so the product survives.
func TestProducts_Delete_BR06_TransactionRecordedMeanwhile(t *testing.T) {
	d := dbtest.NewDB(t)
	ctx := context.Background()
	household, entity, store := kernel.NewID(), kernel.NewID(), kernel.NewID()
	for _, st := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO households (id, name, created_at) VALUES ($1, 'Hộ', now())", []any{household}},
		{`INSERT INTO business_entities (id, household_id, legal_name, owner_name, created_at, updated_at)
			VALUES ($1, $2, 'HKD', 'Chủ', now(), now())`, []any{entity, household}},
		{`INSERT INTO stores (id, household_id, business_entity_id, name, color, store_type_code, store_type_version,
			allow_negative_stock, created_at, updated_at) VALUES ($1, $2, $3, 'CH', 'blue', 'fnb.milk_tea', 1, true, now(), now())`,
			[]any{store, household, entity}},
	} {
		if _, err := d.Owner.Exec(ctx, st.sql, st.args...); err != nil {
			t.Fatal(err)
		}
	}
	p, err := domain.NewProduct(kernel.NewID(), household, store, domain.StockTrackingQuantity,
		domain.ProductInput{Name: "Sữa", Unit: "ml"}, domain.StoreRules{QuantityStock: true}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	id := p.State().ID

	run := func(fn func(postgres.Products) error) error {
		return pgx.BeginFunc(ctx, d.Owner, func(tx pgx.Tx) error { return fn(postgres.NewProducts(tx)) })
	}
	if err := run(func(r postgres.Products) error { return r.Create(ctx, p) }); err != nil {
		t.Fatal(err)
	}
	if err := run(func(r postgres.Products) error {
		return r.MarkHaveTransactions(ctx, household, store, []uuid.UUID{id})
	}); err != nil {
		t.Fatal(err)
	}
	err = run(func(r postgres.Products) error { return r.Delete(ctx, household, store, id) })
	if !errors.Is(err, domain.ErrProductHasTransactions) {
		t.Errorf("delete after a transaction: err = %v, want BR-06", err)
	}
	var n int
	if err := d.Owner.QueryRow(ctx, "SELECT count(*) FROM products WHERE id = $1", id).Scan(&n); err != nil || n != 1 {
		t.Errorf("product rows = %d, err %v", n, err)
	}
}
