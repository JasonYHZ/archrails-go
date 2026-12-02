-- name: CreateNote :one
INSERT INTO notes (id, slug, title, body, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, slug, title, body, status, created_at, updated_at;

-- name: FindNoteByID :one
SELECT id, slug, title, body, status, created_at, updated_at
FROM notes
WHERE id = $1;

-- name: ListNotes :many
SELECT id, slug, title, body, status, created_at, updated_at
FROM notes
ORDER BY created_at DESC, id DESC
LIMIT $1 OFFSET $2;

-- name: ArchiveActiveNote :one
UPDATE notes
SET status = 'ARCHIVED', updated_at = $2
WHERE id = $1 AND status = 'ACTIVE'
RETURNING id, slug, title, body, status, created_at, updated_at;
