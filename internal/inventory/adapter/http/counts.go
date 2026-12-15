package http

import (
	"context"

	"familyshop-hub/internal/inventory/app"
	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/platform/httpapi"
)

func toCountSummary(v app.StockCountView) httpapi.StockCountSummary {
	return httpapi.StockCountSummary{Id: v.ID, CountedAt: v.CountedAt, CreatedBy: v.CreatedBy, Reason: v.Reason}
}

func toCount(v app.StockCountView) httpapi.StockCount {
	out := httpapi.StockCount{
		Id: v.ID, CountedAt: v.CountedAt, CreatedBy: v.CreatedBy, Reason: v.Reason,
		Lines: make([]httpapi.StockCountLine, 0, len(v.Lines)),
	}
	for i, l := range v.Lines {
		out.Lines = append(out.Lines, httpapi.StockCountLine{
			ProductId: l.ProductID, ProductName: v.Products[i].Name, Unit: v.Products[i].Unit,
			SystemQty: l.SystemQty.String(), CountedQty: l.CountedQty.String(), Delta: l.Delta.String(),
		})
	}
	return out
}

// CreateStockCount implements UC-14: 201 for a new count, 200 when the id
// was already recorded (Q7), 409 STOCK_CHANGED when stock moved since the
// count was opened (Q6).
func (h *Handler) CreateStockCount(ctx context.Context, req httpapi.CreateStockCountRequestObject) (httpapi.CreateStockCountResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	in := app.CountInput{Reason: b.Reason}
	for _, l := range b.Lines {
		in.Lines = append(in.Lines, domain.CountLineInput{ProductID: l.ProductId, Counted: l.CountedQty, ExpectedSystem: l.ExpectedSystemQty})
	}
	view, created, err := h.svc.CountStock(ctx, sc, b.Id, in)
	if err != nil {
		return nil, err
	}
	if created {
		return httpapi.CreateStockCount201JSONResponse(toCount(view)), nil
	}
	return httpapi.CreateStockCount200JSONResponse(toCount(view)), nil
}

// ListStockCounts implements the count history of UC-14.
func (h *Handler) ListStockCounts(ctx context.Context, req httpapi.ListStockCountsRequestObject) (httpapi.ListStockCountsResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	var limit int
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	page, err := h.svc.StockCounts(ctx, sc, req.Params.Cursor, limit)
	if err != nil {
		return nil, err
	}
	out := httpapi.ListStockCounts200JSONResponse{
		Items: make([]httpapi.StockCountSummary, 0, len(page.Items)), NextCursor: page.NextCursor,
	}
	for _, v := range page.Items {
		out.Items = append(out.Items, toCountSummary(v))
	}
	return out, nil
}

// GetStockCount implements the count detail of UC-14.
func (h *Handler) GetStockCount(ctx context.Context, req httpapi.GetStockCountRequestObject) (httpapi.GetStockCountResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	view, err := h.svc.StockCount(ctx, sc, req.CountId)
	if err != nil {
		return nil, err
	}
	return httpapi.GetStockCount200JSONResponse(toCount(view)), nil
}
