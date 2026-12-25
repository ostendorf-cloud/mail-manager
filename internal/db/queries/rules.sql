-- SPDX-License-Identifier: Elastic-2.0

-- name: ListRules :many
-- In their order: the first that matches decides.
SELECT id, user_id, mailbox_id, position, sender, recipient, subject, list_id, github_owner, github_repository,
       github_reason, github_kind, category, action, target_folder, created_at, updated_at, notify, automatic, also_mark_read, held_at
FROM rules WHERE user_id = @user_id ORDER BY position, id LIMIT 200;

-- name: InsertRule :exec
INSERT INTO rules (id, user_id, mailbox_id, position, sender, recipient, subject, list_id, github_owner,
    github_repository, github_reason, github_kind, category, action, target_folder, notify, also_mark_read)
VALUES (@id, @user_id, @mailbox_id, @position, @sender, @recipient, @subject, @list_id, @github_owner,
    @github_repository, @github_reason, @github_kind, @category, @action, @target_folder, @notify, @also_mark_read);

-- name: UpdateRule :execrows
UPDATE rules SET mailbox_id = @mailbox_id, sender = @sender, recipient = @recipient, subject = @subject,
       list_id = @list_id, github_owner = @github_owner, github_repository = @github_repository,
       github_reason = @github_reason, github_kind = @github_kind, category = @category, action = @action,
       target_folder = @target_folder, notify = @notify, also_mark_read = @also_mark_read, automatic = false, held_at = NULL,
       updated_at = now()
WHERE user_id = @user_id AND id = @id;

-- name: DeleteRule :execrows
DELETE FROM rules WHERE user_id = @user_id AND id = @id;

-- name: NumberRules :exec
-- The positions become the places of the ids in the list.
UPDATE rules SET position = o.place::integer, updated_at = now()
FROM unnest(@ids::uuid[]) WITH ORDINALITY AS o(id, place)
WHERE rules.user_id = @user_id AND rules.id = o.id AND rules.position <> o.place::integer;

-- name: ListRefusedSuggestions :many
SELECT fingerprint FROM refused_suggestions WHERE user_id = @user_id ORDER BY created_at DESC, id DESC LIMIT 1000;

-- name: InsertRefusedSuggestion :exec
INSERT INTO refused_suggestions (id, user_id, mailbox_id, fingerprint)
VALUES (@id, @user_id, @mailbox_id, @fingerprint)
ON CONFLICT (user_id, fingerprint) DO NOTHING;

-- name: ListDecisions :many
-- The five latest decisions of each group of similar mail, when all five are equal. A group is a
-- mailbox with a list and the kind of GitHub, or with a sender.
WITH decided AS (
    SELECT DISTINCT ON (a.message_id) a.message_id, a.decided_at,
           CASE WHEN a.state = 'dismissed' THEN 'keep' ELSE a.kind END AS action,
           CASE WHEN a.state = 'dismissed' THEN '' ELSE coalesce(a.target_folder, '') END AS folder
    FROM actions a
    WHERE a.user_id = @user_id AND a.decided_at IS NOT NULL AND a.state IN ('confirmed', 'done', 'failed', 'dismissed')
    ORDER BY a.message_id, a.created_at DESC, a.id DESC
), ranked AS (
    SELECT m.id, m.mailbox_id, m.list_id, m.github_kind, m.sender_address,
           CASE WHEN m.list_id = '' THEN lower(m.sender_address) ELSE '' END AS sender_key,
           d.action, d.folder, d.decided_at,
           row_number() OVER w AS rank
    FROM decided d JOIN messages m ON m.id = d.message_id AND m.user_id = @user_id
    WHERE m.list_id <> '' OR m.sender_address <> ''
    WINDOW w AS (PARTITION BY m.mailbox_id, m.list_id, m.github_kind,
                 CASE WHEN m.list_id = '' THEN lower(m.sender_address) ELSE '' END
                 ORDER BY d.decided_at DESC, m.id DESC)
), equal AS (
    SELECT mailbox_id, list_id, github_kind, sender_key, max(decided_at) AS latest
    FROM ranked WHERE rank <= 5
    GROUP BY mailbox_id, list_id, github_kind, sender_key
    HAVING count(*) = 5 AND count(DISTINCT (action, folder)) = 1
    ORDER BY latest DESC, mailbox_id, list_id, github_kind, sender_key LIMIT 100
)
SELECT r.id, r.action::text AS action, r.folder::text AS folder, r.decided_at::timestamptz AS decided_at
FROM ranked r JOIN equal e USING (mailbox_id, list_id, github_kind, sender_key)
WHERE r.rank <= 5
ORDER BY e.latest DESC, r.mailbox_id, r.list_id, r.github_kind, r.sender_key, r.rank LIMIT 500;

-- name: SwitchRuleOn :exec
UPDATE rules SET automatic = true, held_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = @id AND NOT automatic;

