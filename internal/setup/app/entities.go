package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
	"familyshop-hub/internal/setup/domain"
)

// EntityView is a business entity with its accounts and wallets, retired ones
// included: payments may still point at them (TAX-02).
type EntityView struct {
	Entity       domain.EntityState
	BankAccounts []domain.BankAccountState
	Wallets      []domain.WalletState
}

// Entity information is owner-only: it holds tax codes and account numbers
// (roles-permissions.md, Q9 of the M2 plan).
func canManageEntities(scope tenant.Scope) error { return require(scope, permission.EntityManage) }

func view(ctx context.Context, r Repos, e domain.BusinessEntity) (EntityView, error) {
	s := e.State()
	v := EntityView{Entity: s, BankAccounts: []domain.BankAccountState{}, Wallets: []domain.WalletState{}}
	accounts, err := r.Entities.BankAccounts(ctx, s.HouseholdID, s.ID)
	if err != nil {
		return EntityView{}, err
	}
	for i := range accounts {
		v.BankAccounts = append(v.BankAccounts, accounts[i].State())
	}
	wallets, err := r.Entities.Wallets(ctx, s.HouseholdID, s.ID)
	if err != nil {
		return EntityView{}, err
	}
	for i := range wallets {
		v.Wallets = append(v.Wallets, wallets[i].State())
	}
	return v, nil
}

func entityAudit(i domain.EntityInfo) map[string]any {
	return map[string]any{"legalName": i.LegalName, "ownerName": i.OwnerName, "taxCode": i.TaxCode, "address": i.Address}
}

func record(ctx context.Context, r Repos, scope tenant.Scope, action, targetType string, target uuid.UUID, before, after any) error {
	return r.Audit.Record(ctx, audit.Entry{
		HouseholdID: scope.HouseholdID, ActorID: scope.UserID, Action: action,
		TargetType: targetType, TargetID: target, Before: before, After: after,
	})
}

// Entities lists the household's business entities (UC-05).
func (s *Service) Entities(ctx context.Context, scope tenant.Scope) ([]EntityView, error) {
	if err := canManageEntities(scope); err != nil {
		return nil, err
	}
	out := []EntityView{}
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		entities, err := r.Entities.List(ctx, scope.HouseholdID)
		if err != nil {
			return err
		}
		for _, e := range entities {
			v, err := view(ctx, r, e)
			if err != nil {
				return err
			}
			out = append(out, v)
		}
		return nil
	})
	return out, err
}

// Entity returns one business entity.
func (s *Service) Entity(ctx context.Context, scope tenant.Scope, id uuid.UUID) (EntityView, error) {
	if err := canManageEntities(scope); err != nil {
		return EntityView{}, err
	}
	var v EntityView
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		e, err := r.Entities.Get(ctx, scope.HouseholdID, id)
		if err != nil {
			return notFound(err, domain.ErrEntityNotFound)
		}
		v, err = view(ctx, r, e)
		return err
	})
	return v, err
}

// notFound turns a repository's ErrNotFound into the business error shown to
// the user; other errors pass through.
func notFound(err, business error) error {
	if errors.Is(err, ErrNotFound) {
		return business
	}
	return err
}

// EntityInput is raw input for an entity, validated by the use case.
type EntityInput struct{ LegalName, OwnerName, TaxCode, Address string }

func (in EntityInput) parse() (domain.EntityInfo, error) {
	return domain.ParseEntityInfo(in.LegalName, in.OwnerName, in.TaxCode, in.Address)
}

// CreateEntity creates a business entity; the tax code may come later (UC-05).
func (s *Service) CreateEntity(ctx context.Context, scope tenant.Scope, in EntityInput) (EntityView, error) {
	if err := canManageEntities(scope); err != nil {
		return EntityView{}, err
	}
	info, err := in.parse()
	if err != nil {
		return EntityView{}, err
	}
	e := domain.NewBusinessEntity(kernel.NewID(), scope.HouseholdID, info, s.clock.Now())
	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := r.Households.LockWritable(ctx, scope.HouseholdID); err != nil {
			return err
		}
		if err := r.Entities.Create(ctx, e); err != nil {
			return err
		}
		return record(ctx, r, scope, "business_entity.created", "business_entity", e.State().ID, nil, entityAudit(info))
	})
	if err != nil {
		return EntityView{}, err
	}
	return EntityView{Entity: e.State(), BankAccounts: []domain.BankAccountState{}, Wallets: []domain.WalletState{}}, nil
}

