// Package postgres implements the setup repositories with sqlc.
package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"familyshop-hub/internal/setup/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/setup/app"
	"familyshop-hub/internal/setup/domain"
)

// Entities implements app.EntityRepository.
type Entities struct{ q *sqlcgen.Queries }

// NewEntities returns the entity repository on tx.
func NewEntities(tx pgx.Tx) Entities { return Entities{sqlcgen.New(tx)} }

func wrap(op string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("%s: %w", op, app.ErrNotFound)
	default:
		return fmt.Errorf("%s: %w", op, err)
	}
}

// exactlyOne turns an update that touched no row into ErrNotFound.
func exactlyOne(op string, n int64, err error) error {
	if err == nil && n != 1 {
		err = pgx.ErrNoRows
	}
	return wrap(op, err)
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

var accountStatus = map[domain.AccountStatus]string{domain.AccountStatusActive: "ACTIVE", domain.AccountStatusInactive: "INACTIVE"}

func toAccountStatus(code string) (domain.AccountStatus, error) {
	for s, c := range accountStatus {
		if c == code {
			return s, nil
		}
	}
	return domain.AccountStatusUnknown, fmt.Errorf("unknown account status %q in database", code)
}

// Create implements app.EntityRepository.
func (r Entities) Create(ctx context.Context, e domain.BusinessEntity) error {
	s := e.State()
	return wrap("create entity", r.q.CreateEntity(ctx, sqlcgen.CreateEntityParams{
		ID: s.ID, HouseholdID: s.HouseholdID, LegalName: s.Info.LegalName, OwnerName: s.Info.OwnerName,
		TaxCode: nullable(s.Info.TaxCode), Address: s.Info.Address, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}))
}

func toEntity(row sqlcgen.BusinessEntity) domain.BusinessEntity {
	return domain.RestoreBusinessEntity(domain.EntityState{
		ID: row.ID, HouseholdID: row.HouseholdID, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		Info: domain.EntityInfo{LegalName: row.LegalName, OwnerName: row.OwnerName, TaxCode: value(row.TaxCode), Address: row.Address},
	})
}

// Get implements app.EntityRepository.
func (r Entities) Get(ctx context.Context, householdID, id uuid.UUID) (domain.BusinessEntity, error) {
	row, err := r.q.GetEntity(ctx, sqlcgen.GetEntityParams{HouseholdID: householdID, ID: id})
	return toEntity(row), wrap("get entity", err)
}

// GetForUpdate implements app.EntityRepository.
func (r Entities) GetForUpdate(ctx context.Context, householdID, id uuid.UUID) (domain.BusinessEntity, error) {
	row, err := r.q.GetEntityForUpdate(ctx, sqlcgen.GetEntityForUpdateParams{HouseholdID: householdID, ID: id})
	return toEntity(row), wrap("lock entity", err)
}

// List implements app.EntityRepository.
func (r Entities) List(ctx context.Context, householdID uuid.UUID) ([]domain.BusinessEntity, error) {
	rows, err := r.q.ListEntities(ctx, householdID)
	if err != nil {
		return nil, wrap("list entities", err)
	}
	out := make([]domain.BusinessEntity, 0, len(rows))
	for _, row := range rows {
		out = append(out, toEntity(row))
	}
	return out, nil
}

// Update implements app.EntityRepository.
func (r Entities) Update(ctx context.Context, e domain.BusinessEntity) error {
	s := e.State()
	n, err := r.q.UpdateEntity(ctx, sqlcgen.UpdateEntityParams{
		HouseholdID: s.HouseholdID, ID: s.ID, LegalName: s.Info.LegalName, OwnerName: s.Info.OwnerName,
		TaxCode: nullable(s.Info.TaxCode), Address: s.Info.Address, UpdatedAt: s.UpdatedAt,
	})
	return exactlyOne("update entity", n, err)
}

// Delete implements app.EntityRepository. The foreign key from stores is the
// final word: a store created in between makes the delete fail cleanly.
func (r Entities) Delete(ctx context.Context, householdID, id uuid.UUID) error {
	n, err := r.q.DeleteEntity(ctx, sqlcgen.DeleteEntityParams{HouseholdID: householdID, ID: id})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return domain.ErrEntityHasStores
	}
	return exactlyOne("delete entity", n, err)
}

// CountStores implements app.EntityRepository.
func (r Entities) CountStores(ctx context.Context, householdID, id uuid.UUID) (int, error) {
	n, err := r.q.CountEntityStores(ctx, sqlcgen.CountEntityStoresParams{HouseholdID: householdID, BusinessEntityID: id})
	return int(n), wrap("count entity stores", err)
}

func toBankAccount(row sqlcgen.EntityBankAccount) (domain.BankAccount, error) {
	status, err := toAccountStatus(row.Status)
	return domain.RestoreBankAccount(domain.BankAccountState{
		ID: row.ID, HouseholdID: row.HouseholdID, EntityID: row.BusinessEntityID, BankName: row.BankName,
		AccountNumber: row.AccountNumber, AccountHolder: row.AccountHolder, Status: status, CreatedAt: row.CreatedAt,
	}), err
}

