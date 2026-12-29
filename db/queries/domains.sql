-- name: GetDomainByName :one
SELECT *
FROM domains
WHERE name = ?;
