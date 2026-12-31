-- name: NextOrderNumber :one
-- The next number of the store's business day, from 1 each day (Q11). The
-- counter row stays locked until the order commits, so a rolled back order
-- gives its number back.
INSERT INTO sales_order_counters (household_id, store_id, business_date, last_no)
VALUES (@household_id, @store_id, @business_date, 1)
ON CONFLICT (store_id, business_date) DO UPDATE SET last_no = sales_order_counters.last_no + 1
RETURNING last_no;

-- name: InsertOrder :exec
INSERT INTO sales_orders (id, household_id, store_id, number, business_date, status, customer_id, customer_name,
    customer_phone, subtotal, discount_type, discount_value, discount_amount, total, note, request_hash, created_by,
    created_at, completed_by, completed_at)
VALUES (@id, @household_id, @store_id, @number, @business_date, 'COMPLETED', sqlc.narg(customer_id),
    sqlc.narg(customer_name), sqlc.narg(customer_phone), @subtotal, @discount_type, @discount_value, @discount_amount,
    @total, @note, @request_hash, @created_by, @created_at, @created_by, @created_at);

-- name: InsertOrderLines :exec
-- COPY is refused on tables with row-level security: batches use unnest.
-- serial_unit_ids, serials and warranty_untils carry the nil UUID, '' and
-- 0001-01-01 for "none" (M6): arrays from Go cannot hold NULL. options is
-- the snapshot of the line's options, a JSON array (UC-10, BR-16).
INSERT INTO sales_order_lines (household_id, store_id, order_id, line_no, product_id, product_name, unit, quantity,
    unit_price, line_total, unit_cost, cost_missing, serial_unit_id, serial, warranty_until, options)
SELECT @household_id, @store_id, @order_id, unnest(@line_nos::int[]), unnest(@product_ids::uuid[]),
    unnest(@product_names::text[]), unnest(@units::text[]), unnest(@quantities::bigint[]),
    unnest(@unit_prices::bigint[]), unnest(@line_totals::bigint[]), unnest(@unit_costs::bigint[]),
    unnest(@cost_missing::boolean[]),
    nullif(unnest(@serial_unit_ids::uuid[]), '00000000-0000-0000-0000-000000000000'::uuid),
    nullif(unnest(@serials::text[]), ''), nullif(unnest(@warranty_untils::date[]), '0001-01-01'::date),
    unnest(@options::jsonb[]);

-- name: InsertPayments :exec
-- account_ids, deposit_ids and tendered carry the nil UUID and -1 for
-- "none": arrays passed through unnest cannot hold NULL from Go.
INSERT INTO sales_payments (household_id, store_id, order_id, payment_no, method, account_id, amount, tendered, deposit_id)
SELECT @household_id, @store_id, @order_id, unnest(@payment_nos::int[]), unnest(@methods::text[]),
    nullif(unnest(@account_ids::uuid[]), '00000000-0000-0000-0000-000000000000'::uuid),
    unnest(@amounts::bigint[]), nullif(unnest(@tendered::bigint[]), -1),
    nullif(unnest(@deposit_ids::uuid[]), '00000000-0000-0000-0000-000000000000'::uuid);

-- name: GetOrder :one
-- The seller's name comes from users, which are never deleted: an order
-- still names a member who has since been removed (UC-04).
SELECT o.*, u.display_name AS seller_name, r.reason AS cancel_reason, r.total AS reversal_total,
    cu.display_name AS cancelled_by_name
FROM sales_orders o
JOIN users u ON u.id = o.created_by
LEFT JOIN sales_reversals r ON r.id = o.reversal_id
LEFT JOIN users cu ON cu.id = r.created_by
WHERE o.household_id = @household_id AND o.store_id = @store_id AND o.id = @id;

-- name: GetOrderForUpdate :one
-- Locks the order before cancelling it, so that two cancellations queue.
SELECT * FROM sales_orders
WHERE household_id = @household_id AND store_id = @store_id AND id = @id
FOR UPDATE;

-- name: ListOrderLines :many
SELECT * FROM sales_order_lines
WHERE household_id = @household_id AND store_id = @store_id AND order_id = @order_id
ORDER BY line_no;

-- name: ListPayments :many
-- The account's name and last four characters, also for an account no
-- longer in use: the order keeps naming it.
SELECT p.*, coalesce(b.bank_name, w.provider, '')::text AS account_name,
    right(coalesce(b.account_number, w.account, ''), 4)::text AS account_last4
FROM sales_payments p
LEFT JOIN entity_bank_accounts b ON p.method = 'BANK_TRANSFER' AND b.id = p.account_id
LEFT JOIN entity_wallets w ON p.method = 'EWALLET' AND w.id = p.account_id
WHERE p.household_id = @household_id AND p.store_id = @store_id AND p.order_id = @order_id
ORDER BY p.payment_no;

-- name: ListOrders :many
-- Orders of one business day, newest first, by keyset: pass the last id of
-- the previous page as before. created_by keeps one user's orders (staff,
-- Q2); status is optional.
SELECT o.*, u.display_name AS seller_name
FROM sales_orders o JOIN users u ON u.id = o.created_by
WHERE o.household_id = @household_id AND o.store_id = @store_id AND o.business_date = @business_date
  AND (sqlc.narg(created_by)::uuid IS NULL OR o.created_by = sqlc.narg(created_by))
  AND (sqlc.narg(status)::text IS NULL OR o.status = sqlc.narg(status))
  AND (sqlc.narg(before)::uuid IS NULL OR o.id < sqlc.narg(before))
ORDER BY o.id DESC
LIMIT @row_limit;

-- name: CancelOrder :execrows
-- The only change an order ever sees (BR-15); the trigger refuses any other.
UPDATE sales_orders SET status = 'CANCELLED', cancelled_at = @cancelled_at, reversal_id = @reversal_id
WHERE household_id = @household_id AND store_id = @store_id AND id = @id;

-- name: ListCustomerOrders :many
-- A customer's orders at one store, newest first by keyset (UC-23). Staff
-- see them all here but open only their own (M5 plan Q8).
SELECT o.*, u.display_name AS seller_name
FROM sales_orders o JOIN users u ON u.id = o.created_by
WHERE o.household_id = @household_id AND o.store_id = @store_id AND o.customer_id = @customer_id
  AND (sqlc.narg(before)::uuid IS NULL OR o.id < sqlc.narg(before))
ORDER BY o.id DESC
LIMIT @row_limit;

-- name: CustomerPurchases :many
-- What a customer bought, per store: completed orders only, a cancelled
-- one counts for nothing (UC-23). store_id is optional: none means every
-- store of the household.
SELECT o.store_id, count(*)::int AS order_count, sum(o.total)::bigint AS total
FROM sales_orders o
WHERE o.household_id = @household_id AND o.customer_id = @customer_id AND o.status = 'COMPLETED'
  AND (sqlc.narg(store_id)::uuid IS NULL OR o.store_id = sqlc.narg(store_id))
GROUP BY o.store_id;

-- name: ListOrderLabels :many
-- UC-25: the number and customer of orders that sold units, for the
-- warranty lookup. Any store of the household.
SELECT id, number, customer_name, customer_phone, completed_at, status FROM sales_orders
WHERE household_id = @household_id AND id = ANY(@ids::uuid[]);
