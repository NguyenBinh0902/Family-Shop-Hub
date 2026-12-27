package http

import (
	"context"

	"familyshop-hub/internal/inventory/app"
	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/platform/httpapi"
)

func toSummary(v app.ReceiptView) httpapi.PurchaseReceiptSummary {
	return httpapi.PurchaseReceiptSummary{
		Id: v.ID, SupplierId: v.SupplierID, SupplierName: optional(v.SupplierName), ReceivedAt: v.ReceivedAt,
		CreatedBy: v.CreatedBy, Note: v.Note, Total: int64(v.Total), PaymentMethod: paymentCode[v.PaymentMethod],
		PaymentAccountId: v.PaymentAccountID,
	}
}

func toReceipt(v app.ReceiptView) httpapi.PurchaseReceipt {
	s := toSummary(v)
	out := httpapi.PurchaseReceipt{
		Id: s.Id, SupplierId: s.SupplierId, SupplierName: s.SupplierName, ReceivedAt: s.ReceivedAt, CreatedBy: s.CreatedBy,
		Note: s.Note, Total: s.Total, PaymentMethod: s.PaymentMethod, PaymentAccountId: s.PaymentAccountId,
		Lines: make([]httpapi.PurchaseReceiptLine, 0, len(v.Lines)),
	}
	for i, l := range v.Lines {
		line := httpapi.PurchaseReceiptLine{
			LineNo: l.LineNo, ProductId: l.ProductID, ProductName: v.Products[i].Name, Unit: v.Products[i].Unit,
			Quantity: l.Quantity.String(), UnitCost: int64(l.UnitCost), LineTotal: int64(l.LineTotal),
		}
		if l.IsSerial() {
			serials := make([]httpapi.ReceiptSerial, 0, len(l.Serials))
			for _, u := range l.Serials {
				serials = append(serials, httpapi.ReceiptSerial{Serial: u.Serial.String(), UnitCost: int64(u.UnitCost)})
			}
			line.Serials = &serials
		}
		out.Lines = append(out.Lines, line)
	}
	return out
}

// CreatePurchaseReceipt implements UC-12: 201 for a new receipt, 200 when
// the id was already recorded (Q7).
func (h *Handler) CreatePurchaseReceipt(ctx context.Context, req httpapi.CreatePurchaseReceiptRequestObject) (httpapi.CreatePurchaseReceiptResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	method, err := parseEnum(paymentCode, b.PaymentMethod, "paymentMethod")
	if err != nil {
		return nil, err
	}
	in := domain.ReceiptInput{SupplierID: b.SupplierId, Note: text(b.Note), PaymentMethod: method, PaymentAccountID: b.PaymentAccountId}
	for _, l := range b.Lines {
		line := domain.ReceiptLineInput{ProductID: l.ProductId}
		if l.Quantity != nil {
			line.Quantity = *l.Quantity
		}
		if l.LineTotal != nil {
			line.LineTotal = *l.LineTotal
		}
		if l.Serials != nil { // even empty: a serial line without units (UC-13)
			line.Serials = make([]domain.SerialInput, 0, len(*l.Serials))
			for _, u := range *l.Serials {
				line.Serials = append(line.Serials, domain.SerialInput{Serial: u.Serial, UnitCost: u.UnitCost})
			}
		}
		in.Lines = append(in.Lines, line)
	}
	view, created, err := h.svc.ReceiveStock(ctx, sc, b.Id, in)
	if err != nil {
		return nil, err
	}
	if created {
		return httpapi.CreatePurchaseReceipt201JSONResponse(toReceipt(view)), nil
	}
	return httpapi.CreatePurchaseReceipt200JSONResponse(toReceipt(view)), nil
}

// ListPurchaseReceipts implements the receipt history of UC-12.
func (h *Handler) ListPurchaseReceipts(ctx context.Context, req httpapi.ListPurchaseReceiptsRequestObject) (httpapi.ListPurchaseReceiptsResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	var limit int
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	page, err := h.svc.Receipts(ctx, sc, req.Params.Cursor, limit)
	if err != nil {
		return nil, err
	}
	out := httpapi.ListPurchaseReceipts200JSONResponse{
		Items: make([]httpapi.PurchaseReceiptSummary, 0, len(page.Items)), NextCursor: page.NextCursor,
	}
	for _, v := range page.Items {
		out.Items = append(out.Items, toSummary(v))
	}
	return out, nil
}

// GetPurchaseReceipt implements the receipt detail of UC-12.
func (h *Handler) GetPurchaseReceipt(ctx context.Context, req httpapi.GetPurchaseReceiptRequestObject) (httpapi.GetPurchaseReceiptResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	view, err := h.svc.Receipt(ctx, sc, req.ReceiptId)
	if err != nil {
		return nil, err
	}
	return httpapi.GetPurchaseReceipt200JSONResponse(toReceipt(view)), nil
}

var serialResultCode = map[app.SerialResult]httpapi.SerialCheckResult{
	app.SerialFree: httpapi.FREE, app.SerialInvalid: httpapi.INVALID, app.SerialTaken: httpapi.TAKEN,
	app.SerialSoldBefore: httpapi.SOLDBEFORE,
}

// CheckSerialUnits implements the receipt form's check (UC-13).
func (h *Handler) CheckSerialUnits(ctx context.Context, req httpapi.CheckSerialUnitsRequestObject) (httpapi.CheckSerialUnitsResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	checks, err := h.svc.CheckSerials(ctx, sc, req.Body.Serials)
	if err != nil {
		return nil, err
	}
	out := make(httpapi.CheckSerialUnits200JSONResponse, 0, len(checks))
	for _, c := range checks {
		item := httpapi.SerialCheck{Input: c.Input, Result: serialResultCode[c.Result]}
		if c.Serial != "" {
			s := c.Serial.String()
			item.Serial = &s
		}
		if c.Result == app.SerialTaken {
			item.HereNow = &c.HereNow
		}
		out = append(out, item)
	}
	return out, nil
}
