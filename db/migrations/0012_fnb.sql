-- F&B (M7): menu options (UC-10), recipes (UC-11), dining tables and open
-- table orders (UC-17); domain/catalog.md, domain/sales.md, ADR-0006.
-- Money is bigint VND, quantities bigint thousandths (BR-34).

-- +goose Up

-- UC-10: a group of options a product may carry, such as Size or Topping.
CREATE TABLE option_groups (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL,
    store_id     uuid NOT NULL,
    name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60),
    selection    text NOT NULL CHECK (selection IN ('SINGLE', 'MULTI')),
    required     boolean NOT NULL,
    -- How many options a MULTI group allows on one line.
    max_select   int CHECK (max_select BETWEEN 1 AND 50),
    sort_order   int NOT NULL,
    -- A group once ordered is archived instead of deleted (M7 plan Q5).
    status       text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'ARCHIVED')),
    used         boolean NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL,
    CHECK ((selection = 'MULTI') = (max_select IS NOT NULL)),
    UNIQUE (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id) REFERENCES stores (household_id, id)
);
CREATE UNIQUE INDEX option_groups_active_name ON option_groups (store_id, lower(name)) WHERE status = 'ACTIVE';

CREATE TABLE options (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL,
    store_id     uuid NOT NULL,
    group_id     uuid NOT NULL,
    name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60),
    -- Added to the product's price (BR-16).
    price_delta  bigint NOT NULL CHECK (price_delta BETWEEN 0 AND 100000000),
    sort_order   int NOT NULL,
    status       text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'ARCHIVED')),
    used         boolean NOT NULL DEFAULT false,
    UNIQUE (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id, group_id) REFERENCES option_groups (household_id, store_id, id)
        ON DELETE CASCADE
);
CREATE UNIQUE INDEX options_active_name ON options (group_id, lower(name)) WHERE status = 'ACTIVE';
CREATE INDEX options_group ON options (group_id, sort_order);

-- What an option takes from stock, such as 30 g of tapioca pearls (BR-14).
CREATE TABLE option_ingredients (
    household_id uuid NOT NULL,
    store_id     uuid NOT NULL,
    option_id    uuid NOT NULL,
    product_id   uuid NOT NULL,
    quantity     bigint NOT NULL CHECK (quantity > 0),
    PRIMARY KEY (option_id, product_id),
    FOREIGN KEY (household_id, store_id, option_id) REFERENCES options (household_id, store_id, id) ON DELETE CASCADE,
    -- An ingredient in use cannot be deleted (M7 plan Q7).
    FOREIGN KEY (household_id, store_id, product_id) REFERENCES products (household_id, store_id, id)
);
CREATE INDEX option_ingredients_product ON option_ingredients (product_id);

CREATE TABLE product_option_groups (
    household_id uuid NOT NULL,
    store_id     uuid NOT NULL,
    product_id   uuid NOT NULL,
    group_id     uuid NOT NULL,
    sort_order   int NOT NULL,
    PRIMARY KEY (product_id, group_id),
    FOREIGN KEY (household_id, store_id, product_id) REFERENCES products (household_id, store_id, id) ON DELETE CASCADE,
    FOREIGN KEY (household_id, store_id, group_id) REFERENCES option_groups (household_id, store_id, id) ON DELETE CASCADE
);
CREATE INDEX product_option_groups_group ON product_option_groups (group_id);

-- Stores whose sample option groups were loaded, so that deleting them all
-- does not bring them back (M7 plan Q13).
CREATE TABLE option_group_seeds (
    household_id uuid NOT NULL,
    store_id     uuid PRIMARY KEY,
    seeded_at    timestamptz NOT NULL,
    FOREIGN KEY (household_id, store_id) REFERENCES stores (household_id, id)
);

-- UC-11: what one serving of a product takes from stock. Only products
-- without stock of their own have one, and ingredients are QUANTITY
-- products, so recipes never nest (M7 plan Q7); the application checks
-- the kinds.
CREATE TABLE recipe_lines (
    household_id  uuid NOT NULL,
    store_id      uuid NOT NULL,
    product_id    uuid NOT NULL,
    ingredient_id uuid NOT NULL,
    quantity      bigint NOT NULL CHECK (quantity > 0),
    PRIMARY KEY (product_id, ingredient_id),
    CHECK (ingredient_id <> product_id),
    FOREIGN KEY (household_id, store_id, product_id) REFERENCES products (household_id, store_id, id) ON DELETE CASCADE,
    FOREIGN KEY (household_id, store_id, ingredient_id) REFERENCES products (household_id, store_id, id)
);
CREATE INDEX recipe_lines_ingredient ON recipe_lines (ingredient_id);

-- UC-17
CREATE TABLE dining_tables (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL,
    store_id     uuid NOT NULL,
    name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 30),
    sort_order   int NOT NULL,
    status       text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'ARCHIVED')),
    created_at   timestamptz NOT NULL,
    UNIQUE (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id) REFERENCES stores (household_id, id)
);
CREATE UNIQUE INDEX dining_tables_active_name ON dining_tables (store_id, lower(name)) WHERE status = 'ACTIVE';

