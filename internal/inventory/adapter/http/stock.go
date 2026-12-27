package http

import (
	"context"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"familyshop-hub/internal/inventory/app"
	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/platform/permission"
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
	withCost := permission.Can(sc, permission.CostView)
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
		if it.Serial != nil {
			s.Serial = &httpapi.StockSerial{InStock: it.Serial.InStock, Reserved: it.Serial.Reserved}
			if withCost {
				v := int64(it.Serial.Value)
				s.Serial.Value = &v
			}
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

var serialStatusCode = map[domain.SerialStatus]httpapi.SerialStatus{
	domain.SerialInStock: httpapi.INSTOCK, domain.SerialReserved: httpapi.RESERVED, domain.SerialSold: httpapi.SOLD,
	domain.SerialReturned: httpapi.RETURNED,
}

// toSerialUnit converts a unit. A unit cost of 0 for a viewer without
// cost.view is left out, like an average cost (M3 Q13).
func toSerialUnit(u domain.SerialUnitState, withCost bool) httpapi.SerialUnit {
	out := httpapi.SerialUnit{
		Id: u.ID, ProductId: u.ProductID, Serial: u.Serial.String(), Status: serialStatusCode[u.Status], ReceiptId: u.ReceiptID,
		SoldOrderId: u.SoldOrderID, SoldAt: u.SoldAt, ReservedDepositId: u.ReservedDepositID, CreatedAt: u.CreatedAt,
	}
	if withCost {
		c := int64(u.UnitCost)
		out.UnitCost = &c
	}
	if u.WarrantyUntil != nil {
		d := openapi_types.Date{Time: time.Date(u.WarrantyUntil.Year, u.WarrantyUntil.Month, u.WarrantyUntil.Day, 0, 0, 0, 0, time.UTC)}
		out.WarrantyUntil = &d
	}
	return out
}

// ListProductSerialUnits implements UC-18's list of units.
func (h *Handler) ListProductSerialUnits(ctx context.Context, req httpapi.ListProductSerialUnitsRequestObject) (httpapi.ListProductSerialUnitsResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	var status *domain.SerialStatus
	if req.Params.Status != nil {
		st, err := parseEnum(serialStatusCode, *req.Params.Status, "status")
		if err != nil {
			return nil, err
		}
		status = &st
	}
	units, err := h.svc.SerialUnits(ctx, sc, req.ProductId, status)
	if err != nil {
		return nil, err
	}
	withCost := permission.Can(sc, permission.CostView)
	out := make(httpapi.ListProductSerialUnits200JSONResponse, 0, len(units))
	for _, u := range units {
		out = append(out, toSerialUnit(u, withCost))
	}
	return out, nil
}

func toLookups(found []app.WarrantyLookup, withCost bool) []httpapi.WarrantyLookup {
	out := make([]httpapi.WarrantyLookup, 0, len(found))
	for _, w := range found {
		item := httpapi.WarrantyLookup{
			Unit: toSerialUnit(w.SerialUnitState, withCost), ProductName: w.ProductName, StoreId: w.StoreID,
			StoreName: w.StoreName, UnderWarranty: w.UnderWarranty,
		}
		if o := w.Order; o != nil {
			item.OrderNumber = &o.Number
			if o.CustomerName != "" {
				item.Customer = &httpapi.CustomerLabel{Name: o.CustomerName, Phone: nonEmpty(o.CustomerPhone)}
			}
		}
		if h := w.Hold; h != nil {
			amount := int64(h.Amount)
			item.DepositId, item.DepositAmount = &h.DepositID, &amount
			item.Customer = &httpapi.CustomerLabel{Name: h.CustomerName, Phone: nonEmpty(h.CustomerPhone)}
		}
		out = append(out, item)
	}
	return out
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// LookupSerialUnit implements UC-25 at the store.
func (h *Handler) LookupSerialUnit(ctx context.Context, req httpapi.LookupSerialUnitRequestObject) (httpapi.LookupSerialUnitResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	found, err := h.svc.LookupSerial(ctx, sc, req.Params.Serial, false)
	if err != nil {
		return nil, err
	}
	return httpapi.LookupSerialUnit200JSONResponse(toLookups(found, permission.Can(sc, permission.CostView))), nil
}

// LookupHouseholdSerialUnit implements UC-25 for the whole household.
func (h *Handler) LookupHouseholdSerialUnit(ctx context.Context, req httpapi.LookupHouseholdSerialUnitRequestObject) (httpapi.LookupHouseholdSerialUnitResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	found, err := h.svc.LookupSerial(ctx, sc, req.Params.Serial, true)
	if err != nil {
		return nil, err
	}
	return httpapi.LookupHouseholdSerialUnit200JSONResponse(toLookups(found, permission.Can(sc, permission.CostView))), nil
}
