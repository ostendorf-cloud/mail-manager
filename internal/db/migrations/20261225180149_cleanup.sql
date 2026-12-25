-- SPDX-License-Identifier: Elastic-2.0
-- +goose Up

-- What the overview of an inbox and the cleanups need. No subject and no address to unsubscribe
-- is stored.
CREATE TABLE inbox_scans (
    id               uuid PRIMARY KEY,
    user_id          uuid NOT NULL,
    mailbox_id       uuid NOT NULL,
    state            text NOT NULL DEFAULT 'running' CHECK (state IN ('running', 'done', 'failed')),
    -- 0 until the inbox was opened for the first time.
    uid_validity     bigint NOT NULL DEFAULT 0,
    last_uid         bigint NOT NULL DEFAULT 0,
    read_count       integer NOT NULL DEFAULT 0,
    total_count      integer NOT NULL DEFAULT 0,
    attempts         integer NOT NULL DEFAULT 0,
    -- The next turn: now after a part of the work, later after a failure.
    next_run_at      timestamptz NOT NULL DEFAULT now(),
    lease_expires_at timestamptz,
    finished_at      timestamptz,
    error_code       text CHECK (char_length(error_code) <= 64),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, id),
    FOREIGN KEY (user_id, mailbox_id) REFERENCES mailboxes (user_id, id) ON DELETE CASCADE
);
CREATE INDEX inbox_scans_mailbox_idx ON inbox_scans (user_id, mailbox_id);
CREATE UNIQUE INDEX inbox_scans_running_idx ON inbox_scans (mailbox_id) WHERE state = 'running';

CREATE TABLE scan_mails (
    id              uuid PRIMARY KEY,
    user_id         uuid NOT NULL,
    scan_id         uuid NOT NULL,
    uid             bigint NOT NULL,
    sender_name     text NOT NULL DEFAULT '' CHECK (char_length(sender_name) <= 200),
    -- In lower case, so one sender is one group.
    sender_address  text NOT NULL DEFAULT '' CHECK (char_length(sender_address) <= 320),
    received_at     timestamptz NOT NULL,
    seen            boolean NOT NULL,
    -- Whether the mail names an address to unsubscribe. The address itself is not stored.
    unsubscribable  boolean NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (scan_id, uid),
    FOREIGN KEY (user_id, scan_id) REFERENCES inbox_scans (user_id, id) ON DELETE CASCADE
);
CREATE INDEX scan_mails_sender_idx ON scan_mails (user_id, scan_id, sender_address);

CREATE TABLE cleanups (
    id               uuid PRIMARY KEY,
    user_id          uuid NOT NULL,
    mailbox_id       uuid NOT NULL,
    kind             text NOT NULL CHECK (kind IN ('archive', 'move', 'mark_read', 'delete')),
    -- Where the mails go, fixed when the preview is made. Of a delete it is the trash.
    target_folder    text CHECK (char_length(target_folder) BETWEEN 1 AND 500),
    sender_address   text CHECK (char_length(sender_address) BETWEEN 1 AND 320),
    older_than       date,
    state            text NOT NULL DEFAULT 'preview' CHECK (state IN ('preview', 'running', 'done', 'failed', 'stopped')),
    uid_validity     bigint NOT NULL,
    -- The mails that were counted and shown. Emptied when the cleanup ends.
    uids             bigint[] NOT NULL,
    total_count      integer NOT NULL CHECK (total_count > 0),
    processed_count  integer NOT NULL DEFAULT 0,
    -- Of the processed ones, those that had left the inbox before.
    skipped_count    integer NOT NULL DEFAULT 0,
    attempts         integer NOT NULL DEFAULT 0,
    next_run_at      timestamptz NOT NULL DEFAULT now(),
    lease_expires_at timestamptz,
    confirmed_at     timestamptz,
    finished_at      timestamptz,
    error_code       text CHECK (char_length(error_code) <= 64),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CHECK ((kind = 'mark_read') = (target_folder IS NULL)),
    CHECK (sender_address IS NOT NULL OR older_than IS NOT NULL),
    -- Nothing runs without the click.
    CHECK (state = 'preview' OR confirmed_at IS NOT NULL),
    FOREIGN KEY (user_id, mailbox_id) REFERENCES mailboxes (user_id, id) ON DELETE CASCADE
);
CREATE INDEX cleanups_mailbox_idx ON cleanups (user_id, mailbox_id);
CREATE INDEX cleanups_running_idx ON cleanups (next_run_at) WHERE state = 'running';

