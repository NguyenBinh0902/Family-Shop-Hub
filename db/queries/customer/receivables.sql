-- name: InsertReceivable :exec
INSERT INTO receivables (id, household_id, store_id, customer_id, order_id, order_number, original_amount,
    remaining_amount, status, created_at)
VALUES (@id, @household_id, @store_id, @customer_id, @order_id, @order_number, @amount, @amount, 'OPEN', @created_at);

-- name: GetReceivableByOrderForUpdate :one
-- Locks the debt of an order being cancelled, so a collection waits.
SELECT * FROM receivables
WHERE household_id = @household_id AND store_id = @store_id AND order_id = @order_id
FOR UPDATE;

-- name: ListOpenReceivablesForUpdate :many
-- A customer's open debts at a store, oldest first as collections pay them
-- (BR-22). Locked, so two collections queue rather than both pay one debt.
SELECT * FROM receivables
WHERE household_id = @household_id AND store_id = @store_id AND customer_id = @customer_id AND status = 'OPEN'
ORDER BY created_at, id
FOR UPDATE;

-- name: ListOpenReceivables :many
SELECT * FROM receivables
WHERE household_id = @household_id AND store_id = @store_id AND customer_id = @customer_id AND status = 'OPEN'
ORDER BY created_at, id;

-- name: UpdateReceivable :exec
-- The trigger refuses anything but a debt going down, once it is open (Q13).
UPDATE receivables SET remaining_amount = @remaining_amount, status = @status, closed_at = sqlc.narg(closed_at)
WHERE household_id = @household_id AND id = @id;

-- name: StoreDebtSummary :one
-- The store home page's "customers owing" card (M5 plan Q15).
SELECT count(DISTINCT customer_id)::int AS customer_count, coalesce(sum(remaining_amount), 0)::bigint AS total
FROM receivables
WHERE household_id = @household_id AND store_id = @store_id AND status = 'OPEN';

-- name: CustomerDebtByStore :many
-- What a customer still owes, per store of the household (UC-23).
SELECT store_id, sum(remaining_amount)::bigint AS debt
FROM receivables
WHERE household_id = @household_id AND customer_id = @customer_id AND status = 'OPEN'
GROUP BY store_id;
