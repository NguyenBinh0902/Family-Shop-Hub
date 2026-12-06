-- name: CreateEntity :exec
INSERT INTO business_entities (id, household_id, legal_name, owner_name, tax_code, address, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: GetEntity :one
SELECT * FROM business_entities WHERE household_id = $1 AND id = $2;

-- name: GetEntityForUpdate :one
SELECT * FROM business_entities WHERE household_id = $1 AND id = $2 FOR UPDATE;

-- name: ListEntities :many
SELECT * FROM business_entities WHERE household_id = $1 ORDER BY created_at, id;

-- name: UpdateEntity :execrows
UPDATE business_entities SET legal_name = $3, owner_name = $4, tax_code = $5, address = $6, updated_at = $7
WHERE household_id = $1 AND id = $2;

-- name: DeleteEntity :execrows
DELETE FROM business_entities WHERE household_id = $1 AND id = $2;

-- name: CountEntityStores :one
SELECT count(*) FROM stores WHERE household_id = $1 AND business_entity_id = $2;

-- name: CreateBankAccount :exec
INSERT INTO entity_bank_accounts (id, household_id, business_entity_id, bank_name, account_number, account_holder, status, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ListBankAccounts :many
SELECT * FROM entity_bank_accounts WHERE household_id = $1 AND business_entity_id = $2 ORDER BY created_at, id;

-- name: UpdateBankAccount :execrows
UPDATE entity_bank_accounts SET bank_name = $4, account_number = $5, account_holder = $6, status = $7
WHERE household_id = $1 AND business_entity_id = $2 AND id = $3;

-- name: CreateWallet :exec
INSERT INTO entity_wallets (id, household_id, business_entity_id, provider, account, status, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ListWallets :many
SELECT * FROM entity_wallets WHERE household_id = $1 AND business_entity_id = $2 ORDER BY created_at, id;

-- name: UpdateWallet :execrows
UPDATE entity_wallets SET provider = $4, account = $5, status = $6
WHERE household_id = $1 AND business_entity_id = $2 AND id = $3;

-- name: GetBankAccountForUpdate :one
SELECT * FROM entity_bank_accounts WHERE household_id = $1 AND business_entity_id = $2 AND id = $3 FOR UPDATE;

-- name: GetWalletForUpdate :one
SELECT * FROM entity_wallets WHERE household_id = $1 AND business_entity_id = $2 AND id = $3 FOR UPDATE;
