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
