-- Customers, debts and debt collections (UC-22, UC-23, UC-24,
-- domain/customer.md), and manual cash entries (UC-26). Customers belong to
-- the household (BR-20); debts and collections to the store that sold
-- (BR-21, BR-22). Money is bigint VND.

-- +goose Up
CREATE TABLE customers (
    id                  uuid PRIMARY KEY,
    household_id        uuid NOT NULL REFERENCES households (id),
    name                text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    -- kernel.Phone: digits only, "0" first. Unique in the household (BR-20).
    phone               text CHECK (phone ~ '^0[0-9]{9}$'),
    note                text NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    -- Set by the first sale or debt; such a customer is never deleted.
    has_transactions    boolean NOT NULL DEFAULT false,
    created_in_store_id uuid NOT NULL,
    created_by          uuid NOT NULL REFERENCES users (id),
    created_at          timestamptz NOT NULL,
    updated_at          timestamptz NOT NULL,
    UNIQUE (household_id, id),
    FOREIGN KEY (household_id, created_in_store_id) REFERENCES stores (household_id, id)
);
CREATE UNIQUE INDEX customers_phone ON customers (household_id, phone) WHERE phone IS NOT NULL;
-- Search by the first digits of a phone, or by a name without accents (M5 plan Q7).
CREATE INDEX customers_phone_prefix ON customers (household_id, phone text_pattern_ops);
CREATE INDEX customers_name_key ON customers (household_id, search_key(name));

ALTER TABLE sales_orders ADD FOREIGN KEY (household_id, customer_id) REFERENCES customers (household_id, id);
-- The customer as the receipt names them, like the product names on its
-- lines (BR-10): renaming a customer later does not rewrite old receipts.
ALTER TABLE sales_orders ADD COLUMN customer_name text, ADD COLUMN customer_phone text;
ALTER TABLE sales_orders ADD CONSTRAINT sales_orders_customer_snapshot
    CHECK ((customer_id IS NULL) = (customer_name IS NULL) AND (customer_phone IS NULL OR customer_id IS NOT NULL));
CREATE INDEX sales_orders_customer ON sales_orders (store_id, customer_id, completed_at) WHERE customer_id IS NOT NULL;

-- One per order sold on credit (M5 plan Q1): what the debt was, and what
-- is left of it.
CREATE TABLE receivables (
    id               uuid PRIMARY KEY,
    household_id     uuid NOT NULL,
    store_id         uuid NOT NULL,
    customer_id      uuid NOT NULL,
    order_id         uuid NOT NULL UNIQUE,
    -- The order's number, so the customer's debts list without reading Sales.
    order_number     text NOT NULL,
    original_amount  bigint NOT NULL CHECK (original_amount > 0),
    remaining_amount bigint NOT NULL CHECK (remaining_amount BETWEEN 0 AND original_amount),
    status           text NOT NULL CHECK (status IN ('OPEN', 'PAID', 'VOIDED')),
    created_at       timestamptz NOT NULL,
    -- When it was paid off or voided.
    closed_at        timestamptz,
    CHECK ((status = 'OPEN') = (closed_at IS NULL)),
    CHECK (status <> 'PAID' OR remaining_amount = 0),
    CHECK (status <> 'VOIDED' OR remaining_amount = original_amount),
    UNIQUE (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id) REFERENCES stores (household_id, id),
    FOREIGN KEY (household_id, customer_id) REFERENCES customers (household_id, id),
    FOREIGN KEY (household_id, store_id, order_id) REFERENCES sales_orders (household_id, store_id, id)
);
-- Oldest first, the order collections are allocated in (BR-22).
CREATE INDEX receivables_open ON receivables (store_id, customer_id, created_at, id) WHERE status = 'OPEN';

-- A debt only goes down, and ends once: paid off, or voided while nothing
-- was collected (M5 plan Q9, Q13).
-- +goose StatementBegin
CREATE FUNCTION receivables_guard() RETURNS trigger
    LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.status <> 'OPEN' THEN
        RAISE EXCEPTION 'receivable % is already %', OLD.id, OLD.status USING ERRCODE = 'check_violation';
    END IF;
    IF NEW.remaining_amount > OLD.remaining_amount THEN
        RAISE EXCEPTION 'receivable % cannot grow', OLD.id USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER receivables_guard BEFORE UPDATE ON receivables
    FOR EACH ROW EXECUTE FUNCTION receivables_guard();

