-- SPDX-License-Identifier: Elastic-2.0
-- +goose Up

-- A rule that the person switched on acts without a click: it archives, moves or marks as read.
ALTER TABLE rules
    ADD COLUMN automatic      boolean NOT NULL DEFAULT false,
    ADD COLUMN also_mark_read boolean NOT NULL DEFAULT false,
    -- Set while more mail matched than a rule may change at once. The person answers.
    ADD COLUMN held_at        timestamptz,
    ADD CONSTRAINT rules_automatic_check CHECK (NOT automatic OR action <> 'keep'),
    ADD CONSTRAINT rules_also_mark_read_check CHECK (NOT also_mark_read OR action IN ('archive', 'move')),
    ADD CONSTRAINT rules_held_check CHECK (held_at IS NULL OR automatic);

ALTER TABLE actions
    -- The rule that proposed it. A deleted rule leaves the action.
    ADD COLUMN rule_id               uuid,
    -- Without a click. decided_at stays null, so it counts as no decision and comes after clicks.
    ADD COLUMN automatic             boolean NOT NULL DEFAULT false,
    ADD COLUMN also_mark_read        boolean NOT NULL DEFAULT false,
    -- Both are written before the first command to the server and never overwritten.
    ADD COLUMN was_unread            boolean,
    ADD COLUMN moved_to              text CHECK (char_length(moved_to) BETWEEN 1 AND 500),
    ADD COLUMN undo_state            text CHECK (undo_state IN ('requested', 'done', 'failed')),
    ADD COLUMN undo_requested_at     timestamptz,
    ADD COLUMN undo_finished_at      timestamptz,
    ADD COLUMN undo_lease_expires_at timestamptz,
    ADD COLUMN undo_attempts         integer NOT NULL DEFAULT 0,
    ADD COLUMN undo_error_code       text CHECK (char_length(undo_error_code) <= 64),
    ADD CONSTRAINT actions_rule_fkey FOREIGN KEY (user_id, rule_id) REFERENCES rules (user_id, id) ON DELETE SET NULL (rule_id);
CREATE INDEX actions_rule_idx ON actions (user_id, rule_id);
CREATE INDEX actions_undo_idx ON actions (undo_requested_at) WHERE undo_state = 'requested';

-- A rule that is applied once to the mail that is in an inbox.
CREATE TABLE rule_runs (
    id               uuid PRIMARY KEY,
    user_id          uuid NOT NULL,
    mailbox_id       uuid NOT NULL,
    rule_id          uuid,
    kind             text NOT NULL CHECK (kind IN ('archive', 'move', 'mark_read')),
    -- Where the mails go, fixed when the run is made.
    target_folder    text CHECK (char_length(target_folder) BETWEEN 1 AND 500),
    also_mark_read   boolean NOT NULL DEFAULT false,
    state            text NOT NULL DEFAULT 'counting'
                     CHECK (state IN ('counting', 'preview', 'running', 'done', 'stopped', 'failed')),
    -- 0 until the inbox was opened for the first time.
    uid_validity     bigint NOT NULL DEFAULT 0,
    last_uid         bigint NOT NULL DEFAULT 0,
    -- The mails that are read and that are to read while counting.
    read_count       integer NOT NULL DEFAULT 0,
    inbox_count      integer NOT NULL DEFAULT 0,
    -- The mails that were counted, and of them those that are done and had left the inbox before.
    total_count      integer NOT NULL DEFAULT 0,
    processed_count  integer NOT NULL DEFAULT 0,
    skipped_count    integer NOT NULL DEFAULT 0,
    attempts         integer NOT NULL DEFAULT 0,
    next_run_at      timestamptz NOT NULL DEFAULT now(),
    lease_expires_at timestamptz,
    confirmed_at     timestamptz,
    finished_at      timestamptz,
    error_code       text CHECK (char_length(error_code) <= 64),
    undo_state       text CHECK (undo_state IN ('running', 'done', 'failed')),
    undone_count     integer NOT NULL DEFAULT 0,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CHECK ((kind = 'mark_read') = (target_folder IS NULL)),
    -- Nothing runs without the click.
    CHECK (state IN ('counting', 'preview') OR confirmed_at IS NOT NULL OR (state IN ('done', 'failed') AND total_count = 0)),
    UNIQUE (user_id, id),
    FOREIGN KEY (user_id, mailbox_id) REFERENCES mailboxes (user_id, id) ON DELETE CASCADE,
    FOREIGN KEY (user_id, rule_id) REFERENCES rules (user_id, id) ON DELETE SET NULL (rule_id)
);
CREATE INDEX rule_runs_mailbox_idx ON rule_runs (user_id, mailbox_id);
CREATE INDEX rule_runs_rule_idx ON rule_runs (user_id, rule_id);
-- One run of a mailbox works at a time.
CREATE UNIQUE INDEX rule_runs_working_idx ON rule_runs (mailbox_id)
    WHERE state IN ('counting', 'running') OR undo_state = 'running';

-- The mails of a run, for its undo. No sender and no subject.
CREATE TABLE rule_run_mails (
    id              uuid PRIMARY KEY,
    user_id         uuid NOT NULL,
    run_id          uuid NOT NULL,
    uid             bigint NOT NULL,
    message_id_hash bytea NOT NULL CHECK (octet_length(message_id_hash) = 32),
    was_unread      boolean NOT NULL,
    state           text NOT NULL DEFAULT 'waiting'
                    CHECK (state IN ('waiting', 'changing', 'changed', 'skipped', 'returning', 'returned', 'lost')),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (run_id, uid),
    FOREIGN KEY (user_id, run_id) REFERENCES rule_runs (user_id, id) ON DELETE CASCADE
);
CREATE INDEX rule_run_mails_run_idx ON rule_run_mails (user_id, run_id);
-- The look for new mail asks for the mails that an undo put back.
CREATE INDEX rule_run_mails_hash_idx ON rule_run_mails (user_id, message_id_hash);

