-- Audit log of sensitive actions (BR-26), kept at least 5 years (NFR-11).

-- +goose Up
CREATE TABLE audit_logs (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL REFERENCES households (id),
    store_id     uuid,
    actor_id     uuid NOT NULL REFERENCES users (id),
    action       text NOT NULL,
    target_type  text NOT NULL,
    target_id    uuid NOT NULL,
    before       jsonb,
    after        jsonb,
    reason       text,
    occurred_at  timestamptz NOT NULL
);
CREATE INDEX audit_logs_household ON audit_logs (household_id, occurred_at DESC);

ALTER TABLE audit_logs ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON audit_logs
    USING (household_id = app_current_household()) WITH CHECK (household_id = app_current_household());

-- Append-only.
REVOKE UPDATE, DELETE, TRUNCATE ON audit_logs FROM familyshop_app;

-- +goose Down
DROP TABLE audit_logs;
