-- Counter sales and cancellations (UC-16, UC-20, domain/sales.md). Money is
-- bigint VND, quantities bigint thousandths (BR-34). Orders are written once
-- and never changed, except that a completed order may be cancelled (BR-15);
-- the cancellation is a reversal of its own.

-- +goose Up
CREATE TABLE sales_orders (
    -- Chosen by the client as a UUID v7 (BR-17).
    id              uuid PRIMARY KEY,
    household_id    uuid NOT NULL,
    store_id        uuid NOT NULL,
    -- yyMMdd-NNN, counted per store and business day (sales_order_counters).
    number          text NOT NULL CHECK (number ~ '^[0-9]{6}-[0-9]{3,}$'),
    -- The Asia/Ho_Chi_Minh day of completed_at (BR-25).
    business_date   date NOT NULL,
    -- OPEN is for table orders (M7).
    status          text NOT NULL CHECK (status IN ('OPEN', 'COMPLETED', 'CANCELLED')),
    -- A customer of the household (M5 adds the foreign key).
    customer_id     uuid,
    subtotal        bigint NOT NULL CHECK (subtotal >= 0),
    discount_type   text NOT NULL CHECK (discount_type IN ('NONE', 'AMOUNT', 'PERCENT')),
    -- An amount in VND, or a percentage.
    discount_value  bigint NOT NULL CHECK (discount_value >= 0),
    discount_amount bigint NOT NULL CHECK (discount_amount BETWEEN 0 AND subtotal),
    total           bigint NOT NULL CHECK (total = subtotal - discount_amount),
    note            text NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    -- sha256 of the order as sent: the same id with other content is refused
    -- (BR-17, M4 plan Q7).
    request_hash    bytea NOT NULL CHECK (octet_length(request_hash) = 32),
    -- Optimistic locking of OPEN orders (M7).
    version         int NOT NULL DEFAULT 1,
    created_by      uuid NOT NULL REFERENCES users (id),
    created_at      timestamptz NOT NULL,
    completed_by    uuid REFERENCES users (id),
    -- When revenue is recognised (BR-25).
    completed_at    timestamptz,
    cancelled_at    timestamptz,
    reversal_id     uuid,
    -- Electronic invoice reference (TAX-05), empty in the MVP.
    einvoice_ref    text,
    CHECK (discount_type <> 'PERCENT' OR discount_value <= 100),
    CHECK (discount_type <> 'NONE' OR (discount_value = 0 AND discount_amount = 0)),
    CHECK ((status = 'OPEN') = (completed_at IS NULL)),
    CHECK ((completed_at IS NULL) = (completed_by IS NULL)),
    CHECK ((status = 'CANCELLED') = (cancelled_at IS NOT NULL)),
    CHECK ((cancelled_at IS NULL) = (reversal_id IS NULL)),
    CHECK (completed_at IS NULL OR business_date = (completed_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date),
    CHECK (left(number, 6) = to_char(business_date, 'YYMMDD')),
    UNIQUE (household_id, store_id, id),
    UNIQUE (store_id, number),
    FOREIGN KEY (household_id, store_id) REFERENCES stores (household_id, id)
);
-- Lists by business day, newest first; staff see their own orders (Q2).
CREATE INDEX sales_orders_day ON sales_orders (store_id, business_date, id DESC);
CREATE INDEX sales_orders_creator ON sales_orders (store_id, created_by, business_date, id DESC);
-- Revenue by completion time (domain/reporting.md).
CREATE INDEX sales_orders_completed ON sales_orders (store_id, completed_at);

-- Every line keeps what the product was when sold (BR-10, BR-16).
CREATE TABLE sales_order_lines (
    household_id   uuid NOT NULL,
    store_id       uuid NOT NULL,
    order_id       uuid NOT NULL,
    line_no        int NOT NULL CHECK (line_no > 0),
    product_id     uuid NOT NULL,
    product_name   text NOT NULL CHECK (char_length(product_name) BETWEEN 1 AND 120),
    unit           text NOT NULL,
    -- [{group, name, price_delta}] chosen options (M7).
    options        jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(options) = 'array'),
    quantity       bigint NOT NULL CHECK (quantity > 0),
    unit_price     bigint NOT NULL CHECK (unit_price >= 0),
    line_total     bigint NOT NULL CHECK (line_total >= 0),
    unit_cost      bigint NOT NULL CHECK (unit_cost >= 0),
    -- Sold before the product had a cost (BR-28).
    cost_missing   boolean NOT NULL DEFAULT false,
    serial_unit_id uuid,
    serial         text,
    CHECK (NOT cost_missing OR unit_cost = 0),
    PRIMARY KEY (order_id, line_no),
    FOREIGN KEY (household_id, store_id, order_id) REFERENCES sales_orders (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id, product_id) REFERENCES products (household_id, store_id, id)
);

