-- SPDX-License-Identifier: Elastic-2.0
-- +goose Up
ALTER TABLE rules
    ADD COLUMN notify boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT rules_notify_check CHECK (NOT notify OR action = 'keep');

-- A browser that gets notifications.
CREATE TABLE push_subscriptions (
    id         uuid PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- The address at the push service of the browser vendor. The limit still fits a btree index.
    endpoint   text NOT NULL CHECK (octet_length(endpoint) BETWEEN 1 AND 2048),
    p256dh     bytea NOT NULL CHECK (octet_length(p256dh) = 65),
    auth       bytea NOT NULL CHECK (octet_length(auth) = 16),
    label      text NOT NULL CHECK (char_length(label) BETWEEN 1 AND 100),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    -- Per person and not globally: under row-level security nobody takes over the row of another.
    UNIQUE (user_id, endpoint)
);
ALTER TABLE push_subscriptions ENABLE ROW LEVEL SECURITY;
ALTER TABLE push_subscriptions FORCE ROW LEVEL SECURITY;
CREATE POLICY person ON push_subscriptions
    USING (user_id = NULLIF(current_setting('app.user_id', true), '')::uuid)
    WITH CHECK (user_id = NULLIF(current_setting('app.user_id', true), '')::uuid);

-- +goose Down
DROP TABLE push_subscriptions;
ALTER TABLE rules DROP CONSTRAINT rules_notify_check, DROP COLUMN notify;
