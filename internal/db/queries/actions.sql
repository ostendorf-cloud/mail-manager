-- SPDX-License-Identifier: Elastic-2.0

-- name: InsertAction :execrows
-- One open action per message: a second one is not added.
INSERT INTO actions (id, user_id, message_id, kind, target_folder, proposed_by, state, decided_at, created_at, rule_id, automatic, also_mark_read)
VALUES (@id, @user_id, @message_id, @kind, @target_folder, @proposed_by, @state, @decided_at, @created_at, @rule_id, @automatic, @also_mark_read)
ON CONFLICT (message_id) WHERE state IN ('proposed', 'confirmed') DO NOTHING;

-- name: DismissOpenProposal :exec
UPDATE actions SET state = 'dismissed', decided_at = @now, automatic = false, updated_at = now()
WHERE user_id = @user_id AND message_id = @message_id AND state = 'proposed';

-- name: GetAction :one
SELECT id, message_id, kind, target_folder, proposed_by, state, attempts, error_code, rule_id, automatic, also_mark_read,
       was_unread, moved_to, undo_state
FROM actions WHERE user_id = @user_id AND id = @id;

-- name: ConfirmAction :execrows
UPDATE actions SET state = 'confirmed', decided_at = @now, automatic = false, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'proposed';

-- name: DismissAction :execrows
UPDATE actions SET state = 'dismissed', decided_at = @now, automatic = false, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'proposed';

-- name: FinishAction :execrows
UPDATE actions SET state = @state, error_code = @error_code, finished_at = @now, lease_expires_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'confirmed';

-- name: ReleaseAction :exec
-- An action that stays confirmed is free again. The pause of its mailbox holds it back.
UPDATE actions SET lease_expires_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'confirmed';

-- name: ClaimAction :many
SELECT id::uuid AS id, user_id::uuid AS user_id, mailbox_id::uuid AS mailbox_id
FROM mail_manager_claim_action(@now::timestamptz, @lease_until::timestamptz, sqlc.narg('mailbox')::uuid);

-- name: StartChange :exec
-- Written before the first command to the server. A later attempt keeps what the first one stored.
UPDATE actions SET was_unread = coalesce(was_unread, @was_unread::boolean),
       moved_to = coalesce(moved_to, sqlc.narg('moved_to')::text), updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'confirmed';

-- name: CountWaitingAutomatic :many
-- The automatic actions of one mailbox that wait, per rule.
SELECT a.rule_id, count(*) AS total
FROM actions a JOIN messages m ON m.id = a.message_id AND m.user_id = a.user_id
WHERE a.user_id = @user_id AND m.mailbox_id = @mailbox_id AND a.state = 'proposed' AND a.automatic AND a.rule_id IS NOT NULL
GROUP BY a.rule_id ORDER BY a.rule_id LIMIT 200;

-- name: ConfirmAutomatic :exec
-- Without a mailbox those of every mailbox. decided_at stays null: the person did not decide.
UPDATE actions SET state = 'confirmed', attempts = 0, updated_at = now()
WHERE actions.user_id = @user_id AND actions.rule_id = @rule_id AND actions.state = 'proposed' AND actions.automatic
  AND actions.message_id IN (SELECT m.id FROM messages m WHERE m.user_id = @user_id
      AND (sqlc.narg('mailbox_id')::uuid IS NULL OR m.mailbox_id = sqlc.narg('mailbox_id')));

-- name: CountHeld :many
SELECT rule_id, count(*) AS total FROM actions
WHERE user_id = @user_id AND state = 'proposed' AND automatic AND rule_id IS NOT NULL
GROUP BY rule_id ORDER BY rule_id LIMIT 200;

-- name: RequeueAutomatic :many
-- Automatic actions that no connection works on become proposals that still wait. Without a rule
-- those of every rule.
UPDATE actions SET state = 'proposed', lease_expires_at = NULL, updated_at = now()
WHERE user_id = @user_id AND state = 'confirmed' AND automatic
  AND (lease_expires_at IS NULL OR lease_expires_at < @now::timestamptz)
  AND (sqlc.narg('rule_id')::uuid IS NULL OR rule_id = sqlc.narg('rule_id'))
RETURNING id;

-- name: ConfirmRequeued :exec
-- Confirms what was confirmed before a change of the rules and is still to run without a click.
UPDATE actions SET state = 'confirmed', updated_at = now()
WHERE user_id = @user_id AND id = ANY(@ids::uuid[]) AND state = 'proposed' AND automatic;

-- name: DropAutomatic :exec
-- The waiting actions of a rule become proposals like any other.
UPDATE actions SET automatic = false, updated_at = now()
WHERE user_id = @user_id AND rule_id = @rule_id AND state = 'proposed' AND automatic;

-- name: DropAutomaticAction :exec
UPDATE actions SET state = 'proposed', automatic = false, lease_expires_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'confirmed' AND automatic;

-- name: RequestUndo :execrows
-- Only what a rule did by itself, as long as it is the latest action of the mail. A moved mail that
-- is back in the inbox has nothing to undo.
UPDATE actions AS a SET undo_state = 'requested', undo_requested_at = @now::timestamptz, undo_finished_at = NULL,
       undo_lease_expires_at = NULL, undo_attempts = 0, undo_error_code = NULL, updated_at = now()
FROM messages m
WHERE a.user_id = @user_id AND a.id = @id AND m.id = a.message_id AND m.user_id = a.user_id
  AND a.automatic AND a.state = 'done' AND (a.undo_state IS NULL OR a.undo_state = 'failed')
  AND (a.kind = 'mark_read' OR NOT m.in_inbox)
  AND NOT EXISTS (SELECT 1 FROM actions n WHERE n.user_id = a.user_id AND n.message_id = a.message_id
                  AND (n.created_at, n.id) > (a.created_at, a.id));

-- name: ClaimUndo :many
SELECT id::uuid AS id, user_id::uuid AS user_id, mailbox_id::uuid AS mailbox_id
FROM mail_manager_claim_undo(@now::timestamptz, @lease_until::timestamptz);

-- name: ListUndo :many
SELECT a.id, a.message_id, a.kind, a.also_mark_read, a.moved_to, a.was_unread, a.undo_attempts, m.message_id_hash
FROM actions a JOIN messages m ON m.id = a.message_id AND m.user_id = a.user_id
WHERE a.user_id = @user_id AND a.id = ANY(@ids::uuid[]) AND a.undo_state = 'requested'
ORDER BY a.id LIMIT 500;

-- name: FinishUndo :exec
UPDATE actions SET undo_state = @state::text, undo_error_code = sqlc.narg('error_code'), undo_finished_at = @now::timestamptz,
       undo_lease_expires_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = ANY(@ids::uuid[]) AND undo_state = 'requested';

-- name: LeaseUndo :exec
-- Keeps the lease while the work goes on, or lets the undo wait until then.
UPDATE actions SET undo_lease_expires_at = @until::timestamptz, undo_attempts = coalesce(sqlc.narg('attempts')::integer, undo_attempts),
       updated_at = now()
WHERE user_id = @user_id AND id = ANY(@ids::uuid[]) AND undo_state = 'requested';
