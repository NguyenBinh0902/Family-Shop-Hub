-- name: InsertReversal :exec
INSERT INTO sales_reversals (id, household_id, store_id, order_id, reason, total, created_by, created_at)
VALUES (@id, @household_id, @store_id, @order_id, @reason, @total, @created_by, @created_at);

-- name: InsertReversalLines :exec
INSERT INTO sales_reversal_lines (household_id, store_id, reversal_id, line_no, quantity, amount, unit_cost)
SELECT @household_id, @store_id, @reversal_id, unnest(@line_nos::int[]), unnest(@quantities::bigint[]),
    unnest(@amounts::bigint[]), unnest(@unit_costs::bigint[]);