// BankAccounts implements app.EntityRepository.
func (r Entities) BankAccounts(ctx context.Context, householdID, entityID uuid.UUID) ([]domain.BankAccount, error) {
	rows, err := r.q.ListBankAccounts(ctx, sqlcgen.ListBankAccountsParams{HouseholdID: householdID, BusinessEntityID: entityID})
	if err != nil {
		return nil, wrap("list bank accounts", err)
	}
	out := make([]domain.BankAccount, 0, len(rows))
	for _, row := range rows {
		a, err := toBankAccount(row)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// BankAccountForUpdate implements app.EntityRepository.
func (r Entities) BankAccountForUpdate(ctx context.Context, householdID, entityID, id uuid.UUID) (domain.BankAccount, error) {
	row, err := r.q.GetBankAccountForUpdate(ctx, sqlcgen.GetBankAccountForUpdateParams{HouseholdID: householdID, BusinessEntityID: entityID, ID: id})
	if err != nil {
		return domain.BankAccount{}, wrap("lock bank account", err)
	}
	return toBankAccount(row)
}

// CreateBankAccount implements app.EntityRepository.
func (r Entities) CreateBankAccount(ctx context.Context, a domain.BankAccount) error {
	s := a.State()
	return wrap("create bank account", r.q.CreateBankAccount(ctx, sqlcgen.CreateBankAccountParams{
		ID: s.ID, HouseholdID: s.HouseholdID, BusinessEntityID: s.EntityID, BankName: s.BankName,
		AccountNumber: s.AccountNumber, AccountHolder: s.AccountHolder, Status: accountStatus[s.Status], CreatedAt: s.CreatedAt,
	}))
}

// SaveBankAccount implements app.EntityRepository.
func (r Entities) SaveBankAccount(ctx context.Context, a domain.BankAccount) error {
	s := a.State()
	n, err := r.q.UpdateBankAccount(ctx, sqlcgen.UpdateBankAccountParams{
		HouseholdID: s.HouseholdID, BusinessEntityID: s.EntityID, ID: s.ID, BankName: s.BankName,
		AccountNumber: s.AccountNumber, AccountHolder: s.AccountHolder, Status: accountStatus[s.Status],
	})
	return exactlyOne("save bank account", n, err)
}

func toWallet(row sqlcgen.EntityWallet) (domain.Wallet, error) {
	status, err := toAccountStatus(row.Status)
	return domain.RestoreWallet(domain.WalletState{
		ID: row.ID, HouseholdID: row.HouseholdID, EntityID: row.BusinessEntityID, Provider: row.Provider,
		Account: row.Account, Status: status, CreatedAt: row.CreatedAt,
	}), err
}

// Wallets implements app.EntityRepository.
func (r Entities) Wallets(ctx context.Context, householdID, entityID uuid.UUID) ([]domain.Wallet, error) {
	rows, err := r.q.ListWallets(ctx, sqlcgen.ListWalletsParams{HouseholdID: householdID, BusinessEntityID: entityID})
	if err != nil {
		return nil, wrap("list wallets", err)
	}
	out := make([]domain.Wallet, 0, len(rows))
	for _, row := range rows {
		w, err := toWallet(row)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, nil
}

// WalletForUpdate implements app.EntityRepository.
func (r Entities) WalletForUpdate(ctx context.Context, householdID, entityID, id uuid.UUID) (domain.Wallet, error) {
	row, err := r.q.GetWalletForUpdate(ctx, sqlcgen.GetWalletForUpdateParams{HouseholdID: householdID, BusinessEntityID: entityID, ID: id})
	if err != nil {
		return domain.Wallet{}, wrap("lock wallet", err)
	}
	return toWallet(row)
}

// CreateWallet implements app.EntityRepository.
func (r Entities) CreateWallet(ctx context.Context, w domain.Wallet) error {
	s := w.State()
	return wrap("create wallet", r.q.CreateWallet(ctx, sqlcgen.CreateWalletParams{
		ID: s.ID, HouseholdID: s.HouseholdID, BusinessEntityID: s.EntityID, Provider: s.Provider,
		Account: s.Account, Status: accountStatus[s.Status], CreatedAt: s.CreatedAt,
	}))
}

// SaveWallet implements app.EntityRepository.
func (r Entities) SaveWallet(ctx context.Context, w domain.Wallet) error {
	s := w.State()
	n, err := r.q.UpdateWallet(ctx, sqlcgen.UpdateWalletParams{
		HouseholdID: s.HouseholdID, BusinessEntityID: s.EntityID, ID: s.ID, Provider: s.Provider,
		Account: s.Account, Status: accountStatus[s.Status],
	})
	return exactlyOne("save wallet", n, err)
}
