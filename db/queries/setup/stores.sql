-- name: CreateStore :exec
INSERT INTO stores (id, household_id, business_entity_id, name, address, phone, color, store_type_code,
    store_type_version, costing_method, allow_negative_stock, staff_discount_cap_percent, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15);

-- name: GetStore :one
SELECT * FROM stores WHERE household_id = $1 AND id = $2;

-- name: GetStoreForUpdate :one
SELECT * FROM stores WHERE household_id = $1 AND id = $2 FOR UPDATE;

-- name: ListStores :many
SELECT * FROM stores WHERE household_id = $1 ORDER BY created_at, id;

-- name: ListVisibleStores :many
-- Inside InUserTx: RLS (own_stores) limits the rows to stores the user may
-- enter, across households.
SELECT id, household_id, name, color, status FROM stores ORDER BY household_id, created_at, id;

-- name: StoreHousehold :one
-- Inside InUserTx: finds the household of a store the user may enter.
SELECT household_id FROM stores WHERE id = $1;

-- name: UpdateStore :execrows
UPDATE stores SET business_entity_id = $3, name = $4, address = $5, phone = $6, color = $7,
    allow_negative_stock = $8, staff_discount_cap_percent = $9, status = $10, closed_at = $11, updated_at = $12
WHERE household_id = $1 AND id = $2;

-- name: CountOpenStores :one
-- BR-27: closed stores do not count.
SELECT count(*) FROM stores WHERE household_id = $1 AND status <> 'CLOSED';

-- name: MarkStoreHasTransactions :exec
UPDATE stores SET has_transactions = true WHERE household_id = $1 AND id = $2 AND NOT has_transactions;

-- name: MarkCostingLocked :exec
-- BR-08: set by the first stock transaction, never moved afterwards.
UPDATE stores SET costing_locked_at = $3 WHERE household_id = $1 AND id = $2 AND costing_locked_at IS NULL;

-- name: StoresAwaitingOptionSeeds :many
-- M7 plan Q13: stores of every household without sample option groups yet.
SELECT f.household_id::uuid AS household_id, f.store_id::uuid AS store_id,
    f.store_type_code::text AS store_type_code, f.store_type_version::int AS store_type_version
FROM stores_awaiting_option_seeds() f;
