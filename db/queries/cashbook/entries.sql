-- name: InsertCashEntry :exec
INSERT INTO cash_entries (id, household_id, store_id, direction, category, amount, method, account_id,
    occurred_on, note, source, ref_type, ref_id, adjusts_entry_id, created_by, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16);

-- name: GetSystemCashEntry :one
SELECT * FROM cash_entries
WHERE household_id = $1 AND store_id = $2 AND source = 'SYSTEM' AND ref_type = $3 AND ref_id = $4 AND category = $5;
