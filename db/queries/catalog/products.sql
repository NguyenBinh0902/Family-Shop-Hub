-- name: CreateProduct :exec
INSERT INTO products (id, household_id, store_id, category_id, name, sku, unit, sell_price, is_sellable,
    stock_tracking, min_stock, warranty_months, attributes, status, has_transactions, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17);

-- name: GetProduct :one
SELECT * FROM products WHERE household_id = $1 AND store_id = $2 AND id = $3;

-- name: GetProductForUpdate :one
SELECT * FROM products WHERE household_id = $1 AND store_id = $2 AND id = $3 FOR UPDATE;

-- name: GetProductsByIDs :many
-- Products of one store among ids; ids of other stores are simply absent.
SELECT * FROM products WHERE household_id = @household_id AND store_id = @store_id AND id = ANY(@ids::uuid[])
ORDER BY id;

-- name: UpdateProduct :execrows
-- stock_tracking is not here: it never changes (BR-07).
UPDATE products SET category_id = $4, name = $5, sku = $6, unit = $7, sell_price = $8, is_sellable = $9,
    min_stock = $10, warranty_months = $11, attributes = $12, status = $13, updated_at = $14
WHERE household_id = $1 AND store_id = $2 AND id = $3;

-- name: DeleteProduct :execrows
-- BR-06: the condition is repeated here so that a product receiving its
-- first transaction at the same moment is not deleted.
DELETE FROM products WHERE household_id = $1 AND store_id = $2 AND id = $3 AND NOT has_transactions;

-- name: MarkProductsHaveTransactions :exec
UPDATE products SET has_transactions = true
WHERE household_id = @household_id AND store_id = @store_id AND id = ANY(@ids::uuid[]) AND NOT has_transactions;

-- name: ListProducts :many
-- Every filter is optional (NULL matches everything). q matches the name or
-- the SKU without regard to case or accents: "tra sua" finds "Trà sữa".
SELECT * FROM products
WHERE household_id = @household_id AND store_id = @store_id
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status))
  AND (sqlc.narg(category_id)::uuid IS NULL OR category_id = sqlc.narg(category_id))
  AND (sqlc.narg(uncategorised)::boolean IS NULL OR (category_id IS NULL) = sqlc.narg(uncategorised))
  AND (sqlc.narg(is_sellable)::boolean IS NULL OR is_sellable = sqlc.narg(is_sellable))
  AND (sqlc.narg(stock_tracking)::text IS NULL OR stock_tracking = sqlc.narg(stock_tracking))
  AND (sqlc.narg(q)::text IS NULL
       OR strpos(search_key(name), search_key(sqlc.narg(q))) > 0
       OR strpos(search_key(coalesce(sku, '')), search_key(sqlc.narg(q))) > 0)
ORDER BY search_key(name), name, id;
