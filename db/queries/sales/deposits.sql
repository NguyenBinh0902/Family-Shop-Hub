-- name: InsertDeposit :exec
INSERT INTO deposits (id, household_id, store_id, customer_id, serial_unit_id, amount, method, account_id, status,
    request_hash, created_by, created_at)
VALUES (@id, @household_id, @store_id, @customer_id, @serial_unit_id, @amount, @method, sqlc.narg(account_id),
    'ACTIVE', @request_hash, @created_by, @created_at);

-- name: GetDeposit :one
-- A deposit with what its receipt prints: the customer, the unit and its
-- product, who took it and who cancelled it.
-- Accounts are named as on order payments, also once no longer in use.
SELECT sqlc.embed(d), c.name AS customer_name, c.phone AS customer_phone, u.serial, u.product_id,
    p.name AS product_name, p.sell_price, cb.display_name AS created_by_name,
    xb.display_name AS cancelled_by_name, o.number AS applied_order_number,
    coalesce(ab.bank_name, aw.provider, '')::text AS account_name,
    right(coalesce(ab.account_number, aw.account, ''), 4)::text AS account_last4,
    coalesce(rb.bank_name, rw.provider, '')::text AS refund_account_name,
    right(coalesce(rb.account_number, rw.account, ''), 4)::text AS refund_account_last4
FROM deposits d
LEFT JOIN entity_bank_accounts ab ON d.method = 'BANK_TRANSFER' AND ab.id = d.account_id
LEFT JOIN entity_wallets aw ON d.method = 'EWALLET' AND aw.id = d.account_id
LEFT JOIN entity_bank_accounts rb ON d.refund_method = 'BANK_TRANSFER' AND rb.id = d.refund_account_id
LEFT JOIN entity_wallets rw ON d.refund_method = 'EWALLET' AND rw.id = d.refund_account_id
JOIN customers c ON c.id = d.customer_id
JOIN serial_units u ON u.id = d.serial_unit_id
JOIN products p ON p.id = u.product_id
JOIN users cb ON cb.id = d.created_by
LEFT JOIN users xb ON xb.id = d.cancelled_by
LEFT JOIN sales_orders o ON o.id = d.applied_order_id
WHERE d.household_id = @household_id AND d.store_id = @store_id AND d.id = @id;

-- name: LockDeposits :many
-- Deposits a sale takes off or gives back, or one being cancelled, locked in
-- id order (BR-18).
SELECT * FROM deposits
WHERE household_id = @household_id AND store_id = @store_id AND id = ANY(@ids::uuid[])
ORDER BY id
FOR UPDATE;

-- name: UpdateDeposit :execrows
UPDATE deposits SET status = @status, applied_order_id = sqlc.narg(applied_order_id),
    cancel_mode = sqlc.narg(cancel_mode), cancel_reason = sqlc.narg(cancel_reason),
    refund_method = sqlc.narg(refund_method), refund_account_id = sqlc.narg(refund_account_id),
    cancelled_at = sqlc.narg(cancelled_at), cancelled_by = sqlc.narg(cancelled_by)
WHERE household_id = @household_id AND store_id = @store_id AND id = @id;

-- name: ListDeposits :many
-- The store's deposits, newest first, by keyset: pass the last id of the
-- previous page as before. status is optional.
SELECT d.id, d.customer_id, d.serial_unit_id, d.amount, d.status, d.created_at, d.applied_order_id,
    c.name AS customer_name, c.phone AS customer_phone, u.serial, p.name AS product_name
FROM deposits d
JOIN customers c ON c.id = d.customer_id
JOIN serial_units u ON u.id = d.serial_unit_id
JOIN products p ON p.id = u.product_id
WHERE d.household_id = @household_id AND d.store_id = @store_id
  AND (sqlc.narg(status)::text IS NULL OR d.status = sqlc.narg(status))
  AND (sqlc.narg(before)::uuid IS NULL
       OR (d.created_at, d.id) < (SELECT b.created_at, b.id FROM deposits b WHERE b.store_id = @store_id AND b.id = sqlc.narg(before)))
ORDER BY d.created_at DESC, d.id DESC
LIMIT @row_limit;

-- name: DepositSummary :one
-- "Đang giữ cọc" on the home page (M6 plan Q2).
SELECT count(*)::bigint AS deposit_count, coalesce(sum(amount), 0)::bigint AS total
FROM deposits
WHERE household_id = @household_id AND store_id = @store_id AND status = 'ACTIVE';

-- name: ListDepositsByUnit :many
-- The deposits holding these units now, for the warranty lookup (UC-25).
SELECT d.id, d.serial_unit_id, d.status, d.amount, c.name AS customer_name, c.phone AS customer_phone
FROM deposits d
JOIN customers c ON c.id = d.customer_id
WHERE d.household_id = @household_id AND d.serial_unit_id = ANY(@unit_ids::uuid[]) AND d.status = 'ACTIVE';
