package http

import (
	"context"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/httpapi"
)

// ListStock implements the stock screen of UC-15.
func (h *Handler) ListStock(ctx context.Context, req httpapi.ListStockRequestObject) (httpapi.ListStockResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	lowOnly := false
	if f := req.Params.Filter; f != nil {
		// The generated binding does not check enums.
		if !f.Valid() {
			return nil, kernel.NewValidationError(kernel.FieldError{Field: "filter", Message: "Giá trị không hợp lệ"})
		}
		lowOnly = *f == httpapi.Low
	}
	items, err := h.svc.ListStock(ctx, sc, lowOnly)
	if err != nil {
		return nil, err
	}
	out := make(httpapi.ListStock200JSONResponse, 0, len(items))
	for _, it := range items {
		s := httpapi.StockItem{
			ProductId: it.ProductID, Name: it.Name, Unit: it.Unit, CategoryId: it.CategoryID, Active: it.Active,
			OnHand: it.OnHand.String(), Low: it.Low(),
		}
		if it.MinStock != nil {
			m := it.MinStock.String()
			s.MinStock = &m
		}
		if it.AvgCost != nil {
			c := int64(*it.AvgCost)
			s.AvgCost = &c
		}
		out = append(out, s)
	}
	return out, nil
}

// GetStockSummary implements the low-stock card of UC-15.
func (h *Handler) GetStockSummary(ctx context.Context, _ httpapi.GetStockSummaryRequestObject) (httpapi.GetStockSummaryResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	n, err := h.svc.LowStockSummary(ctx, sc)
	if err != nil {
		return nil, err
	}
	return httpapi.GetStockSummary200JSONResponse{LowStockCount: n}, nil
}
