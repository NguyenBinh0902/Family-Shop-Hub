// Package cashbook implements the customer context's Cashbook port with
// the cashbook context's Recorder, on the caller's transaction (ADR-0004).
package cashbook

import (
	"context"

	cashapp "familyshop-hub/internal/cashbook/app"
	cashdomain "familyshop-hub/internal/cashbook/domain"
	"familyshop-hub/internal/customer/app"
	"familyshop-hub/internal/customer/domain"
)

// RefDebtCollection is the ref_type of a collection's cash entry: the cash
// book links to the receipt by it.
const RefDebtCollection = "debt_collection"

// Recorder adapts cashbook's Recorder.
type Recorder struct{ cash cashapp.Recorder }

// New returns a Recorder.
func New(cash cashapp.Recorder) Recorder { return Recorder{cash} }

var methods = map[domain.Method]cashdomain.Method{
	domain.MethodCash: cashdomain.MethodCash, domain.MethodBankTransfer: cashdomain.MethodBankTransfer,
	domain.MethodEWallet: cashdomain.MethodEWallet,
}

// RecordCollection implements app.Cashbook: an INCOME of category
// DEBT_COLLECTION, money in the till but not revenue (BR-31).
func (r Recorder) RecordCollection(ctx context.Context, e app.CashEntry) error {
	return r.cash.RecordSystemEntry(ctx, cashdomain.SystemEntryInput{
		HouseholdID: e.HouseholdID, StoreID: e.StoreID, Category: cashdomain.CategoryDebtCollection,
		Amount: e.Amount, Method: methods[e.Method], AccountID: e.AccountID,
		RefType: RefDebtCollection, RefID: e.CollectionID, CreatedBy: e.CreatedBy,
	})
}
