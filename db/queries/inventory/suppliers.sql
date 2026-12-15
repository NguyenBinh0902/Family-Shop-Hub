-- name: CreateSupplier :exec
INSERT INTO suppliers (id, household_id, name, phone, address, note, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: GetSupplier :one
SELECT * FROM suppliers WHERE household_id = $1 AND id = $2;

-- name: ListSuppliers :many
-- q matches the name without regard to case or accents, or the phone.
SELECT * FROM suppliers
WHERE household_id = @household_id
  AND (sqlc.narg(q)::text IS NULL
       OR strpos(search_key(name), search_key(sqlc.narg(q))) > 0
       OR strpos(coalesce(phone, ''), sqlc.narg(q)) > 0)
ORDER BY search_key(name), name, id;
