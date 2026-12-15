-- Quantity stock: suppliers, stock levels, movements, purchase receipts and
-- stock counts (UC-12, UC-14, UC-15, domain/inventory.md). Quantities are
-- bigint thousandths (BR-34), money is bigint VND.

-- +goose Up
CREATE TABLE suppliers (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL REFERENCES households (id),
    name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    phone        text CHECK (phone ~ '^0[0-9]{9}$'),
    address      text NOT NULL DEFAULT '' CHECK (char_length(address) <= 200),
    note         text NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    created_at   timestamptz NOT NULL,
    UNIQUE (household_id, id)
);
CREATE INDEX suppliers_household ON suppliers (household_id, name);

-- The current stock of a product: a running total of its movements, kept so
-- that reading and locking it is one row. It is updated, never deleted.
CREATE TABLE stock_levels (
    household_id uuid NOT NULL,
    store_id     uuid NOT NULL,
    product_id   uuid NOT NULL,
    on_hand      bigint NOT NULL DEFAULT 0,
    -- NULL until the product is first received with a cost (BR-28).
    avg_cost     bigint CHECK (avg_cost >= 0),
    updated_at   timestamptz NOT NULL,
    PRIMARY KEY (store_id, product_id),
    FOREIGN KEY (household_id, store_id, product_id) REFERENCES products (household_id, store_id, id)
);

-- BR-37: every stock change, append-only.
CREATE TABLE stock_movements (
    id             uuid PRIMARY KEY,
    household_id   uuid NOT NULL,
    store_id       uuid NOT NULL,
    product_id     uuid NOT NULL,
    type           text NOT NULL CHECK (type IN ('RECEIPT', 'SALE', 'RECIPE_CONSUMPTION', 'SALE_REVERSAL', 'ADJUSTMENT')),
    quantity_delta bigint NOT NULL CHECK (quantity_delta <> 0),
    unit_cost      bigint NOT NULL CHECK (unit_cost >= 0),
    ref_type       text NOT NULL,
    ref_id         uuid NOT NULL,
    occurred_at    timestamptz NOT NULL,
    created_by     uuid NOT NULL REFERENCES users (id),
    -- The sign each type must have (domain/inventory.md).
    CHECK (CASE type
        WHEN 'RECEIPT' THEN quantity_delta > 0
        WHEN 'SALE_REVERSAL' THEN quantity_delta > 0
        WHEN 'SALE' THEN quantity_delta < 0
        WHEN 'RECIPE_CONSUMPTION' THEN quantity_delta < 0
        ELSE true END),
    FOREIGN KEY (household_id, store_id, product_id) REFERENCES products (household_id, store_id, id)
);
CREATE INDEX stock_movements_product ON stock_movements (store_id, product_id, occurred_at);
CREATE INDEX stock_movements_ref ON stock_movements (ref_type, ref_id);

-- Immutable once written; a mistake is corrected by a stock count (UC-12).
-- The id comes from the client (UUID v7), so sending a receipt twice finds
-- the first one instead of receiving the goods twice.
CREATE TABLE purchase_receipts (
    id                 uuid PRIMARY KEY,
    household_id       uuid NOT NULL,
    store_id           uuid NOT NULL,
    supplier_id        uuid,
    received_at        timestamptz NOT NULL,
    created_by         uuid NOT NULL REFERENCES users (id),
    note               text NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    total              bigint NOT NULL CHECK (total >= 0),
    payment_method     text NOT NULL CHECK (payment_method IN ('CASH', 'BANK_TRANSFER', 'EWALLET')),
    -- An entity_bank_accounts or entity_wallets row, depending on the method.
    payment_account_id uuid,
    CHECK (payment_account_id IS NULL OR payment_method <> 'CASH'),
    UNIQUE (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id) REFERENCES stores (household_id, id),
    FOREIGN KEY (household_id, supplier_id) REFERENCES suppliers (household_id, id)
);
-- History is listed newest first; UUID v7 ids sort by creation time.
CREATE INDEX purchase_receipts_store ON purchase_receipts (store_id, id DESC);
CREATE INDEX purchase_receipts_creator ON purchase_receipts (store_id, created_by, id DESC);

-- The user enters a line total; unit_cost = round(line_total / quantity) is
-- kept for display and as the movement's unit cost.
CREATE TABLE purchase_receipt_lines (
    household_id uuid NOT NULL,
    store_id     uuid NOT NULL,
    receipt_id   uuid NOT NULL,
    line_no      int NOT NULL CHECK (line_no > 0),
    product_id   uuid NOT NULL,
    quantity     bigint NOT NULL CHECK (quantity > 0),
    unit_cost    bigint NOT NULL CHECK (unit_cost >= 0),
    line_total   bigint NOT NULL CHECK (line_total >= 0),
    PRIMARY KEY (receipt_id, line_no),
    -- One line per product in a receipt.
    UNIQUE (receipt_id, product_id),
    FOREIGN KEY (household_id, store_id, receipt_id) REFERENCES purchase_receipts (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id, product_id) REFERENCES products (household_id, store_id, id)
);

CREATE TABLE stock_counts (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL,
    store_id     uuid NOT NULL,
    counted_at   timestamptz NOT NULL,
    created_by   uuid NOT NULL REFERENCES users (id),
    reason       text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 500),
    UNIQUE (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id) REFERENCES stores (household_id, id)
);
CREATE INDEX stock_counts_store ON stock_counts (store_id, id DESC);

CREATE TABLE stock_count_lines (
    household_id uuid NOT NULL,
    store_id     uuid NOT NULL,
    count_id     uuid NOT NULL,
    product_id   uuid NOT NULL,
    -- On hand when the count was confirmed.
    system_qty   bigint NOT NULL,
    counted_qty  bigint NOT NULL CHECK (counted_qty >= 0),
    delta        bigint NOT NULL,
    CHECK (delta = counted_qty - system_qty),
    PRIMARY KEY (count_id, product_id),
    FOREIGN KEY (household_id, store_id, count_id) REFERENCES stock_counts (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id, product_id) REFERENCES products (household_id, store_id, id)
);

ALTER TABLE suppliers ENABLE ROW LEVEL SECURITY;
ALTER TABLE stock_levels ENABLE ROW LEVEL SECURITY;
ALTER TABLE stock_movements ENABLE ROW LEVEL SECURITY;
ALTER TABLE purchase_receipts ENABLE ROW LEVEL SECURITY;
ALTER TABLE purchase_receipt_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE stock_counts ENABLE ROW LEVEL SECURITY;
ALTER TABLE stock_count_lines ENABLE ROW LEVEL SECURITY;

CREATE POLICY tenant ON suppliers
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON stock_levels
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON stock_movements
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON purchase_receipts
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON purchase_receipt_lines
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON stock_counts
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON stock_count_lines
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());

-- BR-37 and immutable receipts and counts: append-only for the application.
REVOKE UPDATE, DELETE, TRUNCATE ON stock_movements, purchase_receipts, purchase_receipt_lines,
    stock_counts, stock_count_lines FROM familyshop_app;
-- A stock level is the sum of its movements and a supplier is named by old
-- receipts: both stay.
REVOKE DELETE, TRUNCATE ON stock_levels, suppliers FROM familyshop_app;

-- +goose Down
DROP TABLE stock_count_lines;
DROP TABLE stock_counts;
DROP TABLE purchase_receipt_lines;
DROP TABLE purchase_receipts;
DROP TABLE stock_movements;
DROP TABLE stock_levels;
DROP TABLE suppliers;