-- +goose StatementBegin
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['inbox_scans', 'scan_mails', 'cleanups'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY person ON %I USING (user_id = NULLIF(current_setting(''app.user_id'', true), '''')::uuid) '
            'WITH CHECK (user_id = NULLIF(current_setting(''app.user_id'', true), '''')::uuid)', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- The background work of the cleanup looks across all people with these functions and with no
-- other means. The claims return ids only.
CREATE FUNCTION mail_manager_claim_scan(p_now timestamptz, p_lease_until timestamptz)
RETURNS TABLE (id uuid, user_id uuid, mailbox_id uuid)
LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    UPDATE public.inbox_scans AS s
       SET lease_expires_at = p_lease_until, attempts = s.attempts + 1, updated_at = now()
     WHERE s.id = (
               SELECT c.id FROM public.inbox_scans c
                WHERE c.state = 'running' AND c.next_run_at <= p_now
                  AND (c.lease_expires_at IS NULL OR c.lease_expires_at < p_now)
                ORDER BY c.next_run_at, c.id
                LIMIT 1
                  FOR UPDATE SKIP LOCKED)
    RETURNING s.id, s.user_id, s.mailbox_id
$$;

CREATE FUNCTION mail_manager_claim_cleanup(p_now timestamptz, p_lease_until timestamptz)
RETURNS TABLE (id uuid, user_id uuid, mailbox_id uuid)
LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    UPDATE public.cleanups AS s
       SET lease_expires_at = p_lease_until, attempts = s.attempts + 1, updated_at = now()
     WHERE s.id = (
               SELECT c.id FROM public.cleanups c
                WHERE c.state = 'running' AND c.next_run_at <= p_now
                  AND (c.lease_expires_at IS NULL OR c.lease_expires_at < p_now)
                ORDER BY c.next_run_at, c.id
                LIMIT 1
                  FOR UPDATE SKIP LOCKED)
    RETURNING s.id, s.user_id, s.mailbox_id
$$;

CREATE FUNCTION mail_manager_delete_old_cleanup(p_before timestamptz, p_previews_before timestamptz)
RETURNS bigint
LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    WITH scans AS (DELETE FROM public.inbox_scans WHERE created_at < p_before RETURNING 1),
    jobs AS (
        DELETE FROM public.cleanups
         WHERE created_at < p_before OR (state = 'preview' AND created_at < p_previews_before)
        RETURNING 1
    )
    SELECT (SELECT count(*) FROM scans) + (SELECT count(*) FROM jobs)
$$;

REVOKE ALL ON FUNCTION mail_manager_claim_scan(timestamptz, timestamptz) FROM PUBLIC;
REVOKE ALL ON FUNCTION mail_manager_claim_cleanup(timestamptz, timestamptz) FROM PUBLIC;
REVOKE ALL ON FUNCTION mail_manager_delete_old_cleanup(timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION mail_manager_claim_scan(timestamptz, timestamptz) TO mail_manager_app;
GRANT EXECUTE ON FUNCTION mail_manager_claim_cleanup(timestamptz, timestamptz) TO mail_manager_app;
GRANT EXECUTE ON FUNCTION mail_manager_delete_old_cleanup(timestamptz, timestamptz) TO mail_manager_app;

-- +goose Down
DROP FUNCTION mail_manager_delete_old_cleanup(timestamptz, timestamptz);
DROP FUNCTION mail_manager_claim_cleanup(timestamptz, timestamptz);
DROP FUNCTION mail_manager_claim_scan(timestamptz, timestamptz);
DROP TABLE cleanups;
DROP TABLE scan_mails;
DROP TABLE inbox_scans;
