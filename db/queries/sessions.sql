-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, ip_address, user_agent, expires_at)
VALUES (?, ?, ?, ?, ?);

-- name: GetSessionByTokenHash :one
SELECT *
FROM sessions
WHERE token_hash = ?;

-- name: DeleteSessionByTokenHash :exec
DELETE FROM sessions
WHERE token_hash = ?;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions
WHERE expires_at < CURRENT_TIMESTAMP;
