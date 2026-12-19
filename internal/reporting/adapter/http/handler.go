// Package http adapts the reporting use cases to the generated API.
package http

import (
	"context"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/platform/tenant"
	"familyshop-hub/internal/reporting/app"
)

// Handler serves the reporting endpoints.
type Handler struct{ svc *app.Service }

// NewHandler returns a Handler.
func NewHandler(svc *app.Service) *Handler { return &Handler{svc} }

type wiringError string

func (e wiringError) Error() string { return string(e) }

var scopeCode = map[app.Scope]httpapi.SalesTodayScope{
	app.ScopeStore: httpapi.STORE,
	app.ScopeMine:  httpapi.MINE,
}

// GetSalesToday serves the home page's figure of the day (Q6, Q18).
func (h *Handler) GetSalesToday(ctx context.Context, _ httpapi.GetSalesTodayRequestObject) (httpapi.GetSalesTodayResponseObject, error) {
	sc, ok := tenant.ScopeFrom(ctx)
	if !ok {
		return nil, wiringError("reporting http: route without tenant scope")
	}
	t, err := h.svc.SalesToday(ctx, sc)
	if err != nil {
		return nil, err
	}
	return httpapi.GetSalesToday200JSONResponse{
		Scope:          scopeCode[t.Scope],
		BusinessDate:   openapi_types.Date{Time: time.Date(t.Day.Year, t.Day.Month, t.Day.Day, 0, 0, 0, 0, time.UTC)},
		OrderCount:     t.OrderCount,
		CancelledCount: t.CancelledCount,
		Revenue:        int64(t.Revenue),
	}, nil
}
