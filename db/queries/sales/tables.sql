-- name: ListTables :many
-- UC-17: the store's tables in display order, with the open order on each.
SELECT t.*, o.id AS order_id, o.version AS order_version, o.created_at AS opened_at,
    -- Each line rounded half up like kernel.Quantity.MulMoney (BR-33),
    -- in numeric so it cannot overflow.
    coalesce((SELECT sum(round(l.quantity::numeric * l.unit_price / 1000))
        FROM open_order_lines l WHERE l.order_id = o.id), 0)::bigint AS order_total
FROM dining_tables t
LEFT JOIN open_orders o ON o.table_id = t.id
WHERE t.household_id = @household_id AND t.store_id = @store_id
  AND (@with_archived::boolean OR t.status = 'ACTIVE')
ORDER BY t.sort_order, t.id;

-- name: GetTableForUpdate :one
SELECT * FROM dining_tables
WHERE household_id = @household_id AND store_id = @store_id AND id = @id
FOR UPDATE;

-- name: NextTableSortOrder :one
SELECT coalesce(max(sort_order) + 1, 0)::int FROM dining_tables
WHERE household_id = @household_id AND store_id = @store_id;

-- name: InsertTable :exec
INSERT INTO dining_tables (id, household_id, store_id, name, sort_order, created_at)
VALUES (@id, @household_id, @store_id, @name, @sort_order, @created_at);

-- name: UpdateTable :execrows
UPDATE dining_tables SET name = @name, sort_order = @sort_order, status = @status
WHERE household_id = @household_id AND store_id = @store_id AND id = @id;

-- name: GetTable :one
SELECT * FROM dining_tables
WHERE household_id = @household_id AND store_id = @store_id AND id = @id;
