-- name: InsertSerialUnits :exec
-- UC-13: the units of one receipt, in stock at their own cost (BR-09). The
-- partial unique index refuses a serial already in the household's stock
-- (BR-11), even from a receipt written at the same time.
INSERT INTO serial_units (id, household_id, store_id, product_id, serial, unit_cost, status, receipt_id, created_at)
SELECT unnest(@ids::uuid[]), @household_id, @store_id, unnest(@product_ids::uuid[]), unnest(@serials::text[]),
    unnest(@unit_costs::bigint[]), 'IN_STOCK', @receipt_id, @created_at;

-- name: FindSerials :many
-- Every unit of the household with one of these serials, in stock or not:
-- the receipt form warns of duplicates and of units sold before (M6 plan Q7).
SELECT serial, status, store_id, product_id FROM serial_units
WHERE household_id = @household_id AND serial = ANY(@serials::text[])
ORDER BY serial, created_at DESC;

-- name: ListProductUnits :many
-- UC-18: the units of one product at the store, by serial; status is
-- optional.
SELECT * FROM serial_units
WHERE household_id = @household_id AND store_id = @store_id AND product_id = @product_id
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status))
ORDER BY serial
LIMIT @row_limit;

-- name: CountUnitsByProduct :many
-- M6 plan Q8: serial products have no stock level; their stock is the units
-- in stock, and held ones apart.
SELECT product_id,
    count(*) FILTER (WHERE status = 'IN_STOCK')::bigint AS in_stock,
    count(*) FILTER (WHERE status = 'RESERVED')::bigint AS reserved,
    coalesce(sum(unit_cost), 0)::bigint AS value
FROM serial_units
WHERE household_id = @household_id AND store_id = @store_id AND status IN ('IN_STOCK', 'RESERVED')
GROUP BY product_id;

-- name: ListSerialStock :many
-- UC-15 for serial products (M6 plan Q8): each SERIAL product of the store
-- with its units in stock, held, and what they cost.
SELECT p.id AS product_id, p.name, p.unit, p.category_id, p.status,
    count(u.id) FILTER (WHERE u.status = 'IN_STOCK')::bigint AS in_stock,
    count(u.id) FILTER (WHERE u.status = 'RESERVED')::bigint AS reserved,
    coalesce(sum(u.unit_cost), 0)::bigint AS value
FROM products p
LEFT JOIN serial_units u ON u.product_id = p.id AND u.status IN ('IN_STOCK', 'RESERVED')
WHERE p.household_id = @household_id AND p.store_id = @store_id AND p.stock_tracking = 'SERIAL'
GROUP BY p.id
ORDER BY search_key(p.name), p.name, p.id;

-- name: LockSerialUnits :many
-- Units being sold, held or put back, locked in id order so two sales of
-- the same phones queue rather than deadlock (UC-18).
SELECT * FROM serial_units
WHERE household_id = @household_id AND store_id = @store_id AND id = ANY(@ids::uuid[])
ORDER BY id
FOR UPDATE;

-- name: UpdateSerialUnit :execrows
UPDATE serial_units SET status = @status, sold_order_id = sqlc.narg(sold_order_id),
    sold_line_no = sqlc.narg(sold_line_no), sold_at = sqlc.narg(sold_at),
    warranty_until = sqlc.narg(warranty_until), reserved_deposit_id = sqlc.narg(reserved_deposit_id)
WHERE household_id = @household_id AND store_id = @store_id AND id = @id;

-- name: ListReceiptUnits :many
SELECT * FROM serial_units
WHERE household_id = @household_id AND store_id = @store_id AND receipt_id = @receipt_id
ORDER BY product_id, serial;

-- name: LookupSerial :many
-- UC-25: every unit that held this serial, newest first, with its product;
-- store_id keeps one store's, otherwise the whole household's (owners).
SELECT u.*, p.name AS product_name, s.name AS store_name
FROM serial_units u
JOIN products p ON p.id = u.product_id
JOIN stores s ON s.id = u.store_id
WHERE u.household_id = @household_id AND u.serial = @serial
  AND (sqlc.narg(store_id)::uuid IS NULL OR u.store_id = sqlc.narg(store_id))
ORDER BY u.created_at DESC, u.id DESC;
