-- Insert or update a law by its stable Planalto slug before reading its chunk
-- hashes. fetched_at is written in the same transaction as the chunk changes.
-- name: UpsertLaw :one
INSERT INTO laws (slug, title, short_name, url)
VALUES ($1, $2, $3, $4)
ON CONFLICT (slug) DO UPDATE SET
  title      = EXCLUDED.title,
  short_name = EXCLUDED.short_name,
  url        = EXCLUDED.url
RETURNING id;

-- Find an already indexed law before embedding, so the read of existing chunk
-- hashes does not have to wait for (or share) the write transaction.
-- name: GetLawIDBySlug :one
SELECT id FROM laws WHERE slug = $1;

-- Mark a successful law sync inside the same transaction as its chunk writes.
-- name: UpdateLawFetchedAt :exec
UPDATE laws
SET fetched_at = now()
WHERE id = $1;

-- Laws and aliases loaded at API startup for article lookup.
-- name: ListLaws :many
SELECT id, slug, short_name, aliases
FROM laws
ORDER BY id;

-- Count indexed chunks for each law, including laws with no chunks yet.
-- name: CountChunksByLaw :many
SELECT
  l.slug,
  l.short_name,
  l.title,
  COUNT(c.id)::bigint AS chunk_count
FROM laws AS l
LEFT JOIN chunks AS c ON c.law_id = l.id
GROUP BY l.id, l.slug, l.short_name, l.title
ORDER BY l.slug;
