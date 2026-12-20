-- name: InsertCustomer :exec
INSERT INTO customers (id, household_id, name, phone, note, created_in_store_id, created_by, created_at, updated_at)
VALUES (@id, @household_id, @name, sqlc.narg(phone), @note, @created_in_store_id, @created_by, @created_at, @created_at);

-- name: GetCustomer :one
SELECT * FROM customers WHERE household_id = @household_id AND id = @id;

-- name: GetCustomerByPhone :one
SELECT * FROM customers WHERE household_id = @household_id AND phone = @phone;

-- name: SearchCustomers :many
-- Customers of the whole household (UC-22) whose phone starts with
-- phone_prefix or whose unaccented name contains name_part (M5 plan Q7),
-- each with what they still owe at this store and nowhere else (BR-21).
-- By name, then id; pass the last id of the previous page as after.
SELECT c.id, c.name, c.phone, coalesce(d.debt, 0)::bigint AS debt
FROM customers c
LEFT JOIN LATERAL (
    SELECT sum(r.remaining_amount) AS debt FROM receivables r
    WHERE r.store_id = @store_id AND r.customer_id = c.id AND r.status = 'OPEN'
) d ON true
WHERE c.household_id = @household_id
  AND ((sqlc.narg(phone_prefix)::text IS NULL AND sqlc.narg(name_part)::text IS NULL)
       OR c.phone LIKE sqlc.narg(phone_prefix) || '%'
       OR strpos(search_key(c.name), search_key(sqlc.narg(name_part))) > 0)
  AND (NOT @owing::boolean OR d.debt > 0)
  AND (sqlc.narg(after)::uuid IS NULL
       OR (c.name, c.id) > (SELECT a.name, a.id FROM customers a WHERE a.household_id = @household_id AND a.id = sqlc.narg(after)))
ORDER BY c.name, c.id
LIMIT @row_limit;

-- name: UpdateCustomer :execrows
UPDATE customers SET name = @name, phone = sqlc.narg(phone), note = @note, updated_at = @updated_at
WHERE household_id = @household_id AND id = @id;

-- name: MarkCustomerHasTransactions :exec
UPDATE customers SET has_transactions = true
WHERE household_id = @household_id AND id = @id AND NOT has_transactions;
