-- SPDX-License-Identifier: Elastic-2.0

-- name: InsertAction :execrows
-- One open action per message: a second one is not added.
INSERT INTO actions (id, user_id, message_id, kind, target_folder, proposed_by, state, decided_at, created_at)
VALUES (@id, @user_id, @message_id, @kind, @target_folder, @proposed_by, @state, @decided_at, @created_at)
ON CONFLICT (message_id) WHERE state IN ('proposed', 'confirmed') DO NOTHING;

-- name: DismissOpenProposal :exec
UPDATE actions SET state = 'dismissed', decided_at = @now, updated_at = now()
WHERE user_id = @user_id AND message_id = @message_id AND state = 'proposed';

-- name: GetAction :one
SELECT id, message_id, kind, target_folder, proposed_by, state, attempts, error_code
FROM actions WHERE user_id = @user_id AND id = @id;

-- name: ConfirmAction :execrows
UPDATE actions SET state = 'confirmed', decided_at = @now, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'proposed';

-- name: DismissAction :execrows
UPDATE actions SET state = 'dismissed', decided_at = @now, updated_at = now()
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
