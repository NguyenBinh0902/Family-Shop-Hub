-- Serial goods (M6): one row per phone or motorbike received (UC-13), sold
-- (UC-18), held by a deposit (UC-19) and looked up for warranty (UC-25);
-- domain/inventory.md, domain/sales.md. Money is bigint VND, quantities
-- thousandths.

-- +goose Up
CREATE TABLE serial_units (
    id                  uuid PRIMARY KEY,
    household_id        uuid NOT NULL,
    store_id            uuid NOT NULL,
    product_id          uuid NOT NULL,
    -- kernel.NormalizeSerial: no spaces or dashes, upper case (M6 plan Q6).
    serial              text NOT NULL CHECK (serial ~ '^[A-Z0-9]{4,40}$'),
    -- What this unit cost: it is the cost of goods sold for it (BR-09).
    unit_cost           bigint NOT NULL CHECK (unit_cost >= 0),
    status              text NOT NULL CHECK (status IN ('IN_STOCK', 'RESERVED', 'SOLD', 'RETURNED')),
    receipt_id          uuid NOT NULL,
    -- The order line that sold it, while it is sold.
    sold_order_id       uuid,
    sold_line_no        int,
    sold_at             timestamptz,
    -- The last day of warranty (BR-12), while it is sold.
    warranty_until      date,
    reserved_deposit_id uuid,
    created_at          timestamptz NOT NULL,
    CHECK ((status = 'SOLD') = (sold_order_id IS NOT NULL)),
    CHECK ((sold_order_id IS NULL) = (sold_line_no IS NULL) AND (sold_order_id IS NULL) = (sold_at IS NULL)),
    CHECK (warranty_until IS NULL OR status = 'SOLD'),
    CHECK ((status = 'RESERVED') = (reserved_deposit_id IS NOT NULL)),
    UNIQUE (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id) REFERENCES stores (household_id, id),
    FOREIGN KEY (household_id, store_id, product_id) REFERENCES products (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id, receipt_id) REFERENCES purchase_receipts (household_id, store_id, id),
    FOREIGN KEY (sold_order_id, sold_line_no) REFERENCES sales_order_lines (order_id, line_no)
);
-- BR-11: a serial is in the household's stock once at a time. A unit sold
-- and received again is a new row.
CREATE UNIQUE INDEX serial_units_live ON serial_units (household_id, serial) WHERE status IN ('IN_STOCK', 'RESERVED');
CREATE INDEX serial_units_lookup ON serial_units (household_id, serial, created_at DESC);
CREATE INDEX serial_units_product ON serial_units (store_id, product_id, status);
CREATE INDEX serial_units_receipt ON serial_units (receipt_id);

-- How a unit may move (domain/inventory.md): received, held by a deposit and
-- let go, sold, and back when the order is cancelled, to the deposit if the
-- order used one (UC-20). RETURNED is for returns after the MVP.
-- +goose StatementBegin
CREATE FUNCTION serial_units_guard() RETURNS trigger
    LANGUAGE plpgsql AS $$
BEGIN
    IF NOT ((OLD.status, NEW.status) IN (
        ('IN_STOCK', 'RESERVED'), ('RESERVED', 'IN_STOCK'),
        ('IN_STOCK', 'SOLD'), ('RESERVED', 'SOLD'),
        ('SOLD', 'IN_STOCK'), ('SOLD', 'RESERVED'))) THEN
        RAISE EXCEPTION 'serial unit % cannot change from % to %', OLD.id, OLD.status, NEW.status
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER serial_units_guard BEFORE UPDATE ON serial_units
    FOR EACH ROW EXECUTE FUNCTION serial_units_guard();

