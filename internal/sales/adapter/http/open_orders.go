package http

import (
	"context"

	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/sales/app"
	"familyshop-hub/internal/sales/domain"
)

func toTable(t domain.DiningTable, order *app.TableOrder) httpapi.DiningTable {
	out := httpapi.DiningTable{Id: t.ID, Name: t.Name, SortOrder: t.SortOrder, Status: httpapi.SettingStatusACTIVE}
	if t.Status == domain.TableArchived {
		out.Status = httpapi.SettingStatusARCHIVED
	}
	if order != nil {
		out.OpenOrder = &httpapi.TableOpenOrder{Id: order.ID, Version: order.Version, OpenedAt: order.OpenedAt,
			Total: int64(order.Total)}
	}
	return out
}

// ListTables implements the table screen of UC-17.
func (h *Handler) ListTables(ctx context.Context, req httpapi.ListTablesRequestObject) (httpapi.ListTablesResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	tables, err := h.svc.Tables(ctx, sc, req.Params.IncludeArchived != nil && *req.Params.IncludeArchived)
	if err != nil {
		return nil, err
	}
	out := make(httpapi.ListTables200JSONResponse, 0, len(tables))
	for _, t := range tables {
		out = append(out, toTable(t.DiningTable, t.Order))
	}
	return out, nil
}

// CreateTable implements UC-17 (M7 plan Q10).
func (h *Handler) CreateTable(ctx context.Context, req httpapi.CreateTableRequestObject) (httpapi.CreateTableResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	t, err := h.svc.CreateTable(ctx, sc, req.Body.Name)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateTable201JSONResponse(toTable(t, nil)), nil
}

// UpdateTable implements UC-17 (M7 plan Q10).
func (h *Handler) UpdateTable(ctx context.Context, req httpapi.UpdateTableRequestObject) (httpapi.UpdateTableResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	t, err := h.svc.UpdateTable(ctx, sc, req.TableId, app.TablePatch{Name: req.Body.Name, SortOrder: req.Body.SortOrder,
		Archived: req.Body.Archived})
	if err != nil {
		return nil, err
	}
	return httpapi.UpdateTable200JSONResponse(toTable(t, nil)), nil
}

func toOpenOrder(v app.OpenOrderView) httpapi.OpenOrder {
	out := httpapi.OpenOrder{Id: v.ID, TableId: v.TableID, TableName: optional(v.TableName), CustomerId: v.CustomerID,
		Note: v.Note, Version: v.Version, Total: int64(v.Total()), CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt,
		UpdatedAt: v.UpdatedAt, Lines: make([]httpapi.OpenOrderLine, 0, len(v.Lines))}
	for _, l := range v.Lines {
		out.Lines = append(out.Lines, httpapi.OpenOrderLine{LineNo: l.LineNo, ProductId: l.ProductID,
			ProductName: l.ProductName, Unit: l.Unit, Quantity: l.Quantity.String(), UnitPrice: int64(l.UnitPrice),
			LineTotal: int64(l.Total()), Options: lineOptions(l.Options)})
	}
	return out
}

func toOpenLines(lines []httpapi.OpenOrderLineInput) []domain.OpenLineInput {
	out := make([]domain.OpenLineInput, 0, len(lines))
	for _, l := range lines {
		out = append(out, domain.OpenLineInput{LineNo: l.LineNo, ProductID: l.ProductId, Quantity: l.Quantity,
			UnitPrice: l.UnitPrice, OptionIDs: deref(l.OptionIds)})
	}
	return out
}

// ListOpenOrders implements UC-17.
func (h *Handler) ListOpenOrders(ctx context.Context, _ httpapi.ListOpenOrdersRequestObject) (httpapi.ListOpenOrdersResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.OpenOrders(ctx, sc)
	if err != nil {
		return nil, err
	}
	out := make(httpapi.ListOpenOrders200JSONResponse, 0, len(list))
	for _, o := range list {
		out = append(out, httpapi.OpenOrderSummary{Id: o.ID, TableId: o.TableID, TableName: optional(o.TableName),
			Version: o.Version, LineCount: o.LineCount, Total: int64(o.Total), CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt})
	}
	return out, nil
}

