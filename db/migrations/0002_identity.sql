-- Identity: users, sessions, households, memberships, invitations (M1).

-- +goose Up

-- The authenticated user of the transaction, set by platform/db.InUserTx.
-- Lets a user read their own memberships before a household is chosen.
CREATE FUNCTION app_current_user() RETURNS uuid
    LANGUAGE sql STABLE
    AS $$ SELECT nullif(current_setting('app.user_id', true), '')::uuid $$;

-- Outside any tenant (identity.md): a user may belong to many households.
CREATE TABLE users (
    id            uuid PRIMARY KEY,
    phone         text NOT NULL UNIQUE CHECK (phone ~ '^0[0-9]{9}$'),
    display_name  text NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 80),
    password_hash text NOT NULL,
    status        text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'DISABLED')),
    created_at    timestamptz NOT NULL
);

CREATE TABLE sessions (
    token_hash   bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    user_id      uuid NOT NULL REFERENCES users (id),
    created_at   timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL,
    expires_at   timestamptz NOT NULL,
    revoked_at   timestamptz
);
CREATE INDEX sessions_user ON sessions (user_id) WHERE revoked_at IS NULL;

-- Keyed by phone, not user: unknown numbers are counted too, so a lockout
-- does not reveal which numbers have accounts (NFR-12). failed_at holds the
-- recent failures, for a true sliding 15-minute window.
CREATE TABLE login_attempts (
    phone        text PRIMARY KEY,
    failed_at    timestamptz[] NOT NULL DEFAULT '{}',
    locked_until timestamptz
);

CREATE TABLE password_reset_otps (
    id         uuid PRIMARY KEY,
    phone      text NOT NULL,
    code_hash  text NOT NULL,
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    attempts   int NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 5),
    used_at    timestamptz
);
CREATE INDEX password_reset_otps_phone ON password_reset_otps (phone, created_at DESC);

CREATE TABLE households (
    id          uuid PRIMARY KEY,
    name        text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    plan_code   text NOT NULL DEFAULT 'FREE',
    max_stores  int NOT NULL DEFAULT 5 CHECK (max_stores > 0),
    max_members int NOT NULL DEFAULT 20 CHECK (max_members > 0),
    status      text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'SUSPENDED')),
    created_at  timestamptz NOT NULL
);

-- store_id gets its foreign key in M2, when stores exists.
CREATE TABLE memberships (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL REFERENCES households (id),
    user_id      uuid NOT NULL REFERENCES users (id),
    store_id     uuid,
    role         text NOT NULL CHECK (role IN ('OWNER', 'MANAGER', 'STAFF')),
    status       text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'REVOKED')),
    created_at   timestamptz NOT NULL,
    revoked_at   timestamptz,
    revoked_by   uuid REFERENCES users (id),
    CHECK ((role = 'OWNER') = (store_id IS NULL)),
    CHECK ((status = 'REVOKED') = (revoked_at IS NOT NULL)),
    CHECK ((status = 'REVOKED') = (revoked_by IS NOT NULL))
);
CREATE UNIQUE INDEX memberships_active ON memberships (household_id, user_id, store_id)
    NULLS NOT DISTINCT WHERE status = 'ACTIVE';
CREATE INDEX memberships_user ON memberships (user_id) WHERE status = 'ACTIVE';

-- EXPIRED is derived from expires_at when reading, so it is never stored.
CREATE TABLE invitations (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL REFERENCES households (id),
    store_id     uuid,
    role         text NOT NULL CHECK (role IN ('OWNER', 'MANAGER', 'STAFF')),
    code_hash    bytea NOT NULL UNIQUE CHECK (octet_length(code_hash) = 32),
    status       text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'ACCEPTED', 'REVOKED')),
    created_by   uuid NOT NULL REFERENCES users (id),
    created_at   timestamptz NOT NULL,
    expires_at   timestamptz NOT NULL,
    accepted_by  uuid REFERENCES users (id),
    CHECK ((role = 'OWNER') = (store_id IS NULL)),
    CHECK ((status = 'ACCEPTED') = (accepted_by IS NOT NULL))
);
CREATE INDEX invitations_household ON invitations (household_id);

ALTER TABLE households ENABLE ROW LEVEL SECURITY;
ALTER TABLE memberships ENABLE ROW LEVEL SECURITY;
ALTER TABLE invitations ENABLE ROW LEVEL SECURITY;

CREATE POLICY tenant ON households
    USING (id = app_current_household()) WITH CHECK (id = app_current_household());
CREATE POLICY tenant ON memberships
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON invitations
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());

-- Read-only view of one's own memberships, needed before the household is
-- known (GET /me, tenant middleware). SELECT only: it never permits a write.
CREATE POLICY own_memberships ON memberships FOR SELECT
    USING (user_id = app_current_user() AND status = 'ACTIVE');
CREATE POLICY own_households ON households FOR SELECT
    USING (EXISTS (
        SELECT 1 FROM memberships m
        WHERE m.household_id = households.id
          AND m.user_id = app_current_user()
          AND m.status = 'ACTIVE'));

-- An invitee holds a code but no household yet. SECURITY DEFINER bypasses RLS
-- for this one lookup, and reveals only the household id of a known code. The
-- fixed search_path stops a caller from substituting its own tables.
CREATE FUNCTION find_invitation_household(hash bytea) RETURNS uuid
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path = pg_catalog, pg_temp
    AS $$ SELECT household_id FROM public.invitations WHERE code_hash = hash $$;
REVOKE EXECUTE ON FUNCTION find_invitation_household(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION find_invitation_household(bytea) TO familyshop_app;

-- These rows are history: status changes, they are never deleted (NFR-07).
REVOKE DELETE ON users, households, memberships, invitations FROM familyshop_app;

-- +goose Down
DROP FUNCTION find_invitation_household(bytea);
DROP TABLE invitations;
DROP POLICY own_households ON households;
DROP TABLE memberships;
DROP TABLE households;
DROP TABLE password_reset_otps;
DROP TABLE login_attempts;
DROP TABLE sessions;
DROP TABLE users;
DROP FUNCTION app_current_user();