-- How an order was paid (TAX-02). The amounts add up to its total (BR-18).
CREATE TABLE sales_payments (
    household_id uuid NOT NULL,
    store_id     uuid NOT NULL,
    order_id     uuid NOT NULL,
    payment_no   int NOT NULL CHECK (payment_no > 0),
    method       text NOT NULL CHECK (method IN ('CASH', 'BANK_TRANSFER', 'EWALLET', 'DEBT', 'DEPOSIT')),
    -- An entity_bank_accounts or entity_wallets row, depending on the method.
    account_id   uuid,
    amount       bigint NOT NULL CHECK (amount > 0),
    -- What the customer handed over, to print the change (cash only).
    tendered     bigint,
    CHECK (tendered IS NULL OR (method = 'CASH' AND tendered >= amount)),
    CHECK (account_id IS NULL OR method IN ('BANK_TRANSFER', 'EWALLET')),
    PRIMARY KEY (order_id, payment_no),
    FOREIGN KEY (household_id, store_id, order_id) REFERENCES sales_orders (household_id, store_id, id)
);

-- A cancellation (UC-20): the negative of the order, recorded on the day it
-- happens (BR-29), line by line so that partial returns can come later
-- (BR-15).
CREATE TABLE sales_reversals (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL,
    store_id     uuid NOT NULL,
    -- MVP: one reversal per order, for all of it.
    order_id     uuid NOT NULL UNIQUE,
    reason       text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 500),
    total        bigint NOT NULL CHECK (total >= 0),
    created_by   uuid NOT NULL REFERENCES users (id),
    created_at   timestamptz NOT NULL,
    UNIQUE (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id, order_id) REFERENCES sales_orders (household_id, store_id, id)
);
CREATE INDEX sales_reversals_created ON sales_reversals (store_id, created_at);

CREATE TABLE sales_reversal_lines (
    household_id uuid NOT NULL,
    store_id     uuid NOT NULL,
    reversal_id  uuid NOT NULL,
    -- The order line reversed.
    line_no      int NOT NULL CHECK (line_no > 0),
    quantity     bigint NOT NULL CHECK (quantity > 0),
    amount       bigint NOT NULL CHECK (amount >= 0),
    unit_cost    bigint NOT NULL CHECK (unit_cost >= 0),
    PRIMARY KEY (reversal_id, line_no),
    FOREIGN KEY (household_id, store_id, reversal_id) REFERENCES sales_reversals (household_id, store_id, id)
);

ALTER TABLE sales_orders ADD FOREIGN KEY (household_id, store_id, reversal_id)
    REFERENCES sales_reversals (household_id, store_id, id);

-- The last order number given per store and business day. Taking a number
-- locks the row until the order commits, so numbers have no gaps (Q11).
CREATE TABLE sales_order_counters (
    household_id  uuid NOT NULL,
    store_id      uuid NOT NULL,
    business_date date NOT NULL,
    last_no       int NOT NULL CHECK (last_no > 0),
    PRIMARY KEY (store_id, business_date),
    FOREIGN KEY (household_id, store_id) REFERENCES stores (household_id, id)
);

-- A completed order only ever becomes cancelled (BR-15). M7 adds the moves
-- of OPEN orders.
-- +goose StatementBegin
CREATE FUNCTION sales_orders_guard() RETURNS trigger
    LANGUAGE plpgsql AS $$
BEGIN
    IF NOT (OLD.status = 'COMPLETED' AND NEW.status = 'CANCELLED') THEN
        RAISE EXCEPTION 'sales order % cannot change from % to %', OLD.id, OLD.status, NEW.status
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER sales_orders_guard BEFORE UPDATE ON sales_orders
    FOR EACH ROW EXECUTE FUNCTION sales_orders_guard();

ALTER TABLE sales_orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE sales_order_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE sales_payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE sales_reversals ENABLE ROW LEVEL SECURITY;
ALTER TABLE sales_reversal_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE sales_order_counters ENABLE ROW LEVEL SECURITY;

CREATE POLICY tenant ON sales_orders
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON sales_order_lines
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON sales_payments
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON sales_reversals
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON sales_reversal_lines
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON sales_order_counters
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());

-- BR-15: append-only for the application. Of an order only the columns of
-- its cancellation may change, and the trigger above allows that once.
REVOKE UPDATE, DELETE, TRUNCATE ON sales_orders, sales_order_lines, sales_payments,
    sales_reversals, sales_reversal_lines FROM familyshop_app;
GRANT UPDATE (status, cancelled_at, reversal_id) ON sales_orders TO familyshop_app;
REVOKE DELETE, TRUNCATE ON sales_order_counters FROM familyshop_app;

-- +goose Down
DROP TABLE sales_order_counters;
ALTER TABLE sales_orders DROP CONSTRAINT sales_orders_household_id_store_id_reversal_id_fkey;
DROP TABLE sales_reversal_lines;
DROP TABLE sales_reversals;
DROP TABLE sales_payments;
DROP TABLE sales_order_lines;
DROP TABLE sales_orders;
DROP FUNCTION sales_orders_guard();