// CreateOpenOrder implements UC-17 (M7 plan Q11).
func (h *Handler) CreateOpenOrder(ctx context.Context, req httpapi.CreateOpenOrderRequestObject) (httpapi.CreateOpenOrderResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	v, created, err := h.svc.CreateOpenOrder(ctx, sc, b.Id, b.TableId,
		app.OpenOrderInput{Lines: toOpenLines(b.Lines), CustomerID: b.CustomerId, Note: text(b.Note)})
	if err != nil {
		return nil, err
	}
	if created {
		return httpapi.CreateOpenOrder201JSONResponse(toOpenOrder(v)), nil
	}
	return httpapi.CreateOpenOrder200JSONResponse(toOpenOrder(v)), nil
}

// GetOpenOrder implements UC-17.
func (h *Handler) GetOpenOrder(ctx context.Context, req httpapi.GetOpenOrderRequestObject) (httpapi.GetOpenOrderResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.OpenOrder(ctx, sc, req.OrderId)
	if err != nil {
		return nil, err
	}
	return httpapi.GetOpenOrder200JSONResponse(toOpenOrder(v)), nil
}

// UpdateOpenOrder implements UC-17 (BR-35).
func (h *Handler) UpdateOpenOrder(ctx context.Context, req httpapi.UpdateOpenOrderRequestObject) (httpapi.UpdateOpenOrderResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	v, err := h.svc.UpdateOpenOrder(ctx, sc, req.OrderId, b.Version,
		app.OpenOrderInput{Lines: toOpenLines(b.Lines), CustomerID: b.CustomerId, Note: text(b.Note)})
	if err != nil {
		return nil, err
	}
	return httpapi.UpdateOpenOrder200JSONResponse(toOpenOrder(v)), nil
}

// DeleteOpenOrder implements UC-17.
func (h *Handler) DeleteOpenOrder(ctx context.Context, req httpapi.DeleteOpenOrderRequestObject) (httpapi.DeleteOpenOrderResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteOpenOrder(ctx, sc, req.OrderId, req.Params.Version); err != nil {
		return nil, err
	}
	return httpapi.DeleteOpenOrder204Response{}, nil
}

// MoveOpenOrder implements UC-17.
func (h *Handler) MoveOpenOrder(ctx context.Context, req httpapi.MoveOpenOrderRequestObject) (httpapi.MoveOpenOrderResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.MoveOpenOrder(ctx, sc, req.OrderId, req.Body.Version, req.Body.TableId)
	if err != nil {
		return nil, err
	}
	return httpapi.MoveOpenOrder200JSONResponse(toOpenOrder(v)), nil
}

// MergeOpenOrder implements UC-17.
func (h *Handler) MergeOpenOrder(ctx context.Context, req httpapi.MergeOpenOrderRequestObject) (httpapi.MergeOpenOrderResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	v, err := h.svc.MergeOpenOrder(ctx, sc, req.OrderId, b.Version, b.SourceOrderId, b.SourceVersion)
	if err != nil {
		return nil, err
	}
	return httpapi.MergeOpenOrder200JSONResponse(toOpenOrder(v)), nil
}

// SplitOpenOrder implements UC-17 (M7 plan Q4).
func (h *Handler) SplitOpenOrder(ctx context.Context, req httpapi.SplitOpenOrderRequestObject) (httpapi.SplitOpenOrderResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	parts := make([]domain.SplitPart, 0, len(b.Lines))
	for _, l := range b.Lines {
		parts = append(parts, domain.SplitPart{LineNo: l.LineNo, Quantity: l.Quantity})
	}
	order, split, err := h.svc.SplitOpenOrder(ctx, sc, req.OrderId, b.Version, b.NewOrderId, parts)
	if err != nil {
		return nil, err
	}
	return httpapi.SplitOpenOrder201JSONResponse{Order: toOpenOrder(order), Split: toOpenOrder(split)}, nil
}

// CompleteOpenOrder implements UC-17 (ADR-0006).
func (h *Handler) CompleteOpenOrder(ctx context.Context, req httpapi.CompleteOpenOrderRequestObject) (httpapi.CompleteOpenOrderResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	in, err := toOrderInput(httpapi.OrderInput{CustomerId: b.CustomerId, Note: b.Note, Discount: b.Discount, Payments: b.Payments})
	if err != nil {
		return nil, err
	}
	v, created, err := h.svc.CompleteOpenOrder(ctx, sc, req.OrderId, b.Version, in)
	if err != nil {
		return nil, err
	}
	if created {
		return httpapi.CompleteOpenOrder201JSONResponse(toOrder(v)), nil
	}
	return httpapi.CompleteOpenOrder200JSONResponse(toOrder(v)), nil
}
