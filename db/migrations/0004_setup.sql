-- Business setup: business entities with their bank accounts and wallets,
-- and stores (UC-05 to UC-08, domain/setup.md).

-- +goose Up
CREATE TABLE business_entities (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL REFERENCES households (id),
    legal_name   text NOT NULL CHECK (char_length(legal_name) BETWEEN 1 AND 200),
    owner_name   text NOT NULL CHECK (char_length(owner_name) BETWEEN 1 AND 120),
    -- TAX-03: digits only, 10 to 13; may be added later.
    tax_code     text CHECK (tax_code ~ '^[0-9]{10,13}$'),
    address      text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL,
    UNIQUE (household_id, id)
);

-- Separate tables because payments reference an account or wallet by id
-- (TAX-02). They are never deleted: INACTIVE keeps history readable.
CREATE TABLE entity_bank_accounts (
    id                 uuid PRIMARY KEY,
    household_id       uuid NOT NULL,
    business_entity_id uuid NOT NULL,
    bank_name          text NOT NULL CHECK (char_length(bank_name) BETWEEN 1 AND 120),
    account_number     text NOT NULL CHECK (account_number ~ '^[0-9A-Za-z]{4,30}$'),
    account_holder     text NOT NULL CHECK (char_length(account_holder) BETWEEN 1 AND 120),
    status             text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'INACTIVE')),
    created_at         timestamptz NOT NULL,
    FOREIGN KEY (household_id, business_entity_id) REFERENCES business_entities (household_id, id) ON DELETE CASCADE
);

CREATE TABLE entity_wallets (
    id                 uuid PRIMARY KEY,
    household_id       uuid NOT NULL,
    business_entity_id uuid NOT NULL,
    provider           text NOT NULL CHECK (char_length(provider) BETWEEN 1 AND 60),
    account            text NOT NULL CHECK (char_length(account) BETWEEN 1 AND 60),
    status             text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'INACTIVE')),
    created_at         timestamptz NOT NULL,
    FOREIGN KEY (household_id, business_entity_id) REFERENCES business_entities (household_id, id) ON DELETE CASCADE
);

CREATE TABLE stores (
    id                         uuid PRIMARY KEY,
    household_id               uuid NOT NULL REFERENCES households (id),
    business_entity_id         uuid NOT NULL,
    name                       text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    address                    text NOT NULL DEFAULT '',
    phone                      text CHECK (phone ~ '^0[0-9]{9}$'),
    color                      text NOT NULL CHECK (color IN ('red', 'orange', 'amber', 'green', 'teal', 'blue', 'violet', 'pink')),
    store_type_code            text NOT NULL,
    store_type_version         int NOT NULL CHECK (store_type_version > 0),
    costing_method             text NOT NULL DEFAULT 'WEIGHTED_AVERAGE' CHECK (costing_method IN ('WEIGHTED_AVERAGE')),
    costing_locked_at          timestamptz,
    allow_negative_stock       boolean NOT NULL,
    staff_discount_cap_percent int NOT NULL DEFAULT 0 CHECK (staff_discount_cap_percent BETWEEN 0 AND 100),
    has_transactions           boolean NOT NULL DEFAULT false,
    status                     text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'SUSPENDED', 'CLOSED')),
    created_at                 timestamptz NOT NULL,
    updated_at                 timestamptz NOT NULL,
    closed_at                  timestamptz,
    CHECK ((status = 'CLOSED') = (closed_at IS NOT NULL)),
    UNIQUE (household_id, id),
    -- BR-03: a store belongs to exactly one business entity of its household.
    FOREIGN KEY (household_id, business_entity_id) REFERENCES business_entities (household_id, id)
);
CREATE INDEX stores_household ON stores (household_id);

-- Store roles and invitations name a store of the same household: the
-- composite key makes a store of another household impossible.
ALTER TABLE memberships ADD FOREIGN KEY (household_id, store_id) REFERENCES stores (household_id, id);
ALTER TABLE invitations ADD FOREIGN KEY (household_id, store_id) REFERENCES stores (household_id, id);

ALTER TABLE business_entities ENABLE ROW LEVEL SECURITY;
ALTER TABLE entity_bank_accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE entity_wallets ENABLE ROW LEVEL SECURITY;
ALTER TABLE stores ENABLE ROW LEVEL SECURITY;

CREATE POLICY tenant ON business_entities
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON entity_bank_accounts
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON entity_wallets
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON stores
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());

-- Read-only view of the stores a user may enter, before the household is
-- known (ADR-0005): every store of a household they own, or the store where
-- they hold a role. Used by the store switcher and the tenant middleware.
CREATE POLICY own_stores ON stores FOR SELECT
    USING (EXISTS (
        SELECT 1 FROM memberships m
        WHERE m.household_id = stores.household_id
          AND m.user_id = app_current_user()
          AND m.status = 'ACTIVE'
          AND (m.role = 'OWNER' OR m.store_id = stores.id)));

-- Closing a store or retiring an account changes a status (BR-05, TAX-02).
REVOKE DELETE ON stores, entity_bank_accounts, entity_wallets FROM familyshop_app;

-- +goose Down
-- Store-level roles and invitations mean nothing without their stores, and
-- left behind they would break the foreign keys when migrating up again.
DELETE FROM invitations WHERE store_id IS NOT NULL;
DELETE FROM memberships WHERE store_id IS NOT NULL;
ALTER TABLE invitations DROP CONSTRAINT invitations_household_id_store_id_fkey;
ALTER TABLE memberships DROP CONSTRAINT memberships_household_id_store_id_fkey;
DROP TABLE stores;
DROP TABLE entity_wallets;
DROP TABLE entity_bank_accounts;
DROP TABLE business_entities;
