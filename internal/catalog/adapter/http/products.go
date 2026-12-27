package http

import (
	"context"

	"familyshop-hub/internal/catalog/app"
	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/platform/httpapi"
)

func toProduct(p domain.ProductState) httpapi.Product {
	i := p.Info
	out := httpapi.Product{
		Id: p.ID, CategoryId: i.CategoryID, Name: i.Name, Unit: i.Unit, SellPrice: int64(i.SellPrice),
		IsSellable: i.IsSellable, StockTracking: trackingCode[p.StockTracking], Attributes: httpapi.ProductAttributes(i.Attributes),
		Status: statusCode[p.Status], HasTransactions: p.HasTransactions, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
	if out.Attributes == nil {
		out.Attributes = httpapi.ProductAttributes{}
	}
	if i.SKU != "" {
		out.Sku = &i.SKU
	}
	if i.MinStock != nil {
		s := i.MinStock.String()
		out.MinStock = &s
	}
	out.WarrantyMonths = i.WarrantyMonths
	return out
}

// productInput converts the form; absent optional fields are empty.
func productInput(b *httpapi.ProductInput) (domain.StockTracking, domain.ProductInput, error) {
	tracking, err := parseEnum(trackingCode, b.StockTracking, "stockTracking")
	if err != nil {
		return 0, domain.ProductInput{}, err
	}
	in := domain.ProductInput{
		CategoryID: b.CategoryId, Name: b.Name, Unit: b.Unit, SellPrice: b.SellPrice, IsSellable: b.IsSellable,
	}
	if b.Sku != nil {
		in.SKU = *b.Sku
	}
	if b.MinStock != nil {
		in.MinStock = *b.MinStock
	}
	if b.Attributes != nil {
		in.Attributes = domain.Attributes(*b.Attributes)
	}
	in.WarrantyMonths = b.WarrantyMonths
	return tracking, in, nil
}

// ListProductAttributes implements UC-09.
func (h *Handler) ListProductAttributes(ctx context.Context, _ httpapi.ListProductAttributesRequestObject) (httpapi.ListProductAttributesResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	defs, err := h.svc.ProductAttributes(ctx, sc)
	if err != nil {
		return nil, err
	}
	out := httpapi.ListProductAttributes200JSONResponse{}
	for _, d := range defs {
		opts := d.Options
		if opts == nil {
			opts = []string{}
		}
		out = append(out, httpapi.AttributeDefinition{
			Key: d.Key, Label: d.Label, Type: httpapi.AttributeDefinitionType(d.Type), Required: d.Required,
			Options: opts, Deprecated: d.Deprecated,
		})
	}
	return out, nil
}

// ListProducts implements UC-09.
func (h *Handler) ListProducts(ctx context.Context, req httpapi.ListProductsRequestObject) (httpapi.ListProductsResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	p := req.Params
	f := app.ProductFilter{CategoryID: p.CategoryId, Uncategorised: p.Uncategorised, IsSellable: p.Sellable}
	if p.Q != nil {
		f.Query = *p.Q
	}
	if p.Status != nil {
		s, err := parseEnum(statusCode, *p.Status, "status")
		if err != nil {
			return nil, err
		}
		f.Status = &s
	}
	if p.StockTracking != nil {
		t, err := parseEnum(trackingCode, *p.StockTracking, "stockTracking")
		if err != nil {
			return nil, err
		}
		f.StockTracking = &t
	}
	products, err := h.svc.Products(ctx, sc, f)
	if err != nil {
		return nil, err
	}
	out := httpapi.ListProducts200JSONResponse{}
	for _, pr := range products {
		out = append(out, toProduct(pr))
	}
	return out, nil
}

// GetProduct implements UC-09.
func (h *Handler) GetProduct(ctx context.Context, req httpapi.GetProductRequestObject) (httpapi.GetProductResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	p, err := h.svc.Product(ctx, sc, req.ProductId)
	if err != nil {
		return nil, err
	}
	return httpapi.GetProduct200JSONResponse(toProduct(p)), nil
}

// CreateProduct implements UC-09.
func (h *Handler) CreateProduct(ctx context.Context, req httpapi.CreateProductRequestObject) (httpapi.CreateProductResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	tracking, in, err := productInput(req.Body)
	if err != nil {
		return nil, err
	}
	p, err := h.svc.CreateProduct(ctx, sc, tracking, in)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateProduct201JSONResponse(toProduct(p)), nil
}

// UpdateProduct implements UC-09.
func (h *Handler) UpdateProduct(ctx context.Context, req httpapi.UpdateProductRequestObject) (httpapi.UpdateProductResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	tracking, in, err := productInput(req.Body)
	if err != nil {
		return nil, err
	}
	p, err := h.svc.UpdateProduct(ctx, sc, req.ProductId, tracking, in)
	if err != nil {
		return nil, err
	}
	return httpapi.UpdateProduct200JSONResponse(toProduct(p)), nil
}

// DeleteProduct implements UC-09, BR-06.
func (h *Handler) DeleteProduct(ctx context.Context, req httpapi.DeleteProductRequestObject) (httpapi.DeleteProductResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteProduct(ctx, sc, req.ProductId); err != nil {
		return nil, err
	}
	return httpapi.DeleteProduct204Response{}, nil
}

// DiscontinueProduct implements UC-09.
func (h *Handler) DiscontinueProduct(ctx context.Context, req httpapi.DiscontinueProductRequestObject) (httpapi.DiscontinueProductResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	p, err := h.svc.DiscontinueProduct(ctx, sc, req.ProductId)
	if err != nil {
		return nil, err
	}
	return httpapi.DiscontinueProduct200JSONResponse(toProduct(p)), nil
}

// ReactivateProduct implements UC-09.
func (h *Handler) ReactivateProduct(ctx context.Context, req httpapi.ReactivateProductRequestObject) (httpapi.ReactivateProductResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	p, err := h.svc.ReactivateProduct(ctx, sc, req.ProductId)
	if err != nil {
		return nil, err
	}
	return httpapi.ReactivateProduct200JSONResponse(toProduct(p)), nil
}
