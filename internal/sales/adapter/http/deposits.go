package http

import (
	"context"

	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/sales/app"
	"familyshop-hub/internal/sales/domain"
)

var (
	depositMethodCode = map[domain.PaymentMethod]httpapi.CollectionMethod{
		domain.PaymentCash: httpapi.CollectionMethodCASH, domain.PaymentBankTransfer: httpapi.CollectionMethodBANKTRANSFER,
		domain.PaymentEWallet: httpapi.CollectionMethodEWALLET,
	}
	depositStatusCode = map[domain.DepositStatus]httpapi.DepositStatus{
		domain.DepositActive: httpapi.DepositStatusACTIVE, domain.DepositApplied: httpapi.DepositStatusAPPLIED,
		domain.DepositCancelled: httpapi.DepositStatusCANCELLED,
	}
	cancelModeCode = map[domain.CancelMode]httpapi.CancelMode{domain.CancelRefund: httpapi.REFUND, domain.CancelForfeit: httpapi.FORFEIT}
)

func toDeposit(v app.DepositView) httpapi.Deposit {
	out := httpapi.Deposit{
		Id: v.ID, Status: depositStatusCode[v.Status], Amount: int64(v.Amount), Method: depositMethodCode[v.Method],
		AccountId: v.AccountID, Customer: httpapi.OrderCustomer{Id: v.CustomerID, Name: v.CustomerName, Phone: optional(v.CustomerPhone)},
		SerialUnitId: v.SerialUnitID, Serial: v.Serial.String(), ProductId: v.ProductID, ProductName: v.ProductName,
		SellPrice: int64(v.SellPrice), CreatedBy: v.CreatedBy, CreatedByName: v.CreatedByName, CreatedAt: v.CreatedAt,
		AppliedOrderId: v.AppliedOrderID, AppliedOrderNumber: optional(v.AppliedOrderNumber),
		Store: httpapi.OrderStore{Name: v.Store.Name, Address: v.Store.Address, Phone: v.Store.Phone},
	}
	if v.AccountID != nil {
		out.AccountName, out.AccountLast4 = optional(v.Account.Name), optional(v.Account.Last4)
	}
	if c := v.Cancel; c != nil {
		dc := httpapi.DepositCancel{Mode: cancelModeCode[c.Mode], Reason: c.Reason, CancelledAt: c.At, CancelledByName: v.CancelledByName}
		if c.Mode == domain.CancelRefund {
			m := depositMethodCode[c.RefundMethod]
			dc.RefundMethod = &m
			if c.RefundAccountID != nil {
				dc.RefundAccountName, dc.RefundAccountLast4 = optional(v.RefundAccount.Name), optional(v.RefundAccount.Last4)
			}
		}
		out.Cancel = &dc
	}
	return out
}

// CreateDeposit implements UC-19: 201 for a new deposit, 200 when the id was
// already recorded (BR-17).
func (h *Handler) CreateDeposit(ctx context.Context, req httpapi.CreateDepositRequestObject) (httpapi.CreateDepositResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	method, err := parseEnum(depositMethodCode, b.Method, "method")
	if err != nil {
		return nil, err
	}
	view, created, err := h.svc.CreateDeposit(ctx, sc, b.Id, domain.DepositInput{
		CustomerID: b.CustomerId, SerialUnitID: b.SerialUnitId, Amount: b.Amount, Method: method, AccountID: b.AccountId,
	})
	if err != nil {
		return nil, err
	}
	if created {
		return httpapi.CreateDeposit201JSONResponse(toDeposit(view)), nil
	}
	return httpapi.CreateDeposit200JSONResponse(toDeposit(view)), nil
}

// GetDeposit implements UC-19's deposit receipt.
func (h *Handler) GetDeposit(ctx context.Context, req httpapi.GetDepositRequestObject) (httpapi.GetDepositResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	view, err := h.svc.Deposit(ctx, sc, req.DepositId)
	if err != nil {
		return nil, err
	}
	return httpapi.GetDeposit200JSONResponse(toDeposit(view)), nil
}

// CancelDeposit implements UC-19's cancel.
func (h *Handler) CancelDeposit(ctx context.Context, req httpapi.CancelDepositRequestObject) (httpapi.CancelDepositResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	mode, err := parseEnum(cancelModeCode, b.Mode, "mode")
	if err != nil {
		return nil, err
	}
	in := domain.CancelInput{Mode: mode, Reason: b.Reason, RefundAccountID: b.RefundAccountId}
	if b.RefundMethod != nil {
		if in.RefundMethod, err = parseEnum(depositMethodCode, *b.RefundMethod, "refundMethod"); err != nil {
			return nil, err
		}
	}
	view, err := h.svc.CancelDeposit(ctx, sc, req.DepositId, in)
	if err != nil {
		return nil, err
	}
	return httpapi.CancelDeposit200JSONResponse(toDeposit(view)), nil
}

// ListDeposits implements UC-19's list.
func (h *Handler) ListDeposits(ctx context.Context, req httpapi.ListDepositsRequestObject) (httpapi.ListDepositsResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	var status *domain.DepositStatus
	if req.Params.Status != nil {
		st, err := parseEnum(depositStatusCode, *req.Params.Status, "status")
		if err != nil {
			return nil, err
		}
		status = &st
	}
	limit := 0
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	page, err := h.svc.Deposits(ctx, sc, status, req.Params.Cursor, limit)
	if err != nil {
		return nil, err
	}
	out := httpapi.DepositPage{Items: make([]httpapi.DepositItem, 0, len(page.Items)), NextCursor: page.NextCursor}
	for _, d := range page.Items {
		out.Items = append(out.Items, httpapi.DepositItem{
			Id: d.ID, Status: depositStatusCode[d.Status], Amount: int64(d.Amount), CustomerId: d.CustomerID,
			CustomerName: d.CustomerName, CustomerPhone: optional(d.CustomerPhone), SerialUnitId: d.SerialUnitID,
			Serial: d.Serial.String(), ProductName: d.ProductName, CreatedAt: d.CreatedAt, AppliedOrderId: d.AppliedOrderID,
		})
	}
	return httpapi.ListDeposits200JSONResponse(out), nil
}

// GetDepositSummary implements "Đang giữ cọc" (M6 plan Q2).
func (h *Handler) GetDepositSummary(ctx context.Context, _ httpapi.GetDepositSummaryRequestObject) (httpapi.GetDepositSummaryResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	s, err := h.svc.DepositSummary(ctx, sc)
	if err != nil {
		return nil, err
	}
	return httpapi.GetDepositSummary200JSONResponse{DepositCount: s.Count, Total: int64(s.Total)}, nil
}
