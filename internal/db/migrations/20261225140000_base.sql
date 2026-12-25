-- SPDX-License-Identifier: Elastic-2.0
-- +goose Up

-- The roles are made by the operator. See "Database roles" in the documentation.
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = current_user AND (rolsuper OR rolbypassrls)) THEN
        RAISE EXCEPTION 'the migration role % needs BYPASSRLS: see "Database roles" in the documentation', current_user;
    END IF;
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'mail_manager_app') THEN
        RAISE EXCEPTION 'the role mail_manager_app does not exist: create it first, see "Database roles" in the documentation';
    END IF;
END
$$;
-- +goose StatementEnd

CREATE TABLE users (
    id         uuid PRIMARY KEY,
    issuer     text NOT NULL CHECK (btrim(issuer) <> ''),
    subject    text NOT NULL CHECK (btrim(subject) <> ''),
    email      text NOT NULL,
    name       text NOT NULL DEFAULT '',
    locale     text NOT NULL DEFAULT 'en-US' CHECK (locale IN ('en-US', 'de-DE')),
    time_zone  text NOT NULL DEFAULT 'Europe/Berlin' CHECK (btrim(time_zone) <> '' AND char_length(time_zone) <= 64),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (issuer, subject)
);

CREATE TABLE web_sessions (
    id         uuid PRIMARY KEY,
    token_hash bytea NOT NULL UNIQUE,
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX web_sessions_user_idx ON web_sessions (user_id);

CREATE TABLE login_attempts (
    id          uuid PRIMARY KEY,
    state_hash  bytea NOT NULL UNIQUE,
    nonce_hash  bytea NOT NULL,
    cookie_hash bytea NOT NULL,
    locale      text NOT NULL CHECK (locale IN ('en-US', 'de-DE')),
    expires_at  timestamptz NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE mailboxes (
    id               uuid PRIMARY KEY,
    user_id          uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name             text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    host             text NOT NULL CHECK (char_length(host) BETWEEN 1 AND 253),
    port             integer NOT NULL CHECK (port IN (143, 993)),
    security         text NOT NULL CHECK (security IN ('tls', 'starttls')),
    username         text NOT NULL CHECK (char_length(username) BETWEEN 1 AND 320),
    password         bytea NOT NULL,
    key_id           text NOT NULL,
    state            text NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'sign_in_failed')),
    archive_folder   text CHECK (char_length(archive_folder) BETWEEN 1 AND 500),
    proposal_folders text[] NOT NULL DEFAULT '{}' CHECK (cardinality(proposal_folders) <= 20),
    -- Whether the server has the extension MOVE. Without it nothing is archived or moved.
    move_supported   boolean NOT NULL DEFAULT false,
    uid_validity     bigint NOT NULL DEFAULT 0,
    last_uid         bigint NOT NULL DEFAULT 0,
    next_sync_at     timestamptz NOT NULL DEFAULT now(),
    lease_expires_at timestamptz,
    last_synced_at   timestamptz,
    -- Set while the inbox cannot be opened. Until then no action is carried out here, and
    -- afterwards the mailboxes without a failure come first.
    actions_paused_until timestamptz,
    error_code       text CHECK (char_length(error_code) <= 64),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, host, username),
    UNIQUE (user_id, id)
);
CREATE INDEX mailboxes_due_idx ON mailboxes (next_sync_at) WHERE state = 'active';

CREATE TABLE messages (
    id              uuid PRIMARY KEY,
    user_id         uuid NOT NULL,
    mailbox_id      uuid NOT NULL,
    uid_validity    bigint NOT NULL,
    uid             bigint NOT NULL,
    message_id_hash bytea NOT NULL,
    sender_name     text NOT NULL DEFAULT '' CHECK (char_length(sender_name) <= 200),
    sender_address  text NOT NULL DEFAULT '' CHECK (char_length(sender_address) <= 320),
    subject         text NOT NULL DEFAULT '' CHECK (char_length(subject) <= 500),
    received_at     timestamptz NOT NULL,
    seen            boolean NOT NULL DEFAULT false,
    in_inbox        boolean NOT NULL DEFAULT true,
    -- What the rules need later, and no other header.
    list_id         text NOT NULL DEFAULT '' CHECK (char_length(list_id) <= 255),
    github_reason   text NOT NULL DEFAULT '' CHECK (char_length(github_reason) <= 64),
    automated       boolean NOT NULL DEFAULT false,
    state           text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'summarized', 'failed', 'grouped')),
    attempts        integer NOT NULL DEFAULT 0,
    provider_errors integer NOT NULL DEFAULT 0,
    retry_at        timestamptz,
    asked_at        timestamptz,
    category        text CHECK (category IN ('needs_you', 'info', 'newsletter', 'automated')),
    summary         text NOT NULL DEFAULT '' CHECK (char_length(summary) <= 400),
    model           text NOT NULL DEFAULT '' CHECK (char_length(model) <= 200),
    summarized_at   timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (mailbox_id, uid_validity, uid),
    UNIQUE (user_id, id),
    FOREIGN KEY (user_id, mailbox_id) REFERENCES mailboxes (user_id, id) ON DELETE CASCADE
);
CREATE INDEX messages_mailbox_idx ON messages (user_id, mailbox_id);
CREATE INDEX messages_listing_idx ON messages (user_id, received_at DESC, id DESC);
CREATE INDEX messages_created_idx ON messages (created_at);
CREATE INDEX messages_pending_idx ON messages (mailbox_id, automated, received_at DESC) WHERE state = 'pending';
CREATE INDEX messages_hash_idx ON messages (mailbox_id, message_id_hash);

