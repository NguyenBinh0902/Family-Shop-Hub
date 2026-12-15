// Package http adapts the catalog use cases to the generated API.
package http

import (
	"context"

	"familyshop-hub/internal/catalog/app"
	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/platform/tenant"
)

// Handler serves the catalog endpoints.
type Handler struct{ svc *app.Service }

// NewHandler returns a Handler.
func NewHandler(svc *app.Service) *Handler { return &Handler{svc} }

type wiringError string

func (e wiringError) Error() string { return string(e) }

func scope(ctx context.Context) (tenant.Scope, error) {
	s, ok := tenant.ScopeFrom(ctx)
	if !ok {
		return tenant.Scope{}, wiringError("catalog http: route without tenant scope")
	}
	return s, nil
}

// API codes of the domain enums, both ways.
var (
	trackingCode = map[domain.StockTracking]httpapi.StockTracking{
		domain.StockTrackingNone:     httpapi.StockTrackingNONE,
		domain.StockTrackingQuantity: httpapi.StockTrackingQUANTITY,
		domain.StockTrackingSerial:   httpapi.StockTrackingSERIAL,
	}
	statusCode = map[domain.ProductStatus]httpapi.ProductStatus{
		domain.ProductStatusActive:       httpapi.ProductStatusACTIVE,
		domain.ProductStatusDiscontinued: httpapi.ProductStatusDISCONTINUED,
	}
)

// parseEnum maps an API code back to its domain value. The generated
// binding does not check enums, so an unknown code is a field error here.
func parseEnum[K comparable, V comparable](m map[K]V, v V, field string) (K, error) {
	for k, code := range m {
		if code == v {
			return k, nil
		}
	}
	var zero K
	return zero, kernel.NewValidationError(kernel.FieldError{Field: field, Message: "Giá trị không hợp lệ"})
}
