-- name: InsertItem :exec
INSERT INTO items (id, name, price) VALUES ($1, $2, $3);
