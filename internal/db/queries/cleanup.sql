-- SPDX-License-Identifier: Elastic-2.0

-- name: InsertScan :exec
INSERT INTO inbox_scans (id, user_id, mailbox_id, next_run_at, created_at)
VALUES (@id, @user_id, @mailbox_id, @next_run_at, @created_at);

-- name: GetScan :one
SELECT id, mailbox_id, state, uid_validity, last_uid, read_count, total_count, attempts, finished_at, error_code, created_at
FROM inbox_scans WHERE user_id = @user_id AND id = @id;

-- name: GetFinishedScan :one
SELECT id, mailbox_id, state, uid_validity, last_uid, read_count, total_count, attempts, finished_at, error_code, created_at
FROM inbox_scans WHERE user_id = @user_id AND mailbox_id = @mailbox_id AND state = 'done'
ORDER BY finished_at DESC, id DESC LIMIT 1;

-- name: GetOpenScan :one
-- The scan that runs or failed. A running one comes first.
SELECT id, mailbox_id, state, uid_validity, last_uid, read_count, total_count, attempts, finished_at, error_code, created_at
FROM inbox_scans WHERE user_id = @user_id AND mailbox_id = @mailbox_id AND state <> 'done'
ORDER BY state DESC, created_at DESC, id DESC LIMIT 1;

-- name: DeleteFailedScans :exec
DELETE FROM inbox_scans WHERE user_id = @user_id AND mailbox_id = @mailbox_id AND state = 'failed';

-- name: DeleteRunningScan :execrows
DELETE FROM inbox_scans WHERE user_id = @user_id AND mailbox_id = @mailbox_id AND state = 'running';

-- name: DeleteOtherScans :exec
DELETE FROM inbox_scans WHERE user_id = @user_id AND mailbox_id = @mailbox_id AND id <> @keep;

-- name: SetScanValidity :exec
UPDATE inbox_scans SET uid_validity = @uid_validity, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'running';

-- name: AdvanceScan :execrows
-- Only from the expected position, so no batch is stored twice and a stopped scan takes no more.
UPDATE inbox_scans SET last_uid = @last_uid, read_count = @read_count, total_count = @total_count,
       lease_expires_at = @lease_expires_at, attempts = 0, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'running' AND last_uid = @expected_last_uid;

-- name: DeferScan :exec
-- The scan gives up its turn and is free from next_run_at. attempts counts the failures in a row.
UPDATE inbox_scans SET lease_expires_at = NULL, next_run_at = @next_run_at, attempts = @attempts, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'running';

-- name: FinishScan :execrows
UPDATE inbox_scans SET state = @state, total_count = read_count, error_code = @error_code, finished_at = @now,
       lease_expires_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'running';

-- name: InsertScanMails :exec
-- COPY is not possible: PostgreSQL refuses it on a table with row-level security.
INSERT INTO scan_mails (id, user_id, scan_id, uid, sender_name, sender_address, received_at, seen, unsubscribable)
SELECT unnest(@ids::uuid[]), @user_id, @scan_id, unnest(@uids::bigint[]), unnest(@sender_names::text[]),
       unnest(@sender_addresses::text[]), unnest(@received_ats::timestamptz[]), unnest(@seens::boolean[]),
       unnest(@unsubscribables::boolean[]);

-- name: ListSenders :many
-- The id of a sender is the one of its newest mail, so no URL holds an address.
SELECT id, sender_name, sender_address, total, unread, oldest, newest, unsubscribable
FROM (
    SELECT (array_agg(m.id ORDER BY m.received_at DESC, m.uid DESC))[1]::uuid AS id,
           (array_agg(m.sender_name ORDER BY m.received_at DESC, m.uid DESC))[1]::text AS sender_name,
           m.sender_address,
           count(*) AS total,
           count(*) FILTER (WHERE NOT m.seen) AS unread,
           min(m.received_at)::timestamptz AS oldest,
           max(m.received_at)::timestamptz AS newest,
           bool_or(m.unsubscribable)::boolean AS unsubscribable
    FROM scan_mails m
    WHERE m.user_id = @user_id AND m.scan_id = @scan_id AND m.sender_address <> ''
    GROUP BY m.sender_address
) AS senders
WHERE (total, id) < (@before_total::bigint, @before_id::uuid)
ORDER BY total DESC, id DESC
LIMIT @max_rows;

-- name: GetScanSender :one
-- The sender of a mail of a finished scan.
SELECT m.scan_id, s.mailbox_id, s.uid_validity, m.sender_address
FROM scan_mails m JOIN inbox_scans s ON s.id = m.scan_id AND s.user_id = m.user_id
WHERE m.user_id = @user_id AND m.id = @id AND s.state = 'done' AND m.sender_address <> '';

