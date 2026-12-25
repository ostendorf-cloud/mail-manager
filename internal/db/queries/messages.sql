-- SPDX-License-Identifier: Elastic-2.0

-- name: InsertMessage :execrows
INSERT INTO messages (id, user_id, mailbox_id, uid_validity, uid, message_id_hash, sender_name, sender_address,
    subject, received_at, seen, list_id, github_reason, github_kind, recipients, automated, state, category, rule_id, created_at)
VALUES (@id, @user_id, @mailbox_id, @uid_validity, @uid, @message_id_hash, @sender_name, @sender_address,
    @subject, @received_at, @seen, @list_id, @github_reason, @github_kind, @recipients, @automated, @state, @category, @rule_id, @created_at)
ON CONFLICT (mailbox_id, uid_validity, uid) DO NOTHING;

-- name: ListStoredUIDs :many
-- Which of the UIDs of one batch are stored already.
SELECT uid FROM messages
WHERE user_id = @user_id AND mailbox_id = @mailbox_id AND uid_validity = @uid_validity AND uid = ANY(@uids::bigint[])
ORDER BY uid LIMIT 1000;

-- name: MoveMessageToUID :execrows
-- After a change of UIDVALIDITY a known message gets its new UID. One message takes one new UID.
UPDATE messages SET uid_validity = @uid_validity, uid = @uid, in_inbox = true, updated_at = now()
WHERE messages.id = (
    SELECT m.id FROM messages m
    WHERE m.user_id = @user_id AND m.mailbox_id = @mailbox_id AND m.message_id_hash = @message_id_hash
      AND m.uid_validity <> @uid_validity
    ORDER BY m.id LIMIT 1
);

-- name: ListInboxMessages :many
SELECT id, uid_validity, uid, seen, in_inbox FROM messages
WHERE user_id = @user_id AND mailbox_id = @mailbox_id AND uid_validity = @uid_validity AND in_inbox;

-- name: SetMessagesSeen :exec
UPDATE messages SET seen = @seen, updated_at = now() WHERE user_id = @user_id AND id = ANY(@ids::uuid[]);

-- name: SetMessagesGone :exec
UPDATE messages SET in_inbox = false, updated_at = now() WHERE user_id = @user_id AND id = ANY(@ids::uuid[]);

-- name: ObsoleteStaleMessages :exec
-- Messages of another UIDVALIDITY that were not found again are no longer in the inbox.
UPDATE messages SET in_inbox = false, updated_at = now()
WHERE user_id = @user_id AND mailbox_id = @mailbox_id AND uid_validity <> @uid_validity AND in_inbox;

-- name: ObsoleteProposals :exec
UPDATE actions SET state = 'obsolete', finished_at = @now, updated_at = now()
WHERE actions.user_id = @user_id AND actions.state = 'proposed' AND actions.message_id IN (
    SELECT m.id FROM messages m WHERE m.user_id = @user_id AND m.mailbox_id = @mailbox_id AND NOT m.in_inbox);

-- name: ListPendingMessages :many
-- Personal mail first, then the newest.
SELECT id, uid_validity, uid, sender_name, sender_address, subject, received_at, automated, attempts, provider_errors
FROM messages
WHERE user_id = @user_id AND mailbox_id = @mailbox_id AND state = 'pending' AND in_inbox
  AND uid_validity = @uid_validity AND (retry_at IS NULL OR retry_at <= @now)
  AND (NOT automated OR @with_automated::boolean)
ORDER BY automated, received_at DESC, id DESC
LIMIT @max_rows;

-- name: CountAsked :one
SELECT count(*) AS total, count(*) FILTER (WHERE automated) AS automated
FROM messages WHERE user_id = @user_id AND asked_at >= @since;

-- name: SaveSummary :many
-- The category of a rule stays.
UPDATE messages SET state = 'summarized', category = CASE WHEN rule_id IS NULL THEN @category ELSE category END, summary = @summary, model = @model,
       summarized_at = @now, asked_at = @now, retry_at = NULL, attempts = attempts + 1, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'pending'
RETURNING rule_id;

-- name: SaveUnusableAnswer :exec
UPDATE messages SET attempts = attempts + 1, asked_at = @now,
       state = CASE WHEN attempts + 1 >= 2 THEN 'failed' ELSE 'pending' END, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'pending';

-- name: SaveProviderError :exec
UPDATE messages SET provider_errors = provider_errors + 1, retry_at = @retry_at, updated_at = now()
WHERE user_id = @user_id AND id = @id;

-- name: CountDay :many
-- A mail counts in its category when it has one, so a kept mail of a rule shows there before its summary.
SELECT coalesce(m.category, 'not_summarized')::text AS category,
       count(*) AS total
FROM messages m
WHERE m.user_id = @user_id AND m.received_at >= @from_time AND m.received_at < @to_time
GROUP BY 1;

-- name: CountDayAutomatic :many
-- What the rules did by themselves with the mail of the day, one row per rule.
SELECT a.rule_id,
       count(*) FILTER (WHERE a.state = 'done') AS done,
       count(*) FILTER (WHERE a.state = 'failed') AS failed,
       count(*) FILTER (WHERE a.state = 'done' AND (a.undo_state IS NULL OR a.undo_state = 'failed')
                        AND (a.kind = 'mark_read' OR NOT m.in_inbox)) AS undoable