-- UC-24: money a customer paid towards their debts at one store. Chosen by
-- the client as a UUID v7, like orders (BR-17).
CREATE TABLE debt_collections (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL,
    store_id     uuid NOT NULL,
    customer_id  uuid NOT NULL,
    amount       bigint NOT NULL CHECK (amount > 0),
    method       text NOT NULL CHECK (method IN ('CASH', 'BANK_TRANSFER', 'EWALLET')),
    account_id   uuid,
    note         text NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    -- What the customer still owed at the store afterwards, as the receipt
    -- prints it.
    debt_after   bigint NOT NULL CHECK (debt_after >= 0),
    request_hash bytea NOT NULL CHECK (octet_length(request_hash) = 32),
    created_by   uuid NOT NULL REFERENCES users (id),
    created_at   timestamptz NOT NULL,
    CHECK (account_id IS NULL OR method <> 'CASH'),
    UNIQUE (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id) REFERENCES stores (household_id, id),
    FOREIGN KEY (household_id, customer_id) REFERENCES customers (household_id, id)
);
CREATE INDEX debt_collections_customer ON debt_collections (store_id, customer_id, created_at);

CREATE TABLE debt_collection_allocations (
    household_id  uuid NOT NULL,
    store_id      uuid NOT NULL,
    collection_id uuid NOT NULL,
    receivable_id uuid NOT NULL,
    amount        bigint NOT NULL CHECK (amount > 0),
    PRIMARY KEY (collection_id, receivable_id),
    FOREIGN KEY (household_id, store_id, collection_id) REFERENCES debt_collections (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id, receivable_id) REFERENCES receivables (household_id, store_id, id)
);
CREATE INDEX debt_collection_allocations_receivable ON debt_collection_allocations (receivable_id);

-- UC-26: manual entries are chosen by the client as a UUID v7 and resent
-- safely, like receipts; system entries have no hash.
ALTER TABLE cash_entries ADD COLUMN request_hash bytea CHECK (octet_length(request_hash) = 32);
ALTER TABLE cash_entries ADD CONSTRAINT cash_entries_manual_hash CHECK (source = 'SYSTEM' OR request_hash IS NOT NULL);
CREATE INDEX cash_entries_adjusts ON cash_entries (adjusts_entry_id) WHERE adjusts_entry_id IS NOT NULL;

ALTER TABLE customers ENABLE ROW LEVEL SECURITY;
ALTER TABLE receivables ENABLE ROW LEVEL SECURITY;
ALTER TABLE debt_collections ENABLE ROW LEVEL SECURITY;
ALTER TABLE debt_collection_allocations ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON customers
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON receivables
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON debt_collections
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON debt_collection_allocations
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());

-- Customers are edited but never deleted (domain/customer.md). A debt
-- changes only in what is left and how it ended (Q13); a collection is
-- written once (BR-23).
REVOKE DELETE, TRUNCATE ON customers FROM familyshop_app;
REVOKE UPDATE, DELETE, TRUNCATE ON receivables, debt_collections, debt_collection_allocations FROM familyshop_app;
GRANT UPDATE (remaining_amount, status, closed_at) ON receivables TO familyshop_app;

-- +goose Down
-- Manual entries and adjustments are M5's (UC-26) and lose the request hash
-- that 0010 requires of them; collection entries lose their document. They
-- go with the rollback; one statement, so adjustments go with their entry.
DELETE FROM cash_entries WHERE source = 'MANUAL' OR ref_type = 'debt_collection';
DROP INDEX cash_entries_adjusts;
ALTER TABLE cash_entries DROP CONSTRAINT cash_entries_manual_hash;
ALTER TABLE cash_entries DROP COLUMN request_hash;
DROP TABLE debt_collection_allocations;
DROP TABLE debt_collections;
DROP TABLE receivables;
DROP FUNCTION receivables_guard();
DROP INDEX sales_orders_customer;
ALTER TABLE sales_orders DROP CONSTRAINT sales_orders_customer_snapshot;
ALTER TABLE sales_orders DROP COLUMN customer_name, DROP COLUMN customer_phone;
ALTER TABLE sales_orders DROP CONSTRAINT sales_orders_household_id_customer_id_fkey;
-- The customers go, so the orders forget theirs, as every M4 order had none;
-- otherwise applying 0010 again fails on its foreign key. The guard allows
-- no other UPDATE of an order, so it is lifted for this one statement.
ALTER TABLE sales_orders DISABLE TRIGGER sales_orders_guard;
UPDATE sales_orders SET customer_id = NULL WHERE customer_id IS NOT NULL;
ALTER TABLE sales_orders ENABLE TRIGGER sales_orders_guard;
DROP TABLE customers;
