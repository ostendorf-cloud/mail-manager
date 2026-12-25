-- SPDX-License-Identifier: Elastic-2.0

-- name: InsertUser :one
-- A second sign-in of the same person at the same time waits for the first and changes nothing.
INSERT INTO users (id, issuer, subject, email, name, locale)
VALUES (@id, @issuer, @subject, @email, @name, @locale)
ON CONFLICT (issuer, subject) DO NOTHING
RETURNING id;

-- name: UpdateUser :one
UPDATE users SET email = @email, name = @name, updated_at = now()
WHERE issuer = @issuer AND subject = @subject
RETURNING id;

-- name: GetUser :one
SELECT id, email, name, locale, time_zone FROM users WHERE id = @id;

-- name: UpdateUserSettings :execrows
UPDATE users SET locale = @locale, time_zone = @time_zone, updated_at = now() WHERE id = @id;

-- name: DeleteUser :exec
DELETE FROM users WHERE id = @id;

-- name: InsertSession :exec
INSERT INTO web_sessions (id, token_hash, user_id, expires_at) VALUES (@id, @token_hash, @user_id, @expires_at);

-- name: GetSession :one
SELECT s.id, s.expires_at, u.id AS user_id, u.email, u.name FROM web_sessions s
JOIN users u ON u.id = s.user_id
WHERE s.token_hash = @token_hash;

-- name: DeleteSession :exec
DELETE FROM web_sessions WHERE id = @id;

-- name: DeleteExpiredSessions :exec
DELETE FROM web_sessions WHERE expires_at < @now;

-- name: InsertLoginAttempt :exec
INSERT INTO login_attempts (id, state_hash, nonce_hash, cookie_hash, locale, expires_at)
VALUES (@id, @state_hash, @nonce_hash, @cookie_hash, @locale, @expires_at);

-- name: TakeLoginAttempt :one
DELETE FROM login_attempts WHERE state_hash = @state_hash
RETURNING nonce_hash, cookie_hash, locale, expires_at;

-- name: DeleteExpiredLoginAttempts :exec
DELETE FROM login_attempts WHERE expires_at < @now;

-- name: Notify :exec
SELECT pg_notify(@channel::text, @payload::text);

-- name: LockUser :exec
-- Makes the requests of one person that count and add take turns.
SELECT id FROM users WHERE id = @id FOR UPDATE;
