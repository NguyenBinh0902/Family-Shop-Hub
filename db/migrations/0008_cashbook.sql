-- Cash entries (domain/cashbook.md). M3 writes only the SYSTEM entry of a
-- purchase receipt (BR-32); the table is complete so that M5 does not have to
-- migrate it again.

-- +goose Up
CREATE TABLE cash_entries (
    id               uuid PRIMARY KEY,
    household_id     uuid NOT NULL,
    store_id         uuid NOT NULL,
    direction        text NOT NULL CHECK (direction IN ('INCOME', 'EXPENSE')),
    category         text NOT NULL,
    -- An adjustment may be negative (BR-23); any other entry is positive.
    amount           bigint NOT NULL CHECK (amount <> 0),
    method           text NOT NULL CHECK (method IN ('CASH', 'BANK_TRANSFER', 'EWALLET')),
    -- An entity_bank_accounts or entity_wallets row, depending on the method.
    account_id       uuid,
    -- Business date in Asia/Ho_Chi_Minh.
    occurred_on      date NOT NULL,
    note             text NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    source           text NOT NULL CHECK (source IN ('MANUAL', 'SYSTEM')),
    ref_type         text,
    ref_id           uuid,
    adjusts_entry_id uuid,
    created_by       uuid NOT NULL REFERENCES users (id),
    created_at       timestamptz NOT NULL,
    -- Each category belongs to one direction (domain/cashbook.md).
    CHECK (CASE direction
        WHEN 'EXPENSE' THEN category IN ('SALARY', 'RENT', 'UTILITIES', 'OTHER_EXPENSE', 'PURCHASE_PAYMENT', 'DEPOSIT_REFUND')
        ELSE category IN ('OTHER_INCOME', 'DEBT_COLLECTION', 'DEPOSIT_RECEIVED') END),
    CHECK (amount > 0 OR adjusts_entry_id IS NOT NULL),
    CHECK (adjusts_entry_id IS NULL OR note <> ''),
    CHECK (account_id IS NULL OR method <> 'CASH'),
    CHECK ((ref_type IS NULL) = (ref_id IS NULL)),
    CHECK (source = 'MANUAL' OR ref_id IS NOT NULL),
    UNIQUE (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id) REFERENCES stores (household_id, id),
    FOREIGN KEY (household_id, store_id, adjusts_entry_id) REFERENCES cash_entries (household_id, store_id, id)
);
CREATE INDEX cash_entries_store_day ON cash_entries (store_id, occurred_on);
-- A document produces at most one system entry of each category.
CREATE UNIQUE INDEX cash_entries_system_ref ON cash_entries (ref_type, ref_id, category) WHERE source = 'SYSTEM';

ALTER TABLE cash_entries ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON cash_entries
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());

-- BR-23: entries are corrected by an adjusting entry, never changed.
REVOKE UPDATE, DELETE, TRUNCATE ON cash_entries FROM familyshop_app;

-- +goose Down
DROP TABLE cash_entries;