-- An order still being taken (BR-35, ADR-0006). It is a draft: it changes
-- freely and goes away, either deleted or completed into sales_orders under
-- the same id. Nothing here is revenue or stock.
CREATE TABLE open_orders (
    -- Chosen by the client as a UUID v7 (BR-17).
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL,
    store_id     uuid NOT NULL,
    -- Empty for an order split off to be paid on its own (M7 plan Q4).
    table_id     uuid,
    customer_id  uuid,
    note         text NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    -- Optimistic locking: every change adds one (UC-17).
    version      int NOT NULL CHECK (version > 0),
    created_by   uuid NOT NULL REFERENCES users (id),
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL,
    UNIQUE (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id) REFERENCES stores (household_id, id),
    FOREIGN KEY (household_id, store_id, table_id) REFERENCES dining_tables (household_id, store_id, id),
    FOREIGN KEY (household_id, customer_id) REFERENCES customers (household_id, id)
);
-- A table has at most one open order (domain/sales.md).
CREATE UNIQUE INDEX open_orders_table ON open_orders (table_id) WHERE table_id IS NOT NULL;
CREATE INDEX open_orders_store ON open_orders (store_id, created_at);

CREATE TABLE open_order_lines (
    household_id uuid NOT NULL,
    store_id     uuid NOT NULL,
    order_id     uuid NOT NULL,
    line_no      int NOT NULL CHECK (line_no > 0),
    product_id   uuid NOT NULL,
    product_name text NOT NULL CHECK (char_length(product_name) BETWEEN 1 AND 120),
    unit         text NOT NULL,
    quantity     bigint NOT NULL CHECK (quantity > 0),
    -- The price with its options when the line was saved (M7 plan Q11).
    unit_price   bigint NOT NULL CHECK (unit_price >= 0),
    -- [{optionId, group, name, priceDelta}] chosen options.
    options      jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(options) = 'array'),
    PRIMARY KEY (order_id, line_no),
    FOREIGN KEY (household_id, store_id, order_id) REFERENCES open_orders (household_id, store_id, id) ON DELETE CASCADE,
    FOREIGN KEY (household_id, store_id, product_id) REFERENCES products (household_id, store_id, id)
);
CREATE INDEX open_order_lines_product ON open_order_lines (product_id);

ALTER TABLE option_groups ENABLE ROW LEVEL SECURITY;
ALTER TABLE options ENABLE ROW LEVEL SECURITY;
ALTER TABLE option_ingredients ENABLE ROW LEVEL SECURITY;
ALTER TABLE product_option_groups ENABLE ROW LEVEL SECURITY;
ALTER TABLE option_group_seeds ENABLE ROW LEVEL SECURITY;
ALTER TABLE recipe_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE dining_tables ENABLE ROW LEVEL SECURITY;
ALTER TABLE open_orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE open_order_lines ENABLE ROW LEVEL SECURITY;

CREATE POLICY tenant ON option_groups
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON options
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON option_ingredients
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON product_option_groups
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON option_group_seeds
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON recipe_lines
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON dining_tables
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON open_orders
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());
CREATE POLICY tenant ON open_order_lines
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());

-- A table is archived, never deleted; a seed mark stays.
REVOKE DELETE, TRUNCATE ON dining_tables, option_group_seeds FROM familyshop_app;

-- M7 plan Q13: the API seeds sample option groups at startup into stores
-- created before M7, across households. SECURITY DEFINER lets it list them
-- past RLS, and reveals only ids and the store type; the seeding itself
-- runs in each household's own transaction.
CREATE FUNCTION stores_awaiting_option_seeds()
    RETURNS TABLE (household_id uuid, store_id uuid, store_type_code text, store_type_version int)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path = pg_catalog, pg_temp
    AS $$
        SELECT s.household_id, s.id, s.store_type_code, s.store_type_version FROM public.stores s
        WHERE s.status <> 'CLOSED'
          AND NOT EXISTS (SELECT 1 FROM public.option_group_seeds m WHERE m.store_id = s.id)
        ORDER BY s.household_id, s.id
    $$;
REVOKE EXECUTE ON FUNCTION stores_awaiting_option_seeds() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION stores_awaiting_option_seeds() TO familyshop_app;

-- +goose Down
DROP FUNCTION stores_awaiting_option_seeds();
-- Open orders are drafts, not sales: they go with their tables. Completed
-- orders keep their option snapshots; stock movements stay.
DROP TABLE open_order_lines;
DROP TABLE open_orders;
DROP TABLE dining_tables;
DROP TABLE recipe_lines;
DROP TABLE option_group_seeds;
DROP TABLE product_option_groups;
DROP TABLE option_ingredients;
DROP TABLE options;
DROP TABLE option_groups;
