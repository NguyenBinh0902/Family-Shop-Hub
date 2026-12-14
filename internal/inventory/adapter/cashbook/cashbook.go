// Package cashbook implements inventory's CashRecorder port with the
// cashbook context's app layer, on the caller's transaction (ADR-0004).
package cashbook

import (
	"context"

	cashapp "familyshop-hub/internal/cashbook/app"
	cashdomain "familyshop-hub/internal/cashbook/domain"
	"familyshop-hub/internal/inventory/app"
	"familyshop-hub/internal/inventory/domain"
)

// Recorder adapts cashbook's Recorder.
type Recorder struct{ cash cashapp.Recorder }

// New returns a Recorder.
func New(cash cashapp.Recorder) Recorder { return Recorder{cash} }

var methods = map[domain.PaymentMethod]cashdomain.Method{
	domain.PaymentCash: cashdomain.MethodCash, domain.PaymentBankTransfer: cashdomain.MethodBankTransfer,
	domain.PaymentEWallet: cashdomain.MethodEWallet,
}

// RecordPurchasePayment implements app.CashRecorder: an EXPENSE of category
// PURCHASE_PAYMENT, which reports keep out of operating expenses (BR-32).
func (r Recorder) RecordPurchasePayment(ctx context.Context, p app.PurchasePayment) error {
	return r.cash.RecordSystemEntry(ctx, cashdomain.SystemEntryInput{
		HouseholdID: p.HouseholdID, StoreID: p.StoreID, Category: cashdomain.CategoryPurchasePayment,
		Amount: p.Amount, Method: methods[p.Method], AccountID: p.AccountID,
		RefType: domain.RefPurchaseReceipt, RefID: p.ReceiptID, CreatedBy: p.CreatedBy,
	})
}
