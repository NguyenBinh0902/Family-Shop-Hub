-- name: CreateCategory :exec
INSERT INTO categories (id, household_id, store_id, name, sort_order, created_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListCategories :many
SELECT * FROM categories WHERE household_id = $1 AND store_id = $2 ORDER BY sort_order, search_key(name), name, id;

-- name: GetCategory :one
SELECT * FROM categories WHERE household_id = $1 AND store_id = $2 AND id = $3;

-- name: RenameCategory :execrows
UPDATE categories SET name = $4 WHERE household_id = $1 AND store_id = $2 AND id = $3;

-- name: DeleteCategory :execrows
-- Products of the category become uncategorised (ON DELETE SET NULL).
DELETE FROM categories WHERE household_id = $1 AND store_id = $2 AND id = $3;

-- name: SetCategoryOrder :execrows
-- Sets sort_order to each id's position in ids (0-based).
UPDATE categories c SET sort_order = o.pos - 1
FROM unnest(@ids::uuid[]) WITH ORDINALITY AS o(id, pos)
WHERE c.household_id = @household_id AND c.store_id = @store_id AND c.id = o.id;

-- name: NextCategorySortOrder :one
SELECT coalesce(max(sort_order) + 1, 0)::int FROM categories WHERE household_id = $1 AND store_id = $2;
