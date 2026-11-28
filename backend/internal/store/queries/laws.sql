-- Insert or update a law by its stable Planalto slug. fetched_at is set to the
-- time of the upsert so the ingest report can show when the law was fetched.
-- name: UpsertLaw :one
INSERT INTO laws (slug, title, short_name, url, fetched_at)
VALUES ($1, $2, $3, $4, now())
ON CONFLICT (slug) DO UPDATE SET
  title      = EXCLUDED.title,
  short_name = EXCLUDED.short_name,
  url        = EXCLUDED.url,
  fetched_at = EXCLUDED.fetched_at
RETURNING id;

-- Find an already indexed law before embedding, so the read of existing chunk
-- hashes does not have to wait for (or share) the write transaction.
-- name: GetLawIDBySlug :one
SELECT id FROM laws WHERE slug = $1;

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
