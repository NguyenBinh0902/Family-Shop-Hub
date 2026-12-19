package http

import (
	"context"

	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/sales/domain"
)

var trackingCode = map[domain.StockTracking]httpapi.StockTracking{
	domain.TrackingNone:     httpapi.StockTrackingNONE,
	domain.TrackingQuantity: httpapi.StockTrackingQUANTITY,
	domain.TrackingSerial:   httpapi.StockTrackingSERIAL,
}

// GetPosCatalog serves the till (UC-16, M4 plan Q17).
func (h *Handler) GetPosCatalog(ctx context.Context, _ httpapi.GetPosCatalogRequestObject) (httpapi.GetPosCatalogResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	c, err := h.svc.PosCatalog(ctx, sc)
	if err != nil {
		return nil, err
	}
	out := httpapi.GetPosCatalog200JSONResponse{
		Categories:         make([]httpapi.PosCategory, 0, len(c.Categories)),
		Products:           make([]httpapi.PosProduct, 0, len(c.Products)),
		Accounts:           make([]httpapi.PosAccount, 0, len(c.Accounts)),
		AllowNegativeStock: c.AllowNegativeStock,
		MaxDiscountPercent: c.MaxDiscountPercent,
	}
	for _, cat := range c.Categories {
		out.Categories = append(out.Categories, httpapi.PosCategory{Id: cat.ID, Name: cat.Name})
	}
	for _, p := range c.Products {
		item := httpapi.PosProduct{
			Id: p.ID, Name: p.Name, Unit: p.Unit, SellPrice: int64(p.SellPrice), CategoryId: p.CategoryID,
			StockTracking: trackingCode[p.Tracking],
		}
		if p.OnHand != nil {
			q := p.OnHand.String()
			item.OnHand = &q
		}
		out.Products = append(out.Products, item)
	}
	for _, a := range c.Accounts {
		acc := httpapi.PosAccount{Id: a.ID, Method: paymentCode[a.Method], Name: a.Name}
		if a.Last4 != "" {
			acc.Last4 = &a.Last4
		}
		out.Accounts = append(out.Accounts, acc)
	}
	return out, nil
}
