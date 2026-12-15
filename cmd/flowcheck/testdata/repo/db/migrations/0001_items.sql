-- +goose Up
CREATE TABLE items (
    id    uuid PRIMARY KEY,
    name  text NOT NULL,
    price bigint NOT NULL CHECK (price >= 0),
    UNIQUE (name)
);
