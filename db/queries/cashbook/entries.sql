-- name: InsertCashEntry :exec
INSERT INTO cash_entries (id, household_id, store_id, direction, category, amount, method, account_id,
    occurred_on, note, source, ref_type, ref_id, adjusts_entry_id, request_hash, created_by, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17);

-- name: GetSystemCashEntry :one
SELECT * FROM cash_entries
WHERE household_id = $1 AND store_id = $2 AND source = 'SYSTEM' AND ref_type = $3 AND ref_id = $4 AND category = $5;

-- name: GetCashEntry :one
-- The author's name comes from users, which are never deleted (UC-04).
SELECT sqlc.embed(e), u.display_name AS created_by_name,
    coalesce(b.bank_name, w.provider, '')::text AS account_name,
    right(coalesce(b.account_number, w.account, ''), 4)::text AS account_last4
FROM cash_entries e
JOIN users u ON u.id = e.created_by
LEFT JOIN entity_bank_accounts b ON e.method = 'BANK_TRANSFER' AND b.id = e.account_id
LEFT JOIN entity_wallets w ON e.method = 'EWALLET' AND w.id = e.account_id
WHERE e.household_id = @household_id AND e.store_id = @store_id AND e.id = @id;

-- name: LockCashEntry :exec
-- Queues the adjustments of an entry, so the second sees the first when it
-- checks the sum stays at or above zero (M5 plan Q4). FOR UPDATE would need
-- UPDATE on cash_entries, which the app role never gets (BR-23), so this is
-- a transaction advisory lock keyed by the entry's id instead, released at
-- commit or rollback. A hash collision only makes two entries queue.
SELECT pg_advisory_xact_lock(hashtextextended(@id::text, 0));

-- name: ListAdjustments :many
SELECT sqlc.embed(e), u.display_name AS created_by_name
FROM cash_entries e JOIN users u ON u.id = e.created_by
WHERE e.household_id = @household_id AND e.store_id = @store_id AND e.adjusts_entry_id = @entry_id
ORDER BY e.created_at, e.id;

-- name: ListCashEntries :many
-- The cash book (UC-26): entries of a range of business days, newest first
-- by keyset on (occurred_on, id): pass the last id of the previous page as
-- before. category is optional.
SELECT sqlc.embed(e), u.display_name AS created_by_name
FROM cash_entries e JOIN users u ON u.id = e.created_by
WHERE e.household_id = @household_id AND e.store_id = @store_id
  AND e.occurred_on BETWEEN @from_date AND @to_date
  AND (sqlc.narg(category)::text IS NULL OR e.category = sqlc.narg(category))
  AND (sqlc.narg(before)::uuid IS NULL
       OR (e.occurred_on, e.id) < (SELECT p.occurred_on, p.id FROM cash_entries p
                                   WHERE p.household_id = @household_id AND p.id = sqlc.narg(before)))
ORDER BY e.occurred_on DESC, e.id DESC
LIMIT @row_limit;

-- name: CashTotals :one
-- Income and expense of the same range, adjustments included (M5 plan Q12).
SELECT coalesce(sum(amount) FILTER (WHERE direction = 'INCOME'), 0)::bigint AS income,
    coalesce(sum(amount) FILTER (WHERE direction = 'EXPENSE'), 0)::bigint AS expense
FROM cash_entries
WHERE household_id = @household_id AND store_id = @store_id
  AND occurred_on BETWEEN @from_date AND @to_date
  AND (sqlc.narg(category)::text IS NULL OR category = sqlc.narg(category));
