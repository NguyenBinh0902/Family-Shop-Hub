// Package http adapts the inventory use cases to the generated API.
package http

import (
	"context"

	"familyshop-hub/internal/inventory/app"
	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/platform/tenant"
)

// Handler serves the inventory endpoints.
type Handler struct{ svc *app.Service }

// NewHandler returns a Handler.
func NewHandler(svc *app.Service) *Handler { return &Handler{svc} }

type wiringError string

func (e wiringError) Error() string { return string(e) }

func scope(ctx context.Context) (tenant.Scope, error) {
	s, ok := tenant.ScopeFrom(ctx)
	if !ok {
		return tenant.Scope{}, wiringError("inventory http: route without tenant scope")
	}
	return s, nil
}

var paymentCode = map[domain.PaymentMethod]httpapi.PaymentMethod{
	domain.PaymentCash:         httpapi.PaymentMethodCASH,
	domain.PaymentBankTransfer: httpapi.PaymentMethodBANKTRANSFER,
	domain.PaymentEWallet:      httpapi.PaymentMethodEWALLET,
}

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

func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