-- name: GetUnsubscribableUID :one
SELECT uid FROM scan_mails
WHERE user_id = @user_id AND scan_id = @scan_id AND sender_address = @sender_address AND unsubscribable
ORDER BY received_at DESC, uid DESC LIMIT 1;

-- name: SelectScanUIDs :many
-- The oldest first. The limit is the most mails one search of a mail server may find.
SELECT uid FROM scan_mails
WHERE user_id = @user_id AND scan_id = @scan_id
  AND (sqlc.narg('sender_address')::text IS NULL OR sender_address = sqlc.narg('sender_address'))
  AND (sqlc.narg('before')::timestamptz IS NULL OR received_at < sqlc.narg('before'))
ORDER BY received_at, uid
LIMIT 1000000;

-- name: DeleteMovedScanMails :exec
DELETE FROM scan_mails m USING inbox_scans s
WHERE s.id = m.scan_id AND s.user_id = m.user_id AND m.user_id = @user_id AND s.mailbox_id = @mailbox_id
  AND s.uid_validity = @uid_validity AND m.uid = ANY(@uids::bigint[]);

-- name: SetScanMailsSeen :exec
UPDATE scan_mails m SET seen = true, updated_at = now() FROM inbox_scans s
WHERE s.id = m.scan_id AND s.user_id = m.user_id AND m.user_id = @user_id AND s.mailbox_id = @mailbox_id
  AND s.uid_validity = @uid_validity AND m.uid = ANY(@uids::bigint[]);

-- name: DeletePreviews :exec
DELETE FROM cleanups WHERE user_id = @user_id AND mailbox_id = @mailbox_id AND state = 'preview';

-- name: InsertCleanup :exec
INSERT INTO cleanups (id, user_id, mailbox_id, kind, target_folder, sender_address, older_than, uid_validity, uids, total_count, created_at)
VALUES (@id, @user_id, @mailbox_id, @kind, @target_folder, @sender_address, @older_than, @uid_validity, @uids::bigint[], @total_count, @created_at);

-- name: GetCleanup :one
SELECT id, mailbox_id, kind, target_folder, sender_address, older_than, state, uid_validity, total_count, processed_count,
       skipped_count, attempts, finished_at, error_code, created_at
FROM cleanups WHERE user_id = @user_id AND id = @id;

-- name: ListCleanups :many
SELECT id, mailbox_id, kind, target_folder, sender_address, older_than, state, uid_validity, total_count, processed_count,
       skipped_count, attempts, finished_at, error_code, created_at
FROM cleanups WHERE user_id = @user_id AND mailbox_id = @mailbox_id AND state <> 'preview'
ORDER BY created_at DESC, id DESC LIMIT 20;

-- name: ConfirmCleanup :execrows
UPDATE cleanups SET state = 'running', confirmed_at = @now::timestamptz, next_run_at = @now, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'preview';

-- name: StopCleanup :execrows
UPDATE cleanups SET state = 'stopped', uids = '{}', finished_at = @now, lease_expires_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'running';

-- name: NextCleanupUIDs :one
-- The next mails that are not processed yet.
SELECT coalesce(uids[processed_count + 1 : processed_count + @batch::integer], '{}')::bigint[] AS uids
FROM cleanups WHERE user_id = @user_id AND id = @id;

-- name: AdvanceCleanup :one
-- Also of a cleanup that was stopped meanwhile: what was moved is counted.
UPDATE cleanups SET processed_count = processed_count + @processed, skipped_count = skipped_count + @skipped,
       lease_expires_at = CASE WHEN state = 'running' THEN @lease_expires_at::timestamptz END, attempts = 0, updated_at = now()
WHERE user_id = @user_id AND id = @id AND processed_count = @expected_processed
RETURNING state;

-- name: DeferCleanup :exec
UPDATE cleanups SET lease_expires_at = NULL, next_run_at = @next_run_at, attempts = @attempts, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'running';

-- name: FinishCleanup :execrows
UPDATE cleanups SET state = @state, uids = '{}', error_code = @error_code, finished_at = @now, lease_expires_at = NULL,
       updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'running';

-- name: ClaimScan :many
SELECT id::uuid AS id, user_id::uuid AS user_id, mailbox_id::uuid AS mailbox_id
FROM mail_manager_claim_scan(@now::timestamptz, @lease_until::timestamptz);

-- name: ClaimCleanup :many
SELECT id::uuid AS id, user_id::uuid AS user_id, mailbox_id::uuid AS mailbox_id
FROM mail_manager_claim_cleanup(@now::timestamptz, @lease_until::timestamptz);

-- name: DeleteOldCleanup :one
SELECT mail_manager_delete_old_cleanup(@before::timestamptz, @previews_before::timestamptz);