-- UC-19: money a customer left to hold one unit. Chosen by the client as a
-- UUID v7 (BR-17). The money is a CashEntry DEPOSIT_RECEIVED, not revenue
-- (BR-30); it becomes revenue as the DEPOSIT payment of the order.
CREATE TABLE deposits (
    id                uuid PRIMARY KEY,
    household_id      uuid NOT NULL,
    store_id          uuid NOT NULL,
    customer_id       uuid NOT NULL,
    serial_unit_id    uuid NOT NULL,
    amount            bigint NOT NULL CHECK (amount > 0),
    method            text NOT NULL CHECK (method IN ('CASH', 'BANK_TRANSFER', 'EWALLET')),
    account_id        uuid,
    status            text NOT NULL CHECK (status IN ('ACTIVE', 'APPLIED', 'CANCELLED')),
    applied_order_id  uuid,
    cancel_mode       text CHECK (cancel_mode IN ('REFUND', 'FORFEIT')),
    cancel_reason     text CHECK (char_length(cancel_reason) BETWEEN 1 AND 500),
    -- How a refund went back, by default as the money came in (M6 plan Q5).
    refund_method     text CHECK (refund_method IN ('CASH', 'BANK_TRANSFER', 'EWALLET')),
    refund_account_id uuid,
    cancelled_at      timestamptz,
    cancelled_by      uuid REFERENCES users (id),
    request_hash      bytea NOT NULL CHECK (octet_length(request_hash) = 32),
    created_by        uuid NOT NULL REFERENCES users (id),
    created_at        timestamptz NOT NULL,
    CHECK (account_id IS NULL OR method <> 'CASH'),
    CHECK ((status = 'APPLIED') = (applied_order_id IS NOT NULL)),
    CHECK ((status = 'CANCELLED') = (cancel_mode IS NOT NULL)),
    CHECK ((cancel_mode IS NULL) = (cancel_reason IS NULL) AND (cancel_mode IS NULL) = (cancelled_at IS NULL)
        AND (cancel_mode IS NULL) = (cancelled_by IS NULL)),
    -- A refund says how it went back; nothing else has a refund method.
    CHECK (cancel_mode <> 'REFUND' OR refund_method IS NOT NULL),
    CHECK (refund_method IS NULL OR cancel_mode = 'REFUND'),
    CHECK (refund_account_id IS NULL OR refund_method <> 'CASH'),
    UNIQUE (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id) REFERENCES stores (household_id, id),
    FOREIGN KEY (household_id, customer_id) REFERENCES customers (household_id, id),
    FOREIGN KEY (household_id, store_id, serial_unit_id) REFERENCES serial_units (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id, applied_order_id) REFERENCES sales_orders (household_id, store_id, id)
);
-- A unit is held by one deposit at a time.
CREATE UNIQUE INDEX deposits_active_unit ON deposits (serial_unit_id) WHERE status = 'ACTIVE';
CREATE INDEX deposits_store ON deposits (store_id, status, created_at DESC, id DESC);

-- Deferred: a deposit and the unit it holds are written in one transaction,
-- whichever goes first.
ALTER TABLE serial_units ADD FOREIGN KEY (household_id, store_id, reserved_deposit_id)
    REFERENCES deposits (household_id, store_id, id) DEFERRABLE INITIALLY DEFERRED;

-- Applied by a sale, back when that sale is cancelled, or cancelled; never
-- anything else (M6 plan Q13).
-- +goose StatementBegin
CREATE FUNCTION deposits_guard() RETURNS trigger
    LANGUAGE plpgsql AS $$
BEGIN
    IF NOT ((OLD.status, NEW.status) IN (('ACTIVE', 'APPLIED'), ('APPLIED', 'ACTIVE'), ('ACTIVE', 'CANCELLED'))) THEN
        RAISE EXCEPTION 'deposit % cannot change from % to %', OLD.id, OLD.status, NEW.status
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER deposits_guard BEFORE UPDATE ON deposits
    FOR EACH ROW EXECUTE FUNCTION deposits_guard();

-- A sold unit, its serial and its warranty as at the sale (BR-10, BR-12):
-- the receipt prints them even after the unit is received again.
ALTER TABLE sales_order_lines ADD COLUMN warranty_until date;
ALTER TABLE sales_order_lines ADD FOREIGN KEY (household_id, store_id, serial_unit_id)
    REFERENCES serial_units (household_id, store_id, id);
