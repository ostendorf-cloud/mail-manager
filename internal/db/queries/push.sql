-- SPDX-License-Identifier: Elastic-2.0

-- name: ListPushSubscriptions :many
-- The browsers of a person, at most 10.
SELECT id, user_id, endpoint, p256dh, auth, label, created_at, updated_at
FROM push_subscriptions WHERE user_id = @user_id ORDER BY created_at, id LIMIT 10;

-- name: CountOtherPushSubscriptions :one
-- The browsers besides the one with the endpoint, which a new subscription would replace.
SELECT count(*) FROM push_subscriptions WHERE user_id = @user_id AND endpoint <> @endpoint;

-- name: UpsertPushSubscription :one
INSERT INTO push_subscriptions (id, user_id, endpoint, p256dh, auth, label)
VALUES (@id, @user_id, @endpoint, @p256dh, @auth, @label)
ON CONFLICT (user_id, endpoint) DO UPDATE SET p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth,
    label = EXCLUDED.label, updated_at = now()
RETURNING id, user_id, endpoint, p256dh, auth, label, created_at, updated_at;

-- name: DeletePushSubscription :execrows
DELETE FROM push_subscriptions WHERE user_id = @user_id AND id = @id;
