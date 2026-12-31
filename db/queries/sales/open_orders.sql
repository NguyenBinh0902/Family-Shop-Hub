-- name: InsertOpenOrder :exec
INSERT INTO open_orders (id, household_id, store_id, table_id, customer_id, note, version, created_by, created_at, updated_at)
VALUES (@id, @household_id, @store_id, sqlc.narg(table_id), sqlc.narg(customer_id), @note, @version, @created_by, @created_at, @updated_at);

-- name: GetOpenOrder :one
SELECT * FROM open_orders
WHERE household_id = @household_id AND store_id = @store_id AND id = @id;

-- name: GetOpenOrderForUpdate :one
SELECT * FROM open_orders
WHERE household_id = @household_id AND store_id = @store_id AND id = @id
FOR UPDATE;

-- name: GetOpenOrderOfTable :one
SELECT * FROM open_orders
WHERE household_id = @household_id AND store_id = @store_id AND table_id = @table_id;

-- name: ListOpenOrders :many
-- UC-17: every open order of the store, oldest first, with what it comes
-- to so far.
SELECT o.*, t.name AS table_name,
    count(l.line_no)::bigint AS line_count,
    coalesce(sum(round(l.quantity::numeric * l.unit_price / 1000)), 0)::bigint AS total
FROM open_orders o
LEFT JOIN dining_tables t ON t.id = o.table_id
LEFT JOIN open_order_lines l ON l.order_id = o.id
WHERE o.household_id = @household_id AND o.store_id = @store_id
GROUP BY o.id, t.name
ORDER BY o.created_at, o.id;

-- name: UpdateOpenOrder :execrows
-- Every change adds one to the version; the one read is checked here too,
-- so a lost race never overwrites (UC-17).
UPDATE open_orders SET table_id = sqlc.narg(table_id), customer_id = sqlc.narg(customer_id), note = @note,
    version = version + 1, updated_at = @updated_at
WHERE household_id = @household_id AND store_id = @store_id AND id = @id AND version = @version;

-- name: DeleteOpenOrder :execrows
DELETE FROM open_orders
WHERE household_id = @household_id AND store_id = @store_id AND id = @id;

-- name: ListOpenOrderLines :many
SELECT * FROM open_order_lines
WHERE household_id = @household_id AND store_id = @store_id AND order_id = @order_id
ORDER BY line_no;

-- name: DeleteOpenOrderLines :exec
DELETE FROM open_order_lines
WHERE household_id = @household_id AND store_id = @store_id AND order_id = @order_id;

-- name: InsertOpenOrderLines :exec
INSERT INTO open_order_lines (household_id, store_id, order_id, line_no, product_id, product_name, unit, quantity, unit_price, options)
SELECT @household_id, @store_id, @order_id, unnest(@line_nos::int[]), unnest(@product_ids::uuid[]),
    unnest(@product_names::text[]), unnest(@units::text[]), unnest(@quantities::bigint[]),
    unnest(@unit_prices::bigint[]), unnest(@options::jsonb[]);

-- name: CountOpenOrders :one
-- UC-08: a store with open orders is not suspended or closed.
SELECT count(*)::bigint FROM open_orders
WHERE household_id = @household_id AND store_id = @store_id;
