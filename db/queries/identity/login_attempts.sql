-- name: EnsureLoginAttempts :exec
INSERT INTO login_attempts (phone) VALUES ($1) ON CONFLICT (phone) DO NOTHING;

-- name: LockLoginAttempts :one
-- Call EnsureLoginAttempts first so there is always a row to lock.
SELECT * FROM login_attempts WHERE phone = $1 FOR UPDATE;

-- name: SaveLoginAttempts :exec
UPDATE login_attempts SET failed_at = $2, locked_until = $3 WHERE phone = $1;
