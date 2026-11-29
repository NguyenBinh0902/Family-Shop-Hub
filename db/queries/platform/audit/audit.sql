-- name: InsertAuditLog :exec
INSERT INTO audit_logs (id, household_id, store_id, actor_id, action, target_type, target_id, before, after, reason, occurred_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);
