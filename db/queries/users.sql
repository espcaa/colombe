-- name: UpsertUser :one
INSERT INTO users (id, domain_id, email, encrypted_imap_password)
VALUES (?, ?, ?, ?)
ON CONFLICT (email) DO UPDATE SET
    domain_id = excluded.domain_id,
    encrypted_imap_password = excluded.encrypted_imap_password
RETURNING id;

-- name: GetUserWithDomain :one
SELECT u.email, u.display_name, u.encrypted_imap_password, d.imap_host, d.imap_port, d.imap_encryption, d.smtp_host, d.smtp_port, d.smtp_encryption, d.allow_insecure_tls
FROM users u
JOIN domains d ON u.domain_id = d.id
WHERE u.id = ?;

-- name: GetSettings :one
SELECT display_name, accent_hue, theme
FROM users
WHERE id = ?;

-- name: UpdateSettings :exec
UPDATE users
SET display_name = ?, accent_hue = ?, theme = ?
WHERE id = ?;
