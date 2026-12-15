// Package app holds the cashbook use cases. M3 has only the recorder other
// contexts use for their system entries.
package app

import (
	"context"

	"familyshop-hub/internal/cashbook/domain"
	"familyshop-hub/internal/kernel"
)

// EntryRepository stores cash entries.
type EntryRepository interface {
	Insert(ctx context.Context, e domain.Entry) error
}

// Recorder writes the system entries of other contexts inside their own
// transaction: main.go builds it from the same transaction as their
// repositories (ADR-0004), so a purchase receipt and its payment commit or
// roll back together (BR-32).
type Recorder struct {
	entries EntryRepository
	clock   kernel.Clock
}

// NewRecorder returns a Recorder over the entries of one transaction.
func NewRecorder(entries EntryRepository, clock kernel.Clock) Recorder {
	return Recorder{entries: entries, clock: clock}
}

// RecordSystemEntry writes the cash entry of another context's document.
func (r Recorder) RecordSystemEntry(ctx context.Context, in domain.SystemEntryInput) error {
	e, err := domain.NewSystemEntry(kernel.NewID(), in, r.clock.Now())
	if err != nil {
		return err
	}
	return r.entries.Insert(ctx, e)
}
