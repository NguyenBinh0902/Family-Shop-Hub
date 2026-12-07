-- name: EnsureStockLevels :exec
-- Creates the missing stock levels at zero so that they can be locked.
INSERT INTO stock_levels (household_id, store_id, product_id, on_hand, updated_at)
SELECT @household_id, @store_id, unnest(@product_ids::uuid[]), 0, @now
ON CONFLICT (store_id, product_id) DO NOTHING;

-- name: LockStockLevels :many
-- Locks in product id order, so two transactions touching the same products
-- always lock them in the same order and cannot deadlock.
SELECT * FROM stock_levels
WHERE household_id = @household_id AND store_id = @store_id AND product_id = ANY(@product_ids::uuid[])
ORDER BY product_id
FOR UPDATE;

-- name: UpdateStockLevel :execrows
UPDATE stock_levels SET on_hand = $4, avg_cost = $5, updated_at = $6
WHERE household_id = $1 AND store_id = $2 AND product_id = $3;

-- name: InsertStockMovements :copyfrom
INSERT INTO stock_movements (id, household_id, store_id, product_id, type, quantity_delta, unit_cost,
    ref_type, ref_id, occurred_at, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: ListStock :many
-- UC-15: every QUANTITY product of the store with its stock; a product never
-- received has no stock level and counts as 0. low_only keeps products on
-- sale whose stock is at or below their threshold.
SELECT p.id AS product_id, p.name, p.unit, p.category_id, p.status, p.min_stock,
       coalesce(s.on_hand, 0)::bigint AS on_hand, s.avg_cost
FROM products p
LEFT JOIN stock_levels s ON s.store_id = p.store_id AND s.product_id = p.id
WHERE p.household_id = @household_id AND p.store_id = @store_id AND p.stock_tracking = 'QUANTITY'
  AND (NOT @low_only::boolean
       OR (p.status = 'ACTIVE' AND p.min_stock IS NOT NULL AND coalesce(s.on_hand, 0) <= p.min_stock))
ORDER BY lower(p.name), p.id;

-- name: CountLowStock :one
SELECT count(*) FROM products p
LEFT JOIN stock_levels s ON s.store_id = p.store_id AND s.product_id = p.id
WHERE p.household_id = @household_id AND p.store_id = @store_id AND p.stock_tracking = 'QUANTITY'
  AND p.status = 'ACTIVE' AND p.min_stock IS NOT NULL AND coalesce(s.on_hand, 0) <= p.min_stock;
