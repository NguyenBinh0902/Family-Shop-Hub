// Package http adapts the sales use cases to the generated API.
package http

import (
	"context"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/platform/tenant"
	"familyshop-hub/internal/sales/app"
	"familyshop-hub/internal/sales/domain"
)

// Handler serves the sales endpoints.
type Handler struct{ svc *app.Service }

// NewHandler returns a Handler.
func NewHandler(svc *app.Service) *Handler { return &Handler{svc} }

type wiringError string

func (e wiringError) Error() string { return string(e) }

func scope(ctx context.Context) (tenant.Scope, error) {
	s, ok := tenant.ScopeFrom(ctx)
	if !ok {
		return tenant.Scope{}, wiringError("sales http: route without tenant scope")
	}
	return s, nil
}

var (
	paymentCode = map[domain.PaymentMethod]httpapi.SalePaymentMethod{
		domain.PaymentCash:         httpapi.SalePaymentMethodCASH,
		domain.PaymentBankTransfer: httpapi.SalePaymentMethodBANKTRANSFER,
		domain.PaymentEWallet:      httpapi.SalePaymentMethodEWALLET,
		domain.PaymentDebt:         httpapi.SalePaymentMethodDEBT,
		domain.PaymentDeposit:      httpapi.SalePaymentMethodDEPOSIT,
	}
	discountCode = map[domain.DiscountType]httpapi.DiscountType{
		domain.DiscountNone:    httpapi.DiscountTypeNONE,
		domain.DiscountAmount:  httpapi.DiscountTypeAMOUNT,
		domain.DiscountPercent: httpapi.DiscountTypePERCENT,
	}
	statusCode = map[domain.Status]httpapi.OrderStatus{
		domain.StatusOpen:      httpapi.OrderStatusOPEN,
		domain.StatusCompleted: httpapi.OrderStatusCOMPLETED,
		domain.StatusCancelled: httpapi.OrderStatusCANCELLED,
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

func date(d kernel.Date) openapi_types.Date {
	return openapi_types.Date{Time: time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)}
}

// deref returns the elements of an optional list; nil when it is absent.
func deref[T any](p *[]T) []T {
	if p == nil {
		return nil
	}
	return *p
}
