-- name: SalesOfDay :one
-- A business day's sales (domain/reporting.md, BR-25, BR-29): orders
-- completed that day, less the reversals recorded that day, whichever day
-- their order was sold. created_by keeps one seller's orders (staff, Q6).
-- day_start and day_end bound the day in UTC.
SELECT
    (SELECT count(*) FROM sales_orders o
        WHERE o.household_id = @household_id AND o.store_id = @store_id
          AND o.completed_at >= @day_start AND o.completed_at < @day_end
          AND (sqlc.narg(created_by)::uuid IS NULL OR o.created_by = sqlc.narg(created_by)))::int AS order_count,
    (SELECT count(*) FROM sales_reversals r JOIN sales_orders o ON o.id = r.order_id
        WHERE r.household_id = @household_id AND r.store_id = @store_id
          AND r.created_at >= @day_start AND r.created_at < @day_end
          AND (sqlc.narg(created_by)::uuid IS NULL OR o.created_by = sqlc.narg(created_by)))::int AS cancelled_count,
    ((SELECT coalesce(sum(o.total), 0) FROM sales_orders o
        WHERE o.household_id = @household_id AND o.store_id = @store_id
          AND o.completed_at >= @day_start AND o.completed_at < @day_end
          AND (sqlc.narg(created_by)::uuid IS NULL OR o.created_by = sqlc.narg(created_by)))
     - (SELECT coalesce(sum(r.total), 0) FROM sales_reversals r JOIN sales_orders o ON o.id = r.order_id
        WHERE r.household_id = @household_id AND r.store_id = @store_id
          AND r.created_at >= @day_start AND r.created_at < @day_end
          AND (sqlc.narg(created_by)::uuid IS NULL OR o.created_by = sqlc.narg(created_by))))::bigint AS revenue;
