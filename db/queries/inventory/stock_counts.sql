-- name: InsertStockCount :exec
INSERT INTO stock_counts (id, household_id, store_id, counted_at, created_by, reason)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: InsertStockCountLines :exec
-- COPY is refused on tables with row-level security, so batches are
-- inserted from parallel arrays with unnest.
INSERT INTO stock_count_lines (household_id, store_id, count_id, product_id, system_qty, counted_qty, delta)
SELECT @household_id, @store_id, @count_id, unnest(@product_ids::uuid[]), unnest(@system_qtys::bigint[]),
    unnest(@counted_qtys::bigint[]), unnest(@deltas::bigint[]);

-- name: GetStockCount :one
SELECT * FROM stock_counts WHERE household_id = $1 AND store_id = $2 AND id = $3;

-- name: ListStockCountLines :many
SELECT l.*, p.name AS product_name, p.unit
FROM stock_count_lines l JOIN products p ON p.id = l.product_id
WHERE l.household_id = $1 AND l.store_id = $2 AND l.count_id = $3
ORDER BY search_key(p.name), p.name, p.id;

-- name: ListStockCounts :many
-- Newest first, by keyset like ListPurchaseReceipts.
SELECT * FROM stock_counts
WHERE household_id = @household_id AND store_id = @store_id
  AND (sqlc.narg(before)::uuid IS NULL OR id < sqlc.narg(before))
ORDER BY id DESC
LIMIT @row_limit;
