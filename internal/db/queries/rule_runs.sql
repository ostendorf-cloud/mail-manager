-- SPDX-License-Identifier: Elastic-2.0

-- name: InsertRun :exec
INSERT INTO rule_runs (id, user_id, mailbox_id, rule_id, kind, target_folder, also_mark_read, next_run_at, created_at)
VALUES (@id, @user_id, @mailbox_id, @rule_id, @kind, @target_folder, @also_mark_read, @next_run_at, @created_at);

-- name: GetRun :one
SELECT r.id, r.mailbox_id, r.rule_id, r.kind, r.target_folder, r.also_mark_read, r.state, r.uid_validity, r.last_uid,
       r.read_count, r.inbox_count, r.total_count, r.processed_count, r.skipped_count, r.attempts, r.lease_expires_at,
       r.confirmed_at, r.finished_at, r.error_code, r.undo_state, r.undone_count, r.created_at,
       (SELECT count(*) FROM rule_run_mails m WHERE m.user_id = r.user_id AND m.run_id = r.id AND m.state = 'lost') AS lost_count,
       (SELECT count(*) FROM rule_run_mails m WHERE m.user_id = r.user_id AND m.run_id = r.id
        AND m.state IN ('changing', 'changed', 'returning')) AS undoable_count
FROM rule_runs r WHERE r.user_id = @user_id AND r.id = @id;

-- name: ListRuns :many
SELECT r.id, r.mailbox_id, r.rule_id, r.kind, r.target_folder, r.also_mark_read, r.state, r.uid_validity, r.last_uid,
       r.read_count, r.inbox_count, r.total_count, r.processed_count, r.skipped_count, r.attempts, r.lease_expires_at,
       r.confirmed_at, r.finished_at, r.error_code, r.undo_state, r.undone_count, r.created_at,
       (SELECT count(*) FROM rule_run_mails m WHERE m.user_id = r.user_id AND m.run_id = r.id AND m.state = 'lost') AS lost_count,
       (SELECT count(*) FROM rule_run_mails m WHERE m.user_id = r.user_id AND m.run_id = r.id
        AND m.state IN ('changing', 'changed', 'returning')) AS undoable_count
FROM rule_runs r WHERE r.user_id = @user_id ORDER BY r.created_at DESC, r.id DESC LIMIT 20;

-- name: DeleteUnconfirmedRuns :execrows
-- Runs that count or wait for their click. Without a mailbox those of every mailbox.
DELETE FROM rule_runs WHERE user_id = @user_id AND state IN ('counting', 'preview')
  AND (sqlc.narg('mailbox_id')::uuid IS NULL OR mailbox_id = sqlc.narg('mailbox_id'));

-- name: DeleteUnconfirmedRun :execrows
DELETE FROM rule_runs WHERE user_id = @user_id AND id = @id AND state IN ('counting', 'preview');

-- name: ConfirmRun :execrows
UPDATE rule_runs SET state = 'running', confirmed_at = @now::timestamptz, attempts = 0, next_run_at = @now,
       lease_expires_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'preview';

-- name: ClaimRun :many
SELECT id::uuid AS id, user_id::uuid AS user_id, mailbox_id::uuid AS mailbox_id
FROM mail_manager_claim_rule_run(@now::timestamptz, @lease_until::timestamptz);

-- name: SetRunValidity :exec
UPDATE rule_runs SET uid_validity = @uid_validity, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'counting';

-- name: AdvanceRunCount :execrows
-- Moves the position of the counting. No row when the run is gone or another turn is further.
UPDATE rule_runs SET last_uid = @last_uid, read_count = @read_count, inbox_count = @inbox_count,
       total_count = total_count + @counted::integer, lease_expires_at = @lease_expires_at, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'counting' AND last_uid = @expected_last_uid;

-- name: InsertRunMails :exec
INSERT INTO rule_run_mails (id, user_id, run_id, uid, message_id_hash, was_unread)
SELECT o.id, @user_id, @run_id, o.uid, o.message_id_hash, o.was_unread
FROM (SELECT unnest(@ids::uuid[]) AS id, unnest(@uids::bigint[]) AS uid, unnest(@hashes::bytea[]) AS message_id_hash,
             unnest(@was_unreads::boolean[]) AS was_unread) AS o
ON CONFLICT (run_id, uid) DO NOTHING;

-- name: ListDecidedUIDs :many
-- Which of these mails of the inbox the person decided about.
SELECT m.uid FROM messages m
WHERE m.user_id = @user_id AND m.mailbox_id = @mailbox_id AND m.uid_validity = @uid_validity AND m.uid = ANY(@uids::bigint[])
  AND EXISTS (SELECT 1 FROM actions a WHERE a.user_id = m.user_id AND a.message_id = m.id AND a.decided_at IS NOT NULL
              AND a.state IN ('confirmed', 'done', 'failed', 'dismissed'))
ORDER BY m.uid LIMIT 1000;