// changeEntity runs fn on a locked entity in a writable household and returns
// the entity afterwards.
func (s *Service) changeEntity(ctx context.Context, scope tenant.Scope, id uuid.UUID,
	fn func(context.Context, Repos, *domain.BusinessEntity) error,
) (EntityView, error) {
	if err := canManageEntities(scope); err != nil {
		return EntityView{}, err
	}
	var v EntityView
	err := s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := r.Households.LockWritable(ctx, scope.HouseholdID); err != nil {
			return err
		}
		e, err := r.Entities.GetForUpdate(ctx, scope.HouseholdID, id)
		if err != nil {
			return notFound(err, domain.ErrEntityNotFound)
		}
		if err := fn(ctx, r, &e); err != nil {
			return err
		}
		v, err = view(ctx, r, e)
		return err
	})
	return v, err
}

// UpdateEntity replaces the entity's description. A tax code change is
// audited with its old and new value (UC-05, BR-26).
func (s *Service) UpdateEntity(ctx context.Context, scope tenant.Scope, id uuid.UUID, in EntityInput) (EntityView, error) {
	info, err := in.parse()
	if err != nil {
		return EntityView{}, err
	}
	return s.changeEntity(ctx, scope, id, func(ctx context.Context, r Repos, e *domain.BusinessEntity) error {
		before := e.State().Info
		if !e.Update(info, s.clock.Now()) {
			return nil
		}
		if err := r.Entities.Update(ctx, *e); err != nil {
			return err
		}
		return record(ctx, r, scope, "business_entity.updated", "business_entity", id, entityAudit(before), entityAudit(info))
	})
}

// DeleteEntity deletes an entity no store belongs to (UC-05).
func (s *Service) DeleteEntity(ctx context.Context, scope tenant.Scope, id uuid.UUID) error {
	_, err := s.changeEntity(ctx, scope, id, func(ctx context.Context, r Repos, e *domain.BusinessEntity) error {
		stores, err := r.Entities.CountStores(ctx, scope.HouseholdID, id)
		if err != nil {
			return err
		}
		if err := domain.CheckCanDelete(stores); err != nil {
			return err
		}
		if err := r.Entities.Delete(ctx, scope.HouseholdID, id); err != nil {
			return err
		}
		return record(ctx, r, scope, "business_entity.deleted", "business_entity", id, entityAudit(e.State().Info), nil)
	})
	return err
}

func accountAudit(a domain.BankAccountState) map[string]any {
	return map[string]any{"bankName": a.BankName, "accountNumber": a.AccountNumber, "accountHolder": a.AccountHolder,
		"active": a.Status == domain.AccountStatusActive}
}

func walletAudit(w domain.WalletState) map[string]any {
	return map[string]any{"provider": w.Provider, "account": w.Account, "active": w.Status == domain.AccountStatusActive}
}

// AddBankAccount adds an account that receives transfers (TAX-02).
func (s *Service) AddBankAccount(ctx context.Context, scope tenant.Scope, entityID uuid.UUID, bank, number, holder string) (EntityView, error) {
	info, err := domain.ParseBankAccount(bank, number, holder)
	if err != nil {
		return EntityView{}, err
	}
	return s.changeEntity(ctx, scope, entityID, func(ctx context.Context, r Repos, _ *domain.BusinessEntity) error {
		a := domain.NewBankAccount(kernel.NewID(), scope.HouseholdID, entityID, info, s.clock.Now())
		if err := r.Entities.CreateBankAccount(ctx, a); err != nil {
			return err
		}
		return record(ctx, r, scope, "bank_account.created", "bank_account", a.State().ID, nil, accountAudit(a.State()))
	})
}

