-- name: InsertCollection :exec
INSERT INTO debt_collections (id, household_id, store_id, customer_id, amount, method, account_id, note, debt_after,
    request_hash, created_by, created_at)
VALUES (@id, @household_id, @store_id, @customer_id, @amount, @method, sqlc.narg(account_id), @note, @debt_after,
    @request_hash, @created_by, @created_at);

-- name: InsertAllocations :exec
-- COPY is refused on tables with row-level security: batches use unnest.
INSERT INTO debt_collection_allocations (household_id, store_id, collection_id, receivable_id, amount)
SELECT @household_id, @store_id, @collection_id, unnest(@receivable_ids::uuid[]), unnest(@amounts::bigint[]);

-- name: GetCollection :one
-- The collector's name comes from users, which are never deleted (UC-04).
SELECT dc.*, u.display_name AS collector_name,
    coalesce(b.bank_name, w.provider, '')::text AS account_name,
    right(coalesce(b.account_number, w.account, ''), 4)::text AS account_last4
FROM debt_collections dc
JOIN users u ON u.id = dc.created_by
LEFT JOIN entity_bank_accounts b ON dc.method = 'BANK_TRANSFER' AND b.id = dc.account_id
LEFT JOIN entity_wallets w ON dc.method = 'EWALLET' AND w.id = dc.account_id
WHERE dc.household_id = @household_id AND dc.store_id = @store_id AND dc.id = @id;

-- name: ListAllocations :many
SELECT a.receivable_id, a.amount, r.order_id, r.order_number
FROM debt_collection_allocations a
JOIN receivables r ON r.id = a.receivable_id
WHERE a.household_id = @household_id AND a.store_id = @store_id AND a.collection_id = @collection_id
ORDER BY r.created_at, r.id;