-- name: FinishCounting :execrows
-- A count of nothing is done, there is nothing to click.
UPDATE rule_runs SET state = CASE WHEN total_count = 0 THEN 'done' ELSE 'preview' END,
       finished_at = CASE WHEN total_count = 0 THEN @now::timestamptz END, lease_expires_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'counting';

-- name: FinishRun :execrows
-- A count that failed counted nothing.
UPDATE rule_runs SET state = @state::text, error_code = sqlc.narg('error_code'), finished_at = @now::timestamptz,
       total_count = CASE WHEN confirmed_at IS NULL THEN 0 ELSE total_count END, lease_expires_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state IN ('counting', 'running');

-- name: StopRun :execrows
UPDATE rule_runs SET state = 'stopped', finished_at = @now::timestamptz, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'running';

-- name: DeferRun :exec
UPDATE rule_runs SET next_run_at = @next_run_at, attempts = @attempts, lease_expires_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = @id;

-- name: ReleaseRun :exec
UPDATE rule_runs SET lease_expires_at = NULL, updated_at = now() WHERE user_id = @user_id AND id = @id;

-- name: RenewRunLease :exec
UPDATE rule_runs SET lease_expires_at = @lease_expires_at, updated_at = now() WHERE user_id = @user_id AND id = @id;

-- name: LockRunningRun :one
-- Holds a stop back until the batch is marked as begun.
SELECT id FROM rule_runs WHERE user_id = @user_id AND id = @id AND state = 'running' FOR UPDATE;

-- name: NextRunMails :many
SELECT id, uid, message_id_hash, was_unread, state FROM rule_run_mails
WHERE user_id = @user_id AND run_id = @run_id AND state = ANY(@states::text[])
ORDER BY uid LIMIT @max_rows;

-- name: SetRunMails :exec
UPDATE rule_run_mails SET state = o.state, was_unread = o.was_unread, updated_at = now()
FROM (SELECT unnest(@ids::uuid[]) AS id, unnest(@states::text[]) AS state, unnest(@was_unreads::boolean[]) AS was_unread) AS o
WHERE rule_run_mails.user_id = @user_id AND rule_run_mails.id = o.id;

-- name: SetRunMailStates :exec
UPDATE rule_run_mails SET state = @state::text, updated_at = now() WHERE user_id = @user_id AND id = ANY(@ids::uuid[]);

-- name: AdvanceRun :one
-- Counts a batch, also of a run that was stopped meanwhile.
UPDATE rule_runs SET processed_count = processed_count + @processed::integer, skipped_count = skipped_count + @skipped::integer,
       lease_expires_at = @lease_expires_at, updated_at = now()
WHERE user_id = @user_id AND id = @id AND processed_count = @expected_processed
RETURNING state;

-- name: SetRunMessagesMoved :exec
UPDATE messages SET in_inbox = false, updated_at = now()
WHERE user_id = @user_id AND mailbox_id = @mailbox_id AND uid_validity = @uid_validity AND uid = ANY(@uids::bigint[]);

-- name: SetRunMessagesSeen :exec
UPDATE messages SET seen = true, updated_at = now()
WHERE user_id = @user_id AND mailbox_id = @mailbox_id AND uid_validity = @uid_validity AND uid = ANY(@uids::bigint[]);

-- name: StartRunUndo :execrows
-- Only when no turn works on the run, so none adds a mail after the click.
UPDATE rule_runs SET undo_state = 'running', attempts = 0, next_run_at = @now::timestamptz, lease_expires_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state IN ('done', 'stopped', 'failed') AND confirmed_at IS NOT NULL
  AND (undo_state IS NULL OR undo_state = 'failed') AND (lease_expires_at IS NULL OR lease_expires_at < @now);

-- name: ReturnRunMails :exec
UPDATE rule_run_mails SET state = 'returning', updated_at = now()
WHERE user_id = @user_id AND run_id = @run_id AND state IN ('changing', 'changed');

-- name: AdvanceRunUndo :exec
UPDATE rule_runs SET undone_count = undone_count + @undone::integer, lease_expires_at = @lease_expires_at, updated_at = now()
WHERE user_id = @user_id AND id = @id;

-- name: FinishRunUndo :exec
UPDATE rule_runs SET undo_state = @state::text, error_code = sqlc.narg('error_code'), lease_expires_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = @id AND undo_state = 'running';

-- name: ListReturnedHashes :many
-- Which of these mails an undo of a run put back or could not find.
SELECT DISTINCT m.message_id_hash FROM rule_run_mails m
JOIN rule_runs r ON r.id = m.run_id AND r.user_id = m.user_id
WHERE m.user_id = @user_id AND r.mailbox_id = @mailbox_id AND m.message_id_hash = ANY(@hashes::bytea[])
  AND m.state IN ('returning', 'returned', 'lost')
ORDER BY m.message_id_hash LIMIT 1000;

-- name: ListRunSample :many
SELECT uid FROM rule_run_mails WHERE user_id = @user_id AND run_id = @run_id ORDER BY uid DESC LIMIT 10;

-- name: DeleteOldRuleRuns :one
SELECT mail_manager_delete_old_rule_runs(@before::timestamptz, @previews_before::timestamptz)::bigint AS deleted;
