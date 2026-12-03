package db_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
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
}

type tenantFixture struct {
	household, user uuid.UUID
	codeHash        []byte
}

// seedHousehold inserts, as the owner role, one row in every tenant table.
func seedHousehold(t *testing.T, d *dbtest.DB, phone string) tenantFixture {
	t.Helper()
	sum := sha256.Sum256([]byte(phone))
	f := tenantFixture{household: kernel.NewID(), user: kernel.NewID(), codeHash: sum[:]}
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
				if len(ids) != 1 || ids[0] != a.household {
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
			if table == "audit_logs" {
				if !isDenied(err) {
					t.Errorf("BR-26: UPDATE audit_logs: err = %v, want denied", err)
				}
			} else if err != nil || rows != 1 {
				t.Errorf("UPDATE reached %d rows (err %v), want exactly household A's row", rows, err)
			}
			// Every tenant table so far is history, so DELETE is not granted.
			if _, err := exec("DELETE FROM " + table); !isDenied(err) {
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
		"households":  "INSERT INTO households (id, name, created_at) VALUES (gen_random_uuid(), 'x', now())",
		"memberships": "INSERT INTO memberships (id, household_id, user_id, store_id, role, created_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + a.user.String() + "', gen_random_uuid(), 'STAFF', now())",
		"invitations": "INSERT INTO invitations (id, household_id, role, code_hash, created_by, created_at, expires_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', 'OWNER', sha256('x'), '" + a.user.String() + "', now(), now())",
		"audit_logs":  "INSERT INTO audit_logs (id, household_id, actor_id, action, target_type, target_id, occurred_at) VALUES (gen_random_uuid(), '" + b.household.String() + "', '" + a.user.String() + "', 'x', 'x', gen_random_uuid(), now())",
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
