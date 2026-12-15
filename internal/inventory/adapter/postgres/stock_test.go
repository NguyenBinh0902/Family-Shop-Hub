package postgres_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/inventory/adapter/postgres"
	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/db/dbtest"
)

func TestMain(m *testing.M) { dbtest.Main(m) }

// TestStock_AddMovements_OneDocument: a batch of movements is written with
// one reference, time and author, so mixing documents is a programming
// error the adapter refuses before touching the database.
func TestStock_AddMovements_OneDocument(t *testing.T) {
	d := dbtest.NewDB(t)
	now := time.Now()
	move := func(ref string) domain.Movement {
		return domain.Movement{ID: kernel.NewID(), ProductID: kernel.NewID(), Type: domain.MovementReceipt, QuantityDelta: 1,
			RefType: ref, RefID: kernel.NewID(), OccurredAt: now, CreatedBy: kernel.NewID()}
	}
	err := pgx.BeginFunc(context.Background(), d.Owner, func(tx pgx.Tx) error {
		return postgres.NewStock(tx).AddMovements(context.Background(), kernel.NewID(), kernel.NewID(),
			[]domain.Movement{move(domain.RefPurchaseReceipt), move(domain.RefPurchaseReceipt)})
	})
	if err == nil || !strings.Contains(err.Error(), "is not from document") {
		t.Errorf("err = %v", err)
	}
	err = pgx.BeginFunc(context.Background(), d.Owner, func(tx pgx.Tx) error {
		return postgres.NewStock(tx).AddMovements(context.Background(), kernel.NewID(), kernel.NewID(), nil)
	})
	if err != nil {
		t.Errorf("no movements: %v", err)
	}
}
