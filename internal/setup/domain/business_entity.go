package domain

import (
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

// EntityInfo is the validated description of a business entity (UC-05).
type EntityInfo struct {
	LegalName string
	OwnerName string
	TaxCode   string // "" when not known yet (TAX-03)
	Address   string
}

var (
	taxCode       = regexp.MustCompile(`^[0-9]{10,13}$`)
	accountNumber = regexp.MustCompile(`^[0-9A-Za-z]{4,30}$`)
)

// ParseEntityInfo validates every field and reports all problems at once.
// The tax code is not cleaned up: UC-05 asks for an error when it contains
// anything but digits, rather than a guess at what was meant.
func ParseEntityInfo(legalName, ownerName, tax, address string) (EntityInfo, error) {
	var f fieldErrors
	info := EntityInfo{
		LegalName: f.text("legalName", legalName, 1, 200),
		OwnerName: f.text("ownerName", ownerName, 1, 120),
		Address:   f.text("address", address, 0, 300),
		TaxCode:   strings.TrimSpace(tax),
	}
	if info.TaxCode != "" && !taxCode.MatchString(info.TaxCode) {
		f.add("taxCode", "Mã số thuế gồm 10 đến 13 chữ số")
	}
	return info, f.err()
}

// EntityState is the stored form of a BusinessEntity.
type EntityState struct {
	ID          uuid.UUID
	HouseholdID uuid.UUID
	Info        EntityInfo
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// BusinessEntity is a registered household business, holding the tax code
// and the accounts that receive payments (TAX-02, TAX-03).
type BusinessEntity struct{ s EntityState }

// NewBusinessEntity creates an entity from validated info.
func NewBusinessEntity(id, householdID uuid.UUID, info EntityInfo, now time.Time) BusinessEntity {
	return BusinessEntity{EntityState{ID: id, HouseholdID: householdID, Info: info, CreatedAt: now, UpdatedAt: now}}
}

// RestoreBusinessEntity rebuilds a stored entity.
func RestoreBusinessEntity(s EntityState) BusinessEntity { return BusinessEntity{s} }

// State returns the stored form.
func (e *BusinessEntity) State() EntityState { return e.s }

// MissingTaxCode tells the UI to remind the owner to add it (UC-05).
func (e *BusinessEntity) MissingTaxCode() bool { return e.s.Info.TaxCode == "" }

// Update replaces the description. changed is false when nothing differs, so
// no audit entry is written for a save without changes.
func (e *BusinessEntity) Update(info EntityInfo, now time.Time) (changed bool) {
	if info == e.s.Info {
		return false
	}
	e.s.Info, e.s.UpdatedAt = info, now
	return true
}

// CheckCanDelete allows deleting an entity that no store belongs to (UC-05).
// stores must be counted while the entity row is locked.
func CheckCanDelete(stores int) error {
	if stores > 0 {
		return ErrEntityHasStores
	}
	return nil
}

// AccountStatus is the state of a bank account or wallet.
type AccountStatus int

// Account statuses. Accounts are never deleted: payments keep pointing at
// them (UC-05, TAX-02).
const (
	AccountStatusUnknown AccountStatus = iota
	AccountStatusActive
	AccountStatusInactive
)

// BankAccountState is the stored form of a BankAccount.
type BankAccountState struct {
	ID            uuid.UUID
	HouseholdID   uuid.UUID
	EntityID      uuid.UUID
	BankName      string
	AccountNumber string
	AccountHolder string
	Status        AccountStatus
	CreatedAt     time.Time
}

// BankAccount receives bank transfers for a business entity.
type BankAccount struct{ s BankAccountState }

// BankAccountInfo is the validated content of a bank account.
type BankAccountInfo struct{ BankName, AccountNumber, AccountHolder string }

// ParseBankAccount validates a bank account. Spaces in the number are dropped,
// since banks print numbers in groups.
func ParseBankAccount(bankName, number, holder string) (BankAccountInfo, error) {
	var f fieldErrors
	info := BankAccountInfo{
		BankName:      f.text("bankName", bankName, 1, 120),
		AccountNumber: strings.ReplaceAll(strings.TrimSpace(number), " ", ""),
		AccountHolder: f.text("accountHolder", holder, 1, 120),
	}
	if !accountNumber.MatchString(info.AccountNumber) {
		f.add("accountNumber", "Số tài khoản gồm 4 đến 30 chữ số hoặc chữ cái")
	}
	return info, f.err()
}

// NewBankAccount creates an active account.
func NewBankAccount(id, householdID, entityID uuid.UUID, info BankAccountInfo, now time.Time) BankAccount {
	return BankAccount{BankAccountState{
		ID: id, HouseholdID: householdID, EntityID: entityID, BankName: info.BankName,
		AccountNumber: info.AccountNumber, AccountHolder: info.AccountHolder,
		Status: AccountStatusActive, CreatedAt: now,
	}}
}

// RestoreBankAccount rebuilds a stored account.
func RestoreBankAccount(s BankAccountState) BankAccount { return BankAccount{s} }

// State returns the stored form.
func (a *BankAccount) State() BankAccountState { return a.s }

// Update changes the details of an active account. A retired account keeps
// the details its past payments were made with.
func (a *BankAccount) Update(info BankAccountInfo) error {
	if a.s.Status != AccountStatusActive {
		return ErrAccountInactive
	}
	a.s.BankName, a.s.AccountNumber, a.s.AccountHolder = info.BankName, info.AccountNumber, info.AccountHolder
	return nil
}

// Deactivate retires the account instead of deleting it (Q1 of the M2 plan).
func (a *BankAccount) Deactivate() { a.s.Status = AccountStatusInactive }

// WalletState is the stored form of a Wallet.
type WalletState struct {
	ID          uuid.UUID
	HouseholdID uuid.UUID
	EntityID    uuid.UUID
	Provider    string
	Account     string
	Status      AccountStatus
	CreatedAt   time.Time
}

// Wallet receives e-wallet payments (MoMo, ZaloPay...) for a business entity.
type Wallet struct{ s WalletState }

// WalletInfo is the validated content of a wallet.
type WalletInfo struct{ Provider, Account string }

// ParseWallet validates a wallet.
func ParseWallet(provider, account string) (WalletInfo, error) {
	var f fieldErrors
	info := WalletInfo{Provider: f.text("provider", provider, 1, 60), Account: f.text("account", account, 1, 60)}
	return info, f.err()
}

// NewWallet creates an active wallet.
func NewWallet(id, householdID, entityID uuid.UUID, info WalletInfo, now time.Time) Wallet {
	return Wallet{WalletState{
		ID: id, HouseholdID: householdID, EntityID: entityID, Provider: info.Provider, Account: info.Account,
		Status: AccountStatusActive, CreatedAt: now,
	}}
}

// RestoreWallet rebuilds a stored wallet.
func RestoreWallet(s WalletState) Wallet { return Wallet{s} }

// State returns the stored form.
func (w *Wallet) State() WalletState { return w.s }

// Update changes the details of an active wallet.
func (w *Wallet) Update(info WalletInfo) error {
	if w.s.Status != AccountStatusActive {
		return ErrAccountInactive
	}
	w.s.Provider, w.s.Account = info.Provider, info.Account
	return nil
}

// Deactivate retires the wallet instead of deleting it.
func (w *Wallet) Deactivate() { w.s.Status = AccountStatusInactive }