-- name: SwitchRuleOff :exec
UPDATE rules SET automatic = false, held_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = @id;

-- name: HoldRule :exec
UPDATE rules SET held_at = @now::timestamptz, updated_at = now()
WHERE user_id = @user_id AND id = @id AND automatic AND held_at IS NULL;

-- name: ReleaseRule :execrows
UPDATE rules SET held_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = @id AND automatic AND held_at IS NOT NULL;

-- name: EndEmptyHolds :exec
-- A hold ends once no mail of its rule waits any more: there is nothing left to answer.
UPDATE rules SET held_at = NULL, updated_at = now()
WHERE rules.user_id = @user_id AND rules.held_at IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM actions a WHERE a.user_id = rules.user_id AND a.rule_id = rules.id
                  AND a.state = 'proposed' AND a.automatic);

-- name: ListRuleMessages :many
-- The mail a change of the rules can touch: in the inbox, new enough and not decided by the person.
SELECT m.id, m.mailbox_id, m.sender_address, m.recipients, m.subject, m.list_id, m.github_reason,
       m.github_kind, m.seen, m.state, m.category, m.rule_id,
       coalesce(a.kind, '') AS open_kind, a.target_folder AS open_folder, coalesce(a.proposed_by, '') AS open_by
FROM messages m
LEFT JOIN actions a ON a.user_id = m.user_id AND a.message_id = m.id AND a.state = 'proposed'
WHERE m.user_id = @user_id AND m.in_inbox AND m.received_at >= @since
  AND NOT EXISTS (SELECT 1 FROM actions d WHERE d.user_id = m.user_id AND d.message_id = m.id
                  AND d.state IN ('confirmed', 'done', 'failed', 'dismissed'))
ORDER BY m.received_at DESC, m.id DESC
LIMIT @max_rows;

-- name: ListPreviewMessages :many
-- Every mail of the inbox a preview counts.
SELECT id, mailbox_id, sender_name, sender_address, recipients, subject, received_at, list_id, github_reason, github_kind
FROM messages
WHERE messages.user_id = @user_id AND in_inbox AND received_at >= @since
  AND NOT EXISTS (SELECT 1 FROM actions d WHERE d.user_id = messages.user_id AND d.message_id = messages.id
                  AND d.state IN ('confirmed', 'done', 'failed', 'dismissed'))
ORDER BY received_at DESC, id DESC
LIMIT @max_rows;

-- name: ListDecidedMessages :many
-- Every mail stored since then, also what left the inbox or was decided.
SELECT id, mailbox_id, sender_name, sender_address, recipients, subject, received_at, list_id, github_reason, github_kind
FROM messages
WHERE messages.user_id = @user_id AND created_at >= @since
ORDER BY received_at DESC, id DESC
LIMIT @max_rows;

-- name: ListSuggestionMessages :many
SELECT id, mailbox_id, sender_address, sender_name, subject, list_id, github_reason, github_kind, recipients, category
FROM messages WHERE user_id = @user_id AND id = ANY(@ids::uuid[]) ORDER BY id LIMIT 500;

-- name: SetMessagesRule :exec
-- One outcome for each message. An empty category or a zero rule is null.
UPDATE messages SET state = o.state, category = NULLIF(o.category, ''),
       rule_id = NULLIF(o.rule_id, '00000000-0000-0000-0000-000000000000'::uuid), updated_at = now()
FROM (SELECT unnest(@ids::uuid[]) AS id, unnest(@states::text[]) AS state,
             unnest(@categories::text[]) AS category, unnest(@rule_ids::uuid[]) AS rule_id) AS o
WHERE messages.user_id = @user_id AND messages.id = o.id;

-- name: ObsoleteMessageProposals :exec
UPDATE actions SET state = 'obsolete', finished_at = @now, updated_at = now()
WHERE user_id = @user_id AND message_id = ANY(@message_ids::uuid[]) AND state = 'proposed';

-- name: InsertRuleProposals :exec
-- An empty folder is null. One open action per message: a second one is not added.
INSERT INTO actions (id, user_id, message_id, kind, target_folder, proposed_by, state, created_at, rule_id, also_mark_read)
SELECT o.id, @user_id, o.message_id, o.kind, NULLIF(o.folder, ''), 'rule', 'proposed', @created_at, o.rule_id, o.also_mark_read
FROM (SELECT unnest(@ids::uuid[]) AS id, unnest(@message_ids::uuid[]) AS message_id,
             unnest(@kinds::text[]) AS kind, unnest(@folders::text[]) AS folder,
             unnest(@rule_ids::uuid[]) AS rule_id, unnest(@also_mark_reads::boolean[]) AS also_mark_read) AS o
ON CONFLICT (message_id) WHERE state IN ('proposed', 'confirmed') DO NOTHING;
