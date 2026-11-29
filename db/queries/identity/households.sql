-- name: CreateHousehold :exec
INSERT INTO households (id, name, plan_code, max_stores, max_members, status, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: GetHousehold :one
SELECT * FROM households WHERE id = $1;

-- name: LockHousehold :one
-- Serializes changes to a household's members, so counting them is safe
-- (BR-27, BR-36).
SELECT * FROM households WHERE id = $1 FOR UPDATE;
