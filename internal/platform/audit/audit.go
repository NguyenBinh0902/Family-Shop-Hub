// Package audit records sensitive actions (BR-26): who did what, when, in
// which household and store, the values before and after, and why.
//
// Each context declares an AuditLogger port in its app package and names its
// own actions, such as "membership.created". The Writer is built from the use
// case's transaction, so an action and its log entry commit or vanish together.
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit/sqlcgen"
)

// Entry describes one action. Before and After are encoded as JSON; leave
// them nil when there is no such state. They are kept for years and cannot be
// erased, so never put passwords, tokens or codes in them.
type Entry struct {
	HouseholdID uuid.UUID
	StoreID     uuid.UUID // uuid.Nil for household-level actions
	ActorID     uuid.UUID
	Action      string // "<target>.<past participle>", e.g. "membership.revoked"
	TargetType  string
	TargetID    uuid.UUID
	Before      any
	After       any
	Reason      string // optional
}

// ErrIncomplete reports an Entry without a household, actor, action or target.
var ErrIncomplete = errors.New("audit: incomplete entry")

// Writer appends entries inside a transaction.
type Writer struct {
	queries *sqlcgen.Queries
	clock   kernel.Clock
}

// NewWriter returns a Writer bound to tx. It takes a pgx.Tx rather than any
// connection so an entry cannot be written outside a transaction.
func NewWriter(tx pgx.Tx, clock kernel.Clock) *Writer {
	return &Writer{queries: sqlcgen.New(tx), clock: clock}
}

// Record appends e. A failure must fail the use case: an action that should
// be audited may not happen without its entry.
func (w *Writer) Record(ctx context.Context, e Entry) error {
	if e.HouseholdID == uuid.Nil || e.ActorID == uuid.Nil || e.TargetID == uuid.Nil ||
		e.Action == "" || e.TargetType == "" {
		return fmt.Errorf("%w: action %q on %q", ErrIncomplete, e.Action, e.TargetType)
	}
	before, err := encode(e.Before)
	if err != nil {
		return fmt.Errorf("audit %s: encode before: %w", e.Action, err)
	}
	after, err := encode(e.After)
	if err != nil {
		return fmt.Errorf("audit %s: encode after: %w", e.Action, err)
	}

	params := sqlcgen.InsertAuditLogParams{
		ID:          kernel.NewID(),
		HouseholdID: e.HouseholdID,
		ActorID:     e.ActorID,
		Action:      e.Action,
		TargetType:  e.TargetType,
		TargetID:    e.TargetID,
		Before:      before,
		After:       after,
		OccurredAt:  w.clock.Now(),
	}
	if e.StoreID != uuid.Nil {
		params.StoreID = &e.StoreID
	}
	if e.Reason != "" {
		params.Reason = &e.Reason
	}
	if err := w.queries.InsertAuditLog(ctx, params); err != nil {
		return fmt.Errorf("audit %s: %w", e.Action, err)
	}
	return nil
}

// encode returns nil (SQL NULL) for "no state". A nil pointer stored in an
// interface is not == nil but marshals to null, so the JSON is checked.
func encode(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if string(b) == "null" {
		return nil, nil
	}
	return b, nil
}