-- +goose StatementBegin
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['rule_runs', 'rule_run_mails'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY person ON %I USING (user_id = NULLIF(current_setting(''app.user_id'', true), '''')::uuid) '
            'WITH CHECK (user_id = NULLIF(current_setting(''app.user_id'', true), '''')::uuid)', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- The oldest undo that is due, with up to 500 more of the same mailbox and folder, so one
-- connection puts them back.
CREATE FUNCTION mail_manager_claim_undo(p_now timestamptz, p_lease_until timestamptz)
RETURNS TABLE (id uuid, user_id uuid, mailbox_id uuid)
LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    WITH oldest AS (
        SELECT a.user_id, m.mailbox_id, a.moved_to FROM public.actions a
          JOIN public.messages m ON m.id = a.message_id AND m.user_id = a.user_id
         WHERE a.undo_state = 'requested' AND (a.undo_lease_expires_at IS NULL OR a.undo_lease_expires_at < p_now)
         ORDER BY a.undo_requested_at, a.id
         LIMIT 1
    ), batch AS (
        SELECT a.id, o.mailbox_id FROM public.actions a
          JOIN public.messages m ON m.id = a.message_id AND m.user_id = a.user_id
          JOIN oldest o ON o.user_id = a.user_id AND o.mailbox_id = m.mailbox_id
                       AND o.moved_to IS NOT DISTINCT FROM a.moved_to
         WHERE a.undo_state = 'requested' AND (a.undo_lease_expires_at IS NULL OR a.undo_lease_expires_at < p_now)
         ORDER BY a.undo_requested_at, a.id
         LIMIT 500
           FOR UPDATE OF a SKIP LOCKED
    )
    UPDATE public.actions AS a
       SET undo_lease_expires_at = p_lease_until, undo_attempts = a.undo_attempts + 1, updated_at = now()
      FROM batch
     WHERE a.id = batch.id
    RETURNING a.id, a.user_id, batch.mailbox_id
$$;

CREATE FUNCTION mail_manager_claim_rule_run(p_now timestamptz, p_lease_until timestamptz)
RETURNS TABLE (id uuid, user_id uuid, mailbox_id uuid)
LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    UPDATE public.rule_runs AS s
       SET lease_expires_at = p_lease_until, attempts = s.attempts + 1, updated_at = now()
     WHERE s.id = (
               SELECT c.id FROM public.rule_runs c
                WHERE (c.state IN ('counting', 'running') OR c.undo_state = 'running') AND c.next_run_at <= p_now
                  AND (c.lease_expires_at IS NULL OR c.lease_expires_at < p_now)
                ORDER BY c.next_run_at, c.id
                LIMIT 1
                  FOR UPDATE SKIP LOCKED)
    RETURNING s.id, s.user_id, s.mailbox_id
$$;

CREATE FUNCTION mail_manager_delete_old_rule_runs(p_before timestamptz, p_previews_before timestamptz)
RETURNS bigint
LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    WITH gone AS (
        DELETE FROM public.rule_runs
         WHERE created_at < p_before OR (confirmed_at IS NULL AND created_at < p_previews_before)
        RETURNING 1
    )
    SELECT count(*) FROM gone
$$;

REVOKE ALL ON FUNCTION mail_manager_claim_undo(timestamptz, timestamptz) FROM PUBLIC;
REVOKE ALL ON FUNCTION mail_manager_claim_rule_run(timestamptz, timestamptz) FROM PUBLIC;
REVOKE ALL ON FUNCTION mail_manager_delete_old_rule_runs(timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION mail_manager_claim_undo(timestamptz, timestamptz) TO mail_manager_app;
GRANT EXECUTE ON FUNCTION mail_manager_claim_rule_run(timestamptz, timestamptz) TO mail_manager_app;
GRANT EXECUTE ON FUNCTION mail_manager_delete_old_rule_runs(timestamptz, timestamptz) TO mail_manager_app;

-- +goose Down
-- An older program would carry out what waits, so it goes back to a proposal.
UPDATE actions SET state = 'proposed', lease_expires_at = NULL WHERE automatic AND state = 'confirmed';
DROP FUNCTION mail_manager_delete_old_rule_runs(timestamptz, timestamptz);
DROP FUNCTION mail_manager_claim_rule_run(timestamptz, timestamptz);
DROP FUNCTION mail_manager_claim_undo(timestamptz, timestamptz);
DROP TABLE rule_run_mails;
DROP TABLE rule_runs;
ALTER TABLE actions
    DROP COLUMN rule_id, DROP COLUMN automatic, DROP COLUMN also_mark_read, DROP COLUMN was_unread,
    DROP COLUMN moved_to, DROP COLUMN undo_state, DROP COLUMN undo_requested_at, DROP COLUMN undo_finished_at,
    DROP COLUMN undo_lease_expires_at, DROP COLUMN undo_attempts, DROP COLUMN undo_error_code;
ALTER TABLE rules DROP COLUMN held_at, DROP COLUMN also_mark_read, DROP COLUMN automatic;