CREATE TABLE actions (
    id               uuid PRIMARY KEY,
    user_id          uuid NOT NULL,
    message_id       uuid NOT NULL,
    kind             text NOT NULL CHECK (kind IN ('archive', 'move', 'mark_read')),
    target_folder    text CHECK (char_length(target_folder) BETWEEN 1 AND 500),
    proposed_by      text NOT NULL CHECK (proposed_by IN ('model', 'person')),
    state            text NOT NULL CHECK (state IN ('proposed', 'confirmed', 'done', 'failed', 'dismissed', 'obsolete')),
    attempts         integer NOT NULL DEFAULT 0,
    error_code       text CHECK (char_length(error_code) <= 64),
    lease_expires_at timestamptz,
    decided_at       timestamptz,
    finished_at      timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CHECK ((kind = 'move') = (target_folder IS NOT NULL)),
    FOREIGN KEY (user_id, message_id) REFERENCES messages (user_id, id) ON DELETE CASCADE
);
CREATE INDEX actions_message_idx ON actions (user_id, message_id);
CREATE UNIQUE INDEX actions_open_idx ON actions (message_id) WHERE state IN ('proposed', 'confirmed');
CREATE INDEX actions_confirmed_idx ON actions (decided_at) WHERE state = 'confirmed';

-- The person of the transaction. NULLIF matters: after a transaction that set the value, a pooled
-- connection answers '' and not NULL, and ''::uuid fails. With NULL no row matches and every
-- insert fails the check.
-- +goose StatementBegin
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['mailboxes', 'messages', 'actions'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY person ON %I USING (user_id = NULLIF(current_setting(''app.user_id'', true), '''')::uuid) '
            'WITH CHECK (user_id = NULLIF(current_setting(''app.user_id'', true), '''')::uuid)', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- The background work looks across all people. These three functions are all it may do there, and
-- they return ids only. Everything else runs as the person the ids belong to.
CREATE FUNCTION mail_manager_claim_mailbox(p_now timestamptz, p_lease_until timestamptz)
RETURNS TABLE (id uuid, user_id uuid)
LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    UPDATE public.mailboxes AS m
       SET lease_expires_at = p_lease_until, updated_at = now()
     WHERE m.id = (
               SELECT c.id FROM public.mailboxes c
                WHERE c.state = 'active' AND c.next_sync_at <= p_now
                  AND (c.lease_expires_at IS NULL OR c.lease_expires_at < p_now)
                ORDER BY c.next_sync_at, c.id
                LIMIT 1
                  FOR UPDATE SKIP LOCKED)
    RETURNING m.id, m.user_id
$$;

-- With p_mailbox the next action of that mailbox, so one connection carries out several. A mailbox
-- that failed comes after those that did not, however old its clicks are, and the failed ones take
-- turns: the one that failed longest ago is next.
CREATE FUNCTION mail_manager_claim_action(p_now timestamptz, p_lease_until timestamptz, p_mailbox uuid)
RETURNS TABLE (id uuid, user_id uuid, mailbox_id uuid)
LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    WITH next AS (
        SELECT a.id, m.mailbox_id FROM public.actions a
          JOIN public.messages m ON m.id = a.message_id AND m.user_id = a.user_id
          JOIN public.mailboxes b ON b.id = m.mailbox_id AND b.user_id = a.user_id
         WHERE a.state = 'confirmed' AND (a.lease_expires_at IS NULL OR a.lease_expires_at < p_now)
           AND (p_mailbox IS NULL OR m.mailbox_id = p_mailbox)
           AND (b.actions_paused_until IS NULL OR b.actions_paused_until <= p_now)
         ORDER BY b.actions_paused_until NULLS FIRST, a.decided_at, a.id
         LIMIT 1
           FOR UPDATE OF a SKIP LOCKED
    )
    UPDATE public.actions AS a
       SET lease_expires_at = p_lease_until, attempts = a.attempts + 1, updated_at = now()
      FROM next
     WHERE a.id = next.id
    RETURNING a.id, a.user_id, next.mailbox_id
$$;

CREATE FUNCTION mail_manager_delete_old_messages(p_before timestamptz)
RETURNS bigint
LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    WITH gone AS (DELETE FROM public.messages WHERE created_at < p_before RETURNING 1)
    SELECT count(*) FROM gone
$$;

REVOKE ALL ON FUNCTION mail_manager_claim_mailbox(timestamptz, timestamptz) FROM PUBLIC;
REVOKE ALL ON FUNCTION mail_manager_claim_action(timestamptz, timestamptz, uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION mail_manager_delete_old_messages(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION mail_manager_claim_mailbox(timestamptz, timestamptz) TO mail_manager_app;
GRANT EXECUTE ON FUNCTION mail_manager_claim_action(timestamptz, timestamptz, uuid) TO mail_manager_app;
GRANT EXECUTE ON FUNCTION mail_manager_delete_old_messages(timestamptz) TO mail_manager_app;

-- The role of the server owns nothing and may not create objects. A later migration needs no grant:
-- the default privileges cover the tables it adds.
GRANT USAGE ON SCHEMA public TO mail_manager_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO mail_manager_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO mail_manager_app;
REVOKE INSERT, UPDATE, DELETE ON goose_db_version FROM mail_manager_app;

-- +goose Down
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE SELECT, INSERT, UPDATE, DELETE ON TABLES FROM mail_manager_app;
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM mail_manager_app;
REVOKE USAGE ON SCHEMA public FROM mail_manager_app;
DROP FUNCTION mail_manager_delete_old_messages(timestamptz);
DROP FUNCTION mail_manager_claim_action(timestamptz, timestamptz, uuid);
DROP FUNCTION mail_manager_claim_mailbox(timestamptz, timestamptz);
DROP TABLE actions;
DROP TABLE messages;
DROP TABLE mailboxes;
DROP TABLE login_attempts;
DROP TABLE web_sessions;
DROP TABLE users;
