-- name: CreateInvitation :exec
INSERT INTO invitations (id, household_id, store_id, role, code_hash, status, created_by, created_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: FindInvitationHousehold :one
SELECT household_id FROM find_invitation_household(sqlc.arg(code_hash)::bytea) AS household_id
WHERE household_id IS NOT NULL;

-- name: GetInvitationByCodeForUpdate :one
SELECT * FROM invitations WHERE household_id = $1 AND code_hash = $2 FOR UPDATE;

-- name: GetInvitationForUpdate :one
SELECT * FROM invitations WHERE household_id = $1 AND id = $2 FOR UPDATE;

-- name: ListPendingInvitations :many
SELECT * FROM invitations
WHERE household_id = sqlc.arg(household_id) AND status = 'PENDING' AND expires_at > sqlc.arg(now)::timestamptz
ORDER BY created_at DESC;

-- name: SaveInvitation :execrows
UPDATE invitations SET status = $3, accepted_by = $4 WHERE household_id = $1 AND id = $2;
