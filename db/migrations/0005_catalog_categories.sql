-- Product categories, created early so a new store gets the sample
-- categories of its type (UC-06). Owned by the catalog context; M3 adds
-- products and decides whether names must be unique.

-- +goose Up
CREATE TABLE categories (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL,
    store_id     uuid NOT NULL,
    name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    sort_order   int NOT NULL DEFAULT 0,
    created_at   timestamptz NOT NULL,
    FOREIGN KEY (household_id, store_id) REFERENCES stores (household_id, id)
);
CREATE INDEX categories_store ON categories (store_id, sort_order);

ALTER TABLE categories ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON categories
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());

-- +goose Down
DROP TABLE categories;
