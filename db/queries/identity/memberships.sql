-- name: CreateMembership :exec
INSERT INTO memberships (id, household_id, user_id, store_id, role, status, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: GetMembershipForUpdate :one
SELECT * FROM memberships WHERE household_id = $1 AND id = $2 FOR UPDATE;

-- name: ListMembers :many
SELECT m.id, m.user_id, m.store_id, m.role, m.created_at, u.display_name, u.phone
FROM memberships m JOIN users u ON u.id = m.user_id
WHERE m.household_id = $1 AND m.status = 'ACTIVE'
ORDER BY search_key(u.display_name), u.display_name, m.user_id, m.created_at;

-- name: ListMembershipsOfUser :many
SELECT * FROM memberships
WHERE household_id = $1 AND user_id = $2 AND status = 'ACTIVE'
ORDER BY created_at;

-- name: ListOwnMemberships :many
-- For GET /me, inside InUserTx: spans households, so it filters by user.
SELECT m.id, m.household_id, m.store_id, m.role, h.name AS household_name, h.status AS household_status
FROM memberships m JOIN households h ON h.id = m.household_id
WHERE m.user_id = $1 AND m.status = 'ACTIVE'
ORDER BY search_key(h.name), h.name, h.id, m.created_at;

-- name: RevokeMembership :execrows
UPDATE memberships SET status = 'REVOKED', revoked_at = $3, revoked_by = $4
WHERE household_id = $1 AND id = $2 AND status = 'ACTIVE';

-- name: CountActiveOwners :one
SELECT count(*) FROM memberships
WHERE household_id = $1 AND role = 'OWNER' AND status = 'ACTIVE';

-- name: CountActiveMembers :one
SELECT count(DISTINCT user_id) FROM memberships
WHERE household_id = $1 AND status = 'ACTIVE';
