-- SPDX-License-Identifier: Elastic-2.0
-- +goose Up
CREATE TABLE rules (
    id                uuid PRIMARY KEY,
    user_id           uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- Without a mailbox the rule holds for all of the person.
    mailbox_id        uuid,
    -- The first matching rule decides, the lowest position first.
    position          integer NOT NULL,
    -- The conditions. All that are set must match.
    sender            text CHECK (char_length(sender) BETWEEN 1 AND 320),
    recipient         text CHECK (char_length(recipient) BETWEEN 1 AND 320),
    subject           text CHECK (char_length(subject) BETWEEN 1 AND 200),
    list_id           text CHECK (char_length(list_id) BETWEEN 1 AND 255),
    github_owner      text CHECK (char_length(github_owner) BETWEEN 1 AND 100),
    github_repository text CHECK (char_length(github_repository) BETWEEN 1 AND 100),
    github_reason     text CHECK (char_length(github_reason) BETWEEN 1 AND 64),
    github_kind       text CHECK (github_kind IN ('issue', 'pull_request', 'release', 'ci')),
    -- What the rule says about a mail.
    category          text NOT NULL CHECK (category IN ('needs_you', 'info', 'newsletter', 'automated')),
    action            text NOT NULL CHECK (action IN ('keep', 'archive', 'move', 'mark_read')),
    target_folder     text CHECK (char_length(target_folder) BETWEEN 1 AND 500),
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    CHECK (num_nonnulls(sender, recipient, subject, list_id, github_owner, github_repository, github_reason, github_kind) > 0),
    CHECK (github_repository IS NULL OR github_owner IS NOT NULL),
    CHECK ((action = 'move') = (target_folder IS NOT NULL)),
    -- A folder belongs to one mailbox.
    CHECK (action <> 'move' OR mailbox_id IS NOT NULL),
    UNIQUE (user_id, id),
    FOREIGN KEY (user_id, mailbox_id) REFERENCES mailboxes (user_id, id) ON DELETE CASCADE
);
CREATE INDEX rules_mailbox_idx ON rules (user_id, mailbox_id);
CREATE INDEX rules_order_idx ON rules (user_id, position, id);

CREATE TABLE refused_suggestions (
    id          uuid PRIMARY KEY,
    user_id     uuid NOT NULL,
    mailbox_id  uuid NOT NULL,
    -- A hash of the conditions and the action, so no address or folder name is kept.
    fingerprint bytea NOT NULL CHECK (octet_length(fingerprint) = 32),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, fingerprint),
    FOREIGN KEY (user_id, mailbox_id) REFERENCES mailboxes (user_id, id) ON DELETE CASCADE
);
CREATE INDEX refused_suggestions_mailbox_idx ON refused_suggestions (user_id, mailbox_id);

-- +goose StatementBegin
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['rules', 'refused_suggestions'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY person ON %I USING (user_id = NULLIF(current_setting(''app.user_id'', true), '''')::uuid) '
            'WITH CHECK (user_id = NULLIF(current_setting(''app.user_id'', true), '''')::uuid)', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

ALTER TABLE messages
    ADD COLUMN recipients  text[] NOT NULL DEFAULT '{}' CHECK (cardinality(recipients) <= 20),
    ADD COLUMN github_kind text NOT NULL DEFAULT '' CHECK (github_kind IN ('', 'issue', 'pull_request', 'release', 'ci')),
    -- The rule that decided. A deleted rule leaves the message as it is.
    ADD COLUMN rule_id     uuid,
    ADD CONSTRAINT messages_rule_fkey FOREIGN KEY (user_id, rule_id) REFERENCES rules (user_id, id) ON DELETE SET NULL (rule_id);
CREATE INDEX messages_rule_idx ON messages (user_id, rule_id);

-- ruled: a rule decided, and the model is not asked.
ALTER TABLE messages DROP CONSTRAINT messages_state_check;
ALTER TABLE messages ADD CONSTRAINT messages_state_check
    CHECK (state IN ('pending', 'summarized', 'failed', 'grouped', 'ruled'));
ALTER TABLE actions DROP CONSTRAINT actions_proposed_by_check;
ALTER TABLE actions ADD CONSTRAINT actions_proposed_by_check CHECK (proposed_by IN ('model', 'person', 'rule'));

-- +goose Down
UPDATE actions SET proposed_by = 'model' WHERE proposed_by = 'rule';
ALTER TABLE actions DROP CONSTRAINT actions_proposed_by_check;
ALTER TABLE actions ADD CONSTRAINT actions_proposed_by_check CHECK (proposed_by IN ('model', 'person'));
UPDATE messages SET state = CASE WHEN list_id <> '' THEN 'grouped' ELSE 'failed' END WHERE state = 'ruled';
ALTER TABLE messages DROP CONSTRAINT messages_state_check;
ALTER TABLE messages ADD CONSTRAINT messages_state_check
    CHECK (state IN ('pending', 'summarized', 'failed', 'grouped'));
ALTER TABLE messages DROP COLUMN rule_id, DROP COLUMN github_kind, DROP COLUMN recipients;
DROP TABLE refused_suggestions;
DROP TABLE rules;
