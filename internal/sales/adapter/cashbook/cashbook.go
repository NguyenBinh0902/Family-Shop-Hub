// Package cashbook implements sales' Cash port with the cashbook context's
// Recorder, on the caller's transaction (ADR-0004).
package cashbook

import (
	"context"

	cashapp "familyshop-hub/internal/cashbook/app"
	cashdomain "familyshop-hub/internal/cashbook/domain"
	"familyshop-hub/internal/sales/app"
	"familyshop-hub/internal/sales/domain"
)

// RefDeposit is the ref_type of a deposit's cash entries: the cash book
// links to the deposit by it.
const RefDeposit = "deposit"

// Recorder adapts cashbook's Recorder.
type Recorder struct{ cash cashapp.Recorder }

// New returns a Recorder.
func New(cash cashapp.Recorder) Recorder { return Recorder{cash} }

var methods = map[domain.PaymentMethod]cashdomain.Method{
	domain.PaymentCash: cashdomain.MethodCash, domain.PaymentBankTransfer: cashdomain.MethodBankTransfer,
	domain.PaymentEWallet: cashdomain.MethodEWallet,
}

func (r Recorder) record(ctx context.Context, c cashdomain.Category, e app.DepositCash) error {
	return r.cash.RecordSystemEntry(ctx, cashdomain.SystemEntryInput{
		HouseholdID: e.HouseholdID, StoreID: e.StoreID, Category: c, Amount: e.Amount, Method: methods[e.Method],
		AccountID: e.AccountID, RefType: RefDeposit, RefID: e.DepositID, CreatedBy: e.CreatedBy,
	})
}

// RecordDeposit implements app.Cash: an INCOME of category
// DEPOSIT_RECEIVED, money in the till but not revenue (BR-30).
func (r Recorder) RecordDeposit(ctx context.Context, e app.DepositCash) error {
	return r.record(ctx, cashdomain.CategoryDepositReceived, e)
}

// RecordRefund implements app.Cash: an EXPENSE of category DEPOSIT_REFUND.
func (r Recorder) RecordRefund(ctx context.Context, e app.DepositCash) error {
	return r.record(ctx, cashdomain.CategoryDepositRefund, e)
}
