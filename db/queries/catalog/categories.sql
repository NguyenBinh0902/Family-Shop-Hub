-- name: CreateCategory :exec
INSERT INTO categories (id, household_id, store_id, name, sort_order, created_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListCategories :many
SELECT * FROM categories WHERE household_id = $1 AND store_id = $2 ORDER BY sort_order, name, id;