FROM messages m
JOIN LATERAL (
    SELECT x.kind, x.state, x.automatic, x.undo_state, x.rule_id FROM actions x
    WHERE x.user_id = m.user_id AND x.message_id = m.id
    ORDER BY x.created_at DESC, x.id DESC LIMIT 1
) a ON a.automatic AND a.state IN ('confirmed', 'done', 'failed')
WHERE m.user_id = @user_id AND m.received_at >= @from_time AND m.received_at < @to_time
GROUP BY a.rule_id ORDER BY a.rule_id LIMIT 201;

-- name: CountDayLists :many
SELECT list_id, count(*) AS total, count(*) FILTER (WHERE NOT seen) AS unread,
       count(*) FILTER (WHERE in_inbox) AS in_inbox,
       count(*) FILTER (WHERE EXISTS (
           SELECT 1 FROM actions a WHERE a.user_id = messages.user_id AND a.message_id = messages.id AND a.state = 'proposed'
       )) AS open_proposals
FROM messages
WHERE messages.user_id = @user_id AND received_at >= @from_time AND received_at < @to_time AND messages.state = 'grouped'
GROUP BY list_id ORDER BY total DESC, list_id LIMIT 500;

-- name: ListMessages :many
-- Newest first. Without list_id the messages of lists are left out of their category.
SELECT m.id, m.mailbox_id, m.sender_name, m.sender_address, m.subject, m.received_at, m.seen, m.in_inbox,
       m.list_id, m.github_reason, m.github_kind, m.recipients, m.rule_id, m.state, m.category, m.summary, m.model,
       coalesce(a.id, '00000000-0000-0000-0000-000000000000'::uuid) AS action_id, coalesce(a.kind, '') AS action_kind, a.target_folder,
       coalesce(a.proposed_by, '') AS proposed_by, coalesce(a.state, '') AS action_state, a.error_code,
       coalesce(a.automatic, false) AS automatic, coalesce(a.also_mark_read, false) AS also_mark_read,
       a.undo_state, a.undo_error_code
FROM messages m
LEFT JOIN LATERAL (
    SELECT x.id, x.kind, x.target_folder, x.proposed_by, x.state, x.error_code, x.automatic, x.also_mark_read,
           x.undo_state, x.undo_error_code, x.rule_id FROM actions x
    WHERE x.user_id = m.user_id AND x.message_id = m.id
    ORDER BY x.created_at DESC, x.id DESC LIMIT 1
) a ON true
WHERE m.user_id = @user_id AND m.received_at >= @from_time AND m.received_at < @to_time
  AND (sqlc.narg('mailbox_id')::uuid IS NULL OR m.mailbox_id = sqlc.narg('mailbox_id'))
  AND (sqlc.narg('list_id')::text IS NULL OR (m.list_id = sqlc.narg('list_id') AND m.state = 'grouped'))
  AND (sqlc.narg('category')::text IS NULL
       OR (sqlc.narg('category') = 'not_summarized' AND m.category IS NULL)
       OR (m.category = sqlc.narg('category') AND m.state <> 'grouped'))
  -- What a rule did by itself: of one rule, or of those that are deleted.
  AND (sqlc.narg('automatic_rule')::uuid IS NULL AND NOT @automatic_deleted::boolean
       OR (a.automatic AND a.state IN ('confirmed', 'done', 'failed')
           AND (a.rule_id = sqlc.narg('automatic_rule') OR (@automatic_deleted::boolean AND a.rule_id IS NULL))))
  AND (m.received_at, m.id) < (@before_time::timestamptz, @before_id::uuid)
ORDER BY m.received_at DESC, m.id DESC
LIMIT @max_rows;

-- name: GetMessage :one
SELECT m.id, m.mailbox_id, m.uid_validity, m.uid, m.message_id_hash, m.sender_name, m.sender_address, m.subject,
       m.received_at, m.seen, m.in_inbox, m.list_id, m.github_reason, m.github_kind, m.recipients, m.rule_id,
       m.state, m.category, m.summary, m.model,
       coalesce(a.id, '00000000-0000-0000-0000-000000000000'::uuid) AS action_id, coalesce(a.kind, '') AS action_kind, a.target_folder,
       coalesce(a.proposed_by, '') AS proposed_by, coalesce(a.state, '') AS action_state, a.error_code,
       coalesce(a.automatic, false) AS automatic, coalesce(a.also_mark_read, false) AS also_mark_read,
       a.undo_state, a.undo_error_code
FROM messages m
LEFT JOIN LATERAL (
    SELECT x.id, x.kind, x.target_folder, x.proposed_by, x.state, x.error_code, x.automatic, x.also_mark_read,
           x.undo_state, x.undo_error_code, x.rule_id FROM actions x
    WHERE x.user_id = m.user_id AND x.message_id = m.id
    ORDER BY x.created_at DESC, x.id DESC LIMIT 1
) a ON true
WHERE m.user_id = @user_id AND m.id = @id;

-- name: DeleteOldMessages :one
SELECT mail_manager_delete_old_messages(@before::timestamptz)::bigint AS deleted;

-- name: ReviveMessage :execrows
-- A mail that was moved back into the inbox has a new UID. It does not appear twice.
UPDATE messages SET uid_validity = @uid_validity, uid = @uid, in_inbox = true, updated_at = now()
WHERE messages.id = (
    SELECT m.id FROM messages m
    WHERE m.user_id = @user_id AND m.mailbox_id = @mailbox_id AND m.message_id_hash = @message_id_hash AND NOT m.in_inbox
    ORDER BY m.id LIMIT 1
);

-- name: SetMessageMoved :exec
UPDATE messages SET in_inbox = false, updated_at = now() WHERE user_id = @user_id AND id = @id;
