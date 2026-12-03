package audit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
	"familyshop-hub/internal/platform/db"
	"familyshop-hub/internal/platform/db/dbtest"
)

func TestMain(m *testing.M) { dbtest.Main(m) }

var now = time.Date(2026, 12, 1, 16, 30, 0, 0, time.UTC)

type state struct {
	Status string `json:"status"`
}

type row struct {
	HouseholdID uuid.UUID
	StoreID     *uuid.UUID
	ActorID     uuid.UUID
	Action      string
	TargetType  string
	TargetID    uuid.UUID
	Before      *string
	After       *string
	Reason      *string
	OccurredAt  time.Time
}

type fixture struct {
	d               *dbtest.DB
	runner          *db.TxRunner[*audit.Writer]
	household, user uuid.UUID
}

func setup(t *testing.T) fixture {
	t.Helper()
	f := fixture{d: dbtest.NewDB(t), household: kernel.NewID(), user: kernel.NewID()}
	f.runner = db.NewTxRunner(f.d.App, func(tx pgx.Tx) *audit.Writer {
		return audit.NewWriter(tx, kernel.FixedClock{T: now})
	})
	ctx := context.Background()
	if _, err := f.d.Owner.Exec(ctx, "INSERT INTO users VALUES ($1, '0901234567', 'A', 'h', 'ACTIVE', now())", f.user); err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.Owner.Exec(ctx, "INSERT INTO households (id, name, created_at) VALUES ($1, 'Hộ', now())", f.household); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f fixture) entry() audit.Entry {
	return audit.Entry{
		HouseholdID: f.household, ActorID: f.user,
		Action: "membership.revoked", TargetType: "membership", TargetID: kernel.NewID(),
	}
}

func (f fixture) rows(t *testing.T) []row {
	t.Helper()
	rows, err := f.d.Owner.Query(context.Background(), `SELECT household_id, store_id, actor_id, action,
		target_type, target_id, before::text, after::text, reason, occurred_at FROM audit_logs ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestWriter_BR26_RecordsEveryField(t *testing.T) {
	f := setup(t)
	e := f.entry()
	e.StoreID, e.Before, e.After, e.Reason = kernel.NewID(), state{"ACTIVE"}, state{"REVOKED"}, "Nghỉ việc"

	err := f.runner.InTx(context.Background(), f.household, func(ctx context.Context, w *audit.Writer) error {
		return w.Record(ctx, e)
	})
	if err != nil {
		t.Fatal(err)
	}
	rows := f.rows(t)
	if len(rows) != 1 {
		t.Fatalf("%d rows, want 1", len(rows))
	}
	r := rows[0]
	if r.HouseholdID != e.HouseholdID || r.ActorID != e.ActorID || r.Action != e.Action ||
		r.TargetType != e.TargetType || r.TargetID != e.TargetID || !r.OccurredAt.Equal(now) {
		t.Errorf("row = %+v", r)
	}
	if r.StoreID == nil || *r.StoreID != e.StoreID {
		t.Errorf("store = %v", r.StoreID)
	}
	if r.Before == nil || *r.Before != `{"status": "ACTIVE"}` || r.After == nil || *r.After != `{"status": "REVOKED"}` {
		t.Errorf("before/after = %v/%v", r.Before, r.After)
	}
	if r.Reason == nil || *r.Reason != "Nghỉ việc" {
		t.Errorf("reason = %v", r.Reason)
	}
}

func TestWriter_AbsentValuesAreNull(t *testing.T) {
	f := setup(t)
	e := f.entry()
	e.After = (*state)(nil) // not == nil once stored in an interface

	err := f.runner.InTx(context.Background(), f.household, func(ctx context.Context, w *audit.Writer) error {
		return w.Record(ctx, e)
	})
	if err != nil {
		t.Fatal(err)
	}
	if r := f.rows(t)[0]; r.StoreID != nil || r.Before != nil || r.After != nil || r.Reason != nil {
		t.Errorf("row = %+v, want NULLs", r)
	}
}

func TestWriter_BR26_RolledBackActionLeavesNoEntry(t *testing.T) {
	f := setup(t)
	errBoom := errors.New("boom")
	err := f.runner.InTx(context.Background(), f.household, func(ctx context.Context, w *audit.Writer) error {
		if err := w.Record(ctx, f.entry()); err != nil {
			t.Fatal(err)
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) || len(f.rows(t)) != 0 {
		t.Errorf("err = %v, rows = %d; want boom and 0", err, len(f.rows(t)))
	}
}

func TestWriter_BR01_CannotLogIntoAnotherHousehold(t *testing.T) {
	f := setup(t)
	err := f.runner.InTx(context.Background(), kernel.NewID(), func(ctx context.Context, w *audit.Writer) error {
		err := w.Record(ctx, f.entry())
		// Checked here too: Postgres aborts the transaction, so commit would
		// fail even if Record swallowed the error.
		if err == nil {
			t.Error("Record returned nil for a rejected insert")
		}
		return err
	})
	if err == nil || len(f.rows(t)) != 0 {
		t.Errorf("err = %v, rows = %d; want an error and 0", err, len(f.rows(t)))
	}
}

func TestWriter_RejectsIncompleteOrUnencodable(t *testing.T) {
	f := setup(t)
	tests := map[string]func(*audit.Entry){
		"no household":   func(e *audit.Entry) { e.HouseholdID = uuid.Nil },
		"no actor":       func(e *audit.Entry) { e.ActorID = uuid.Nil },
		"no action":      func(e *audit.Entry) { e.Action = "" },
		"no target type": func(e *audit.Entry) { e.TargetType = "" },
		"no target":      func(e *audit.Entry) { e.TargetID = uuid.Nil },
		"bad before":     func(e *audit.Entry) { e.Before = func() {} },
		"bad after":      func(e *audit.Entry) { e.After = func() {} },
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			e := f.entry()
			change(&e)
			err := f.runner.InTx(context.Background(), f.household, func(ctx context.Context, w *audit.Writer) error {
				return w.Record(ctx, e)
			})
			incomplete := errors.Is(err, audit.ErrIncomplete)
			if err == nil || incomplete != (e.Before == nil && e.After == nil) {
				t.Errorf("err = %v", err)
			}
		})
	}
	if n := len(f.rows(t)); n != 0 {
		t.Errorf("%d rows written, want 0", n)
	}
}