// UpdateBankAccount edits an active account.
func (s *Service) UpdateBankAccount(ctx context.Context, scope tenant.Scope, entityID, id uuid.UUID, bank, number, holder string) (EntityView, error) {
	info, err := domain.ParseBankAccount(bank, number, holder)
	if err != nil {
		return EntityView{}, err
	}
	return s.changeAccount(ctx, scope, entityID, id, "bank_account.updated", func(a *domain.BankAccount) error { return a.Update(info) })
}

// DeactivateBankAccount retires an account; it stays readable (UC-05, Q1).
func (s *Service) DeactivateBankAccount(ctx context.Context, scope tenant.Scope, entityID, id uuid.UUID) (EntityView, error) {
	return s.changeAccount(ctx, scope, entityID, id, "bank_account.deactivated", func(a *domain.BankAccount) error {
		a.Deactivate()
		return nil
	})
}

func (s *Service) changeAccount(ctx context.Context, scope tenant.Scope, entityID, id uuid.UUID, action string, fn func(*domain.BankAccount) error) (EntityView, error) {
	return s.changeEntity(ctx, scope, entityID, func(ctx context.Context, r Repos, _ *domain.BusinessEntity) error {
		a, err := r.Entities.BankAccountForUpdate(ctx, scope.HouseholdID, entityID, id)
		if err != nil {
			return notFound(err, domain.ErrAccountNotFound)
		}
		before := a.State()
		if err := fn(&a); err != nil {
			return err
		}
		if a.State() == before {
			return nil
		}
		if err := r.Entities.SaveBankAccount(ctx, a); err != nil {
			return err
		}
		return record(ctx, r, scope, action, "bank_account", id, accountAudit(before), accountAudit(a.State()))
	})
}

// AddWallet adds an e-wallet that receives payments (TAX-02).
func (s *Service) AddWallet(ctx context.Context, scope tenant.Scope, entityID uuid.UUID, provider, account string) (EntityView, error) {
	info, err := domain.ParseWallet(provider, account)
	if err != nil {
		return EntityView{}, err
	}
	return s.changeEntity(ctx, scope, entityID, func(ctx context.Context, r Repos, _ *domain.BusinessEntity) error {
		w := domain.NewWallet(kernel.NewID(), scope.HouseholdID, entityID, info, s.clock.Now())
		if err := r.Entities.CreateWallet(ctx, w); err != nil {
			return err
		}
		return record(ctx, r, scope, "wallet.created", "wallet", w.State().ID, nil, walletAudit(w.State()))
	})
}

// UpdateWallet edits an active wallet.
func (s *Service) UpdateWallet(ctx context.Context, scope tenant.Scope, entityID, id uuid.UUID, provider, account string) (EntityView, error) {
	info, err := domain.ParseWallet(provider, account)
	if err != nil {
		return EntityView{}, err
	}
	return s.changeWallet(ctx, scope, entityID, id, "wallet.updated", func(w *domain.Wallet) error { return w.Update(info) })
}

// DeactivateWallet retires a wallet; it stays readable.
func (s *Service) DeactivateWallet(ctx context.Context, scope tenant.Scope, entityID, id uuid.UUID) (EntityView, error) {
	return s.changeWallet(ctx, scope, entityID, id, "wallet.deactivated", func(w *domain.Wallet) error {
		w.Deactivate()
		return nil
	})
}

func (s *Service) changeWallet(ctx context.Context, scope tenant.Scope, entityID, id uuid.UUID, action string, fn func(*domain.Wallet) error) (EntityView, error) {
	return s.changeEntity(ctx, scope, entityID, func(ctx context.Context, r Repos, _ *domain.BusinessEntity) error {
		w, err := r.Entities.WalletForUpdate(ctx, scope.HouseholdID, entityID, id)
		if err != nil {
			return notFound(err, domain.ErrAccountNotFound)
		}
		before := w.State()
		if err := fn(&w); err != nil {
			return err
		}
		if w.State() == before {
			return nil
		}
		if err := r.Entities.SaveWallet(ctx, w); err != nil {
			return err
		}
		return record(ctx, r, scope, action, "wallet", id, walletAudit(before), walletAudit(w.State()))
	})
}
