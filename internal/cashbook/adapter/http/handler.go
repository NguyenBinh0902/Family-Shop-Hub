// Package http adapts the cashbook use cases to the generated API.
package http

import (
	"context"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"familyshop-hub/internal/cashbook/app"
	"familyshop-hub/internal/cashbook/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/platform/tenant"
)

// Handler serves the cashbook endpoints.
type Handler struct{ svc *app.Service }

// NewHandler returns a Handler.
func NewHandler(svc *app.Service) *Handler { return &Handler{svc} }

type wiringError string

func (e wiringError) Error() string { return string(e) }

func scope(ctx context.Context) (tenant.Scope, error) {
	s, ok := tenant.ScopeFrom(ctx)
	if !ok {
		return tenant.Scope{}, wiringError("cashbook http: route without tenant scope")
	}
	return s, nil
}

var (
	directionCode = map[domain.Direction]httpapi.CashDirection{
		domain.DirectionIncome: httpapi.INCOME, domain.DirectionExpense: httpapi.EXPENSE,
	}
	methodCode = map[domain.Method]httpapi.CollectionMethod{
		domain.MethodCash: httpapi.CollectionMethodCASH, domain.MethodBankTransfer: httpapi.CollectionMethodBANKTRANSFER,
		domain.MethodEWallet: httpapi.CollectionMethodEWALLET,
	}
	sourceCode = map[domain.Source]httpapi.CashSource{domain.SourceManual: httpapi.MANUAL, domain.SourceSystem: httpapi.SYSTEM}
)

// lookup returns the value a code names; an unknown code is the zero value,
// which the form check reports on its field.
func lookup[K comparable, C comparable](codes map[K]C, code C) K {
	for k, c := range codes {
		if c == code {
			return k
		}
	}
	var zero K
	return zero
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

func toEntry(v app.EntryView) httpapi.CashEntry {
	out := httpapi.CashEntry{
		Id: v.ID, Direction: directionCode[v.Direction], Category: httpapi.CashCategory(v.Category), Amount: int64(v.Amount),
		Method: methodCode[v.Method], AccountId: v.AccountID, OccurredOn: date(v.OccurredOn), Note: v.Note,
		Source: sourceCode[v.Source], RefType: optional(v.RefType), RefId: v.RefID, AdjustsEntryId: v.AdjustsEntryID,
		CreatedBy: v.CreatedBy, CreatedByName: v.CreatedByName, CreatedAt: v.CreatedAt,
	}
	if v.AccountID != nil {
		out.AccountName, out.AccountLast4 = optional(v.Account.Name), optional(v.Account.Last4)
	}
	return out
}

func toDetail(d app.EntryDetail) httpapi.CashEntryDetail {
	out := httpapi.CashEntryDetail{Entry: toEntry(d.Entry), Adjustments: make([]httpapi.CashEntry, 0, len(d.Adjustments)),
		Total: int64(d.Total), Adjustable: d.Adjustable}
	for _, a := range d.Adjustments {
		out.Adjustments = append(out.Adjustments, toEntry(a))
	}
	return out
}

// CreateCashEntry implements UC-26: 201 for a new entry, 200 when the same
// one was already recorded with this id (BR-17).
func (h *Handler) CreateCashEntry(ctx context.Context, req httpapi.CreateCashEntryRequestObject) (httpapi.CreateCashEntryResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	in := domain.ManualEntryInput{
		Direction: lookup(directionCode, b.Direction), Category: domain.Category(b.Category), Amount: b.Amount,
		Method: lookup(methodCode, b.Method), AccountID: b.AccountId, OccurredOn: b.OccurredOn.String(),
	}
	if b.Note != nil {
		in.Note = *b.Note
	}
	v, created, err := h.svc.CreateEntry(ctx, sc, b.Id, in)
	if err != nil {
		return nil, err
	}
	if created {
		return httpapi.CreateCashEntry201JSONResponse(toEntry(v)), nil
	}
	return httpapi.CreateCashEntry200JSONResponse(toEntry(v)), nil
}

// AdjustCashEntry implements the adjustment of UC-26 (M5 plan Q4).
func (h *Handler) AdjustCashEntry(ctx context.Context, req httpapi.AdjustCashEntryRequestObject) (httpapi.AdjustCashEntryResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	d, created, err := h.svc.AdjustEntry(ctx, sc, req.EntryId, b.Id, domain.AdjustmentInput{Amount: b.Amount, Reason: b.Reason})
	if err != nil {
		return nil, err
	}
	if created {
		return httpapi.AdjustCashEntry201JSONResponse(toDetail(d)), nil
	}
	return httpapi.AdjustCashEntry200JSONResponse(toDetail(d)), nil
}

// GetCashEntry serves an entry with its adjustments.
func (h *Handler) GetCashEntry(ctx context.Context, req httpapi.GetCashEntryRequestObject) (httpapi.GetCashEntryResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	d, err := h.svc.Entry(ctx, sc, req.EntryId)
	if err != nil {
		return nil, err
	}
	return httpapi.GetCashEntry200JSONResponse(toDetail(d)), nil
}

// ListCashEntries serves the cash book (UC-26, M5 plan Q12).
func (h *Handler) ListCashEntries(ctx context.Context, req httpapi.ListCashEntriesRequestObject) (httpapi.ListCashEntriesResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	p := req.Params
	q := app.BookQuery{Cursor: p.Cursor}
	if p.From != nil {
		d := kernel.DateOf(p.From.Time)
		q.From = &d
	}
	if p.To != nil {
		d := kernel.DateOf(p.To.Time)
		q.To = &d
	}
	if p.Category != nil {
		c := string(*p.Category)
		q.Category = &c
	}
	if p.Limit != nil {
		q.Limit = *p.Limit
	}
	b, err := h.svc.Book(ctx, sc, q)
	if err != nil {
		return nil, err
	}
	out := httpapi.ListCashEntries200JSONResponse{
		From: date(b.From), To: date(b.To), Income: int64(b.Income), Expense: int64(b.Expense),
		Items: make([]httpapi.CashEntry, 0, len(b.Items)), NextCursor: b.NextCursor,
	}
	for _, v := range b.Items {
		out.Items = append(out.Items, toEntry(v))
	}
	return out, nil
}
