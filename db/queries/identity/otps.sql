-- name: CreateOTP :exec
INSERT INTO password_reset_otps (id, phone, code_hash, created_at, expires_at)
VALUES ($1, $2, $3, $4, $5);

-- name: LatestOTPForUpdate :one
SELECT * FROM password_reset_otps WHERE phone = $1
ORDER BY created_at DESC, id DESC LIMIT 1 FOR UPDATE;

-- name: CountOTPsSince :one
SELECT count(*) FROM password_reset_otps
WHERE phone = sqlc.arg(phone) AND created_at > sqlc.arg(since)::timestamptz;

-- name: SaveOTP :exec
UPDATE password_reset_otps SET attempts = $2, used_at = $3 WHERE id = $1;
