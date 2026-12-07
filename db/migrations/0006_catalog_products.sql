-- Products of a store, and the rules M3 adds to categories (UC-09,
-- domain/catalog.md).

-- +goose Up
-- unaccent ships with PostgreSQL (contrib) and is a trusted extension, so the
-- database owner may create it. It folds "Trà sữa" and "Đá" to "Tra sua" and
-- "Da" for accent-insensitive search.
CREATE EXTENSION IF NOT EXISTS unaccent;

-- search_key is the form both a name and a search term are compared in:
-- lower case, without accents. Naming the dictionary makes the result depend
-- only on the input, which is what IMMUTABLE promises.
CREATE FUNCTION search_key(text) RETURNS text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
    AS $$ SELECT lower(public.unaccent('public.unaccent'::regdictionary, $1)) $$;

-- Category names are unique in a store, case aside (UC-09).
CREATE UNIQUE INDEX categories_store_name ON categories (store_id, lower(name));
-- Lets a product name a category of its own store only.
ALTER TABLE categories ADD UNIQUE (household_id, store_id, id);

CREATE TABLE products (
    id               uuid PRIMARY KEY,
    household_id     uuid NOT NULL,
    store_id         uuid NOT NULL,
    category_id      uuid,
    name             text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    sku              text CHECK (char_length(sku) BETWEEN 1 AND 60),
    unit             text NOT NULL CHECK (char_length(unit) BETWEEN 1 AND 20),
    sell_price       bigint NOT NULL CHECK (sell_price >= 0),
    is_sellable      boolean NOT NULL,
    stock_tracking   text NOT NULL CHECK (stock_tracking IN ('NONE', 'QUANTITY', 'SERIAL')),
    min_stock        bigint CHECK (min_stock >= 0),
    warranty_months  int CHECK (warranty_months BETWEEN 0 AND 120),
    attributes       jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(attributes) = 'object'),
    status           text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'DISCONTINUED')),
    has_transactions boolean NOT NULL DEFAULT false,
    created_at       timestamptz NOT NULL,
    updated_at       timestamptz NOT NULL,
    CHECK (min_stock IS NULL OR stock_tracking = 'QUANTITY'),
    CHECK (warranty_months IS NULL OR stock_tracking = 'SERIAL'),
    UNIQUE (household_id, store_id, id),
    FOREIGN KEY (household_id, store_id) REFERENCES stores (household_id, id),
    -- Deleting a category leaves its products uncategorised; only category_id
    -- is cleared, the household and store stay.
    FOREIGN KEY (household_id, store_id, category_id) REFERENCES categories (household_id, store_id, id)
        ON DELETE SET NULL (category_id)
);
-- A name is unique among the products on sale, case aside but accents kept:
-- "Tra sua" and "Trà sữa" are different names (UC-09).
CREATE UNIQUE INDEX products_active_name ON products (store_id, lower(name)) WHERE status = 'ACTIVE';
-- A SKU is unique in the store, discontinued products included.
CREATE UNIQUE INDEX products_sku ON products (store_id, sku) WHERE sku IS NOT NULL;
CREATE INDEX products_store ON products (store_id, status, category_id);

ALTER TABLE products ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON products
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());

-- +goose Down
DROP TABLE products;
ALTER TABLE categories DROP CONSTRAINT categories_household_id_store_id_id_key;
DROP INDEX categories_store_name;
DROP FUNCTION search_key(text);
DROP EXTENSION IF EXISTS unaccent;
