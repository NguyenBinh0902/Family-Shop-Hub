-- name: InsertPurchaseReceipt :exec
INSERT INTO purchase_receipts (id, household_id, store_id, supplier_id, received_at, created_by, note, total,
    payment_method, payment_account_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: InsertPurchaseReceiptLines :exec
-- COPY is refused on tables with row-level security, so batches are
-- inserted from parallel arrays with unnest.
INSERT INTO purchase_receipt_lines (household_id, store_id, receipt_id, line_no, product_id, quantity, unit_cost, line_total)
SELECT @household_id, @store_id, @receipt_id, unnest(@line_nos::int[]), unnest(@product_ids::uuid[]),
    unnest(@quantities::bigint[]), unnest(@unit_costs::bigint[]), unnest(@line_totals::bigint[]);

-- name: GetPurchaseReceipt :one
SELECT r.*, s.name AS supplier_name
FROM purchase_receipts r LEFT JOIN suppliers s ON s.household_id = r.household_id AND s.id = r.supplier_id
WHERE r.household_id = $1 AND r.store_id = $2 AND r.id = $3;

-- name: ListPurchaseReceiptLines :many
SELECT l.*, p.name AS product_name, p.unit
FROM purchase_receipt_lines l JOIN products p ON p.id = l.product_id
WHERE l.household_id = $1 AND l.store_id = $2 AND l.receipt_id = $3
ORDER BY l.line_no;

-- name: ListPurchaseReceipts :many
-- Newest first, by keyset: pass the last id of the previous page as before.
-- created_by, when set, keeps only that user's receipts (staff, Q25).
SELECT r.*, s.name AS supplier_name
FROM purchase_receipts r LEFT JOIN suppliers s ON s.household_id = r.household_id AND s.id = r.supplier_id
WHERE r.household_id = @household_id AND r.store_id = @store_id
  AND (sqlc.narg(created_by)::uuid IS NULL OR r.created_by = sqlc.narg(created_by))
  AND (sqlc.narg(before)::uuid IS NULL OR r.id < sqlc.narg(before))
ORDER BY r.id DESC
LIMIT @row_limit;
