-- name: CreateUser :exec
INSERT INTO users (id, phone, display_name, password_hash, status, created_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: GetUserByPhone :one
SELECT * FROM users WHERE phone = $1;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: UpdatePassword :execrows
UPDATE users SET password_hash = $2 WHERE id = $1;