ALTER TABLE sales_order_lines ADD CONSTRAINT sales_order_lines_serial
    CHECK ((serial_unit_id IS NULL OR (serial IS NOT NULL AND quantity = 1000))
        AND (warranty_until IS NULL OR serial IS NOT NULL));
CREATE INDEX sales_order_lines_serial_unit ON sales_order_lines (serial_unit_id) WHERE serial_unit_id IS NOT NULL;

-- The deposit a DEPOSIT payment takes off the order (BR-18). NOT VALID only
-- spares rows left by a rollback of this migration; every new row is checked.
ALTER TABLE sales_payments ADD COLUMN deposit_id uuid;
ALTER TABLE sales_payments ADD FOREIGN KEY (household_id, store_id, deposit_id)
    REFERENCES deposits (household_id, store_id, id);
ALTER TABLE sales_payments ADD CONSTRAINT sales_payments_deposit
    CHECK ((method = 'DEPOSIT') = (deposit_id IS NOT NULL)) NOT VALID;
CREATE INDEX sales_payments_deposit ON sales_payments (deposit_id) WHERE deposit_id IS NOT NULL;

-- Every unit received, sold or put back is one movement of ±1 (BR-37, M6
-- plan Q8). Serial products have no stock level.
ALTER TABLE stock_movements ADD COLUMN serial_unit_id uuid;
ALTER TABLE stock_movements ADD FOREIGN KEY (household_id, store_id, serial_unit_id)
    REFERENCES serial_units (household_id, store_id, id);
ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_serial
    CHECK (serial_unit_id IS NULL OR quantity_delta IN (1000, -1000));
CREATE INDEX stock_movements_serial_unit ON stock_movements (serial_unit_id) WHERE serial_unit_id IS NOT NULL;

ALTER TABLE serial_units ENABLE ROW LEVEL SECURITY;
ALTER TABLE deposits ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON serial_units
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON deposits
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());

-- A unit changes only in where it is (M6 plan Q13): its serial, product and
-- cost never; a deposit only in how it ended.
REVOKE UPDATE, DELETE, TRUNCATE ON serial_units, deposits FROM familyshop_app;
GRANT UPDATE (status, sold_order_id, sold_line_no, sold_at, warranty_until, reserved_deposit_id)
    ON serial_units TO familyshop_app;
GRANT UPDATE (status, applied_order_id, cancel_mode, cancel_reason, refund_method, refund_account_id,
    cancelled_at, cancelled_by) ON deposits TO familyshop_app;

-- +goose Down
-- Deposit entries lose their document and go. Orders, their lines and
-- payments are sales and stay; they forget the units and deposits, which
-- go (the serial on a line is its own snapshot). Movements stay too.
DELETE FROM cash_entries WHERE ref_type = 'deposit';
ALTER TABLE stock_movements DROP CONSTRAINT stock_movements_serial;
ALTER TABLE stock_movements DROP COLUMN serial_unit_id;
ALTER TABLE sales_payments DROP CONSTRAINT sales_payments_deposit;
ALTER TABLE sales_payments DROP COLUMN deposit_id;
ALTER TABLE sales_order_lines DROP CONSTRAINT sales_order_lines_serial;
ALTER TABLE sales_order_lines DROP COLUMN warranty_until;
ALTER TABLE sales_order_lines DROP CONSTRAINT sales_order_lines_household_id_store_id_serial_unit_id_fkey;
DROP INDEX sales_order_lines_serial_unit;
-- Lines are written once (BR-15); this is the one rollback that clears a
-- column of them, so it runs as the owner without a guard to lift.
UPDATE sales_order_lines SET serial_unit_id = NULL WHERE serial_unit_id IS NOT NULL;
ALTER TABLE serial_units DROP CONSTRAINT serial_units_household_id_store_id_reserved_deposit_id_fkey;
DROP TABLE deposits;
DROP FUNCTION deposits_guard();
DROP TABLE serial_units;
DROP FUNCTION serial_units_guard();
