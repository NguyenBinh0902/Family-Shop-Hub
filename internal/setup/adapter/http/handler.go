// Package http adapts the setup use cases to the generated API.
package http

import (
	"context"

	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/platform/tenant"
	"familyshop-hub/internal/setup/app"
	"familyshop-hub/internal/setup/domain"
)

// Handler serves the setup endpoints.
type Handler struct{ svc *app.Service }

// NewHandler returns a Handler.
func NewHandler(svc *app.Service) *Handler { return &Handler{svc} }

type wiringError string

func (e wiringError) Error() string { return string(e) }

func scope(ctx context.Context) (tenant.Scope, error) {
	s, ok := tenant.ScopeFrom(ctx)
	if !ok {
		return tenant.Scope{}, wiringError("setup http: route without tenant scope")
	}
	return s, nil
}

func toEntity(v app.EntityView) httpapi.BusinessEntity {
	e := v.Entity
	out := httpapi.BusinessEntity{
		Id: e.ID, LegalName: e.Info.LegalName, OwnerName: e.Info.OwnerName, Address: e.Info.Address,
		MissingTaxCode: e.Info.TaxCode == "", BankAccounts: []httpapi.BankAccount{}, Wallets: []httpapi.Wallet{},
	}
	if e.Info.TaxCode != "" {
		tc := e.Info.TaxCode
		out.TaxCode = &tc
	}
	for _, a := range v.BankAccounts {
		out.BankAccounts = append(out.BankAccounts, httpapi.BankAccount{
			Id: a.ID, BankName: a.BankName, AccountNumber: a.AccountNumber, AccountHolder: a.AccountHolder,
			Active: a.Status == domain.AccountStatusActive,
		})
	}
	for _, w := range v.Wallets {
		out.Wallets = append(out.Wallets, httpapi.Wallet{
			Id: w.ID, Provider: w.Provider, Account: w.Account, Active: w.Status == domain.AccountStatusActive,
		})
	}
	return out
}

func entityInput(b *httpapi.EntityInfo) app.EntityInput {
	in := app.EntityInput{LegalName: b.LegalName, OwnerName: b.OwnerName}
	if b.TaxCode != nil {
		in.TaxCode = *b.TaxCode
	}
	if b.Address != nil {
		in.Address = *b.Address
	}
	return in
}

// ListBusinessEntities implements UC-05.
func (h *Handler) ListBusinessEntities(ctx context.Context, _ httpapi.ListBusinessEntitiesRequestObject) (httpapi.ListBusinessEntitiesResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	views, err := h.svc.Entities(ctx, sc)
	if err != nil {
		return nil, err
	}
	out := httpapi.ListBusinessEntities200JSONResponse{}
	for _, v := range views {
		out = append(out, toEntity(v))
	}
	return out, nil
}

// CreateBusinessEntity implements UC-05.
func (h *Handler) CreateBusinessEntity(ctx context.Context, req httpapi.CreateBusinessEntityRequestObject) (httpapi.CreateBusinessEntityResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.CreateEntity(ctx, sc, entityInput(req.Body))
	if err != nil {
		return nil, err
	}
	return httpapi.CreateBusinessEntity201JSONResponse(toEntity(v)), nil
}

// GetBusinessEntity implements UC-05.
func (h *Handler) GetBusinessEntity(ctx context.Context, req httpapi.GetBusinessEntityRequestObject) (httpapi.GetBusinessEntityResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.Entity(ctx, sc, req.EntityId)
	if err != nil {
		return nil, err
	}
	return httpapi.GetBusinessEntity200JSONResponse(toEntity(v)), nil
}

// UpdateBusinessEntity implements UC-05.
func (h *Handler) UpdateBusinessEntity(ctx context.Context, req httpapi.UpdateBusinessEntityRequestObject) (httpapi.UpdateBusinessEntityResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.UpdateEntity(ctx, sc, req.EntityId, entityInput(req.Body))
	if err != nil {
		return nil, err
	}
	return httpapi.UpdateBusinessEntity200JSONResponse(toEntity(v)), nil
}

// DeleteBusinessEntity implements UC-05.
func (h *Handler) DeleteBusinessEntity(ctx context.Context, req httpapi.DeleteBusinessEntityRequestObject) (httpapi.DeleteBusinessEntityResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteEntity(ctx, sc, req.EntityId); err != nil {
		return nil, err
	}
	return httpapi.DeleteBusinessEntity204Response{}, nil
}

// AddBankAccount implements TAX-02.
func (h *Handler) AddBankAccount(ctx context.Context, req httpapi.AddBankAccountRequestObject) (httpapi.AddBankAccountResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.AddBankAccount(ctx, sc, req.EntityId, req.Body.BankName, req.Body.AccountNumber, req.Body.AccountHolder)
	if err != nil {
		return nil, err
	}
	return httpapi.AddBankAccount201JSONResponse(toEntity(v)), nil
}

// UpdateBankAccount implements TAX-02.
func (h *Handler) UpdateBankAccount(ctx context.Context, req httpapi.UpdateBankAccountRequestObject) (httpapi.UpdateBankAccountResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.UpdateBankAccount(ctx, sc, req.EntityId, req.AccountId, req.Body.BankName, req.Body.AccountNumber, req.Body.AccountHolder)
	if err != nil {
		return nil, err
	}
	return httpapi.UpdateBankAccount200JSONResponse(toEntity(v)), nil
}

// DeactivateBankAccount implements UC-05.
func (h *Handler) DeactivateBankAccount(ctx context.Context, req httpapi.DeactivateBankAccountRequestObject) (httpapi.DeactivateBankAccountResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.DeactivateBankAccount(ctx, sc, req.EntityId, req.AccountId)
	if err != nil {
		return nil, err
	}
	return httpapi.DeactivateBankAccount200JSONResponse(toEntity(v)), nil
}

// AddWallet implements TAX-02.
func (h *Handler) AddWallet(ctx context.Context, req httpapi.AddWalletRequestObject) (httpapi.AddWalletResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.AddWallet(ctx, sc, req.EntityId, req.Body.Provider, req.Body.Account)
	if err != nil {
		return nil, err
	}
	return httpapi.AddWallet201JSONResponse(toEntity(v)), nil
}

// UpdateWallet implements TAX-02.
func (h *Handler) UpdateWallet(ctx context.Context, req httpapi.UpdateWalletRequestObject) (httpapi.UpdateWalletResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.UpdateWallet(ctx, sc, req.EntityId, req.WalletId, req.Body.Provider, req.Body.Account)
	if err != nil {
		return nil, err
	}
	return httpapi.UpdateWallet200JSONResponse(toEntity(v)), nil
}

// DeactivateWallet implements UC-05.
func (h *Handler) DeactivateWallet(ctx context.Context, req httpapi.DeactivateWalletRequestObject) (httpapi.DeactivateWalletResponseObject, error) {
	sc, err := scope(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.DeactivateWallet(ctx, sc, req.EntityId, req.WalletId)
	if err != nil {
		return nil, err
	}
	return httpapi.DeactivateWallet200JSONResponse(toEntity(v)), nil
}
