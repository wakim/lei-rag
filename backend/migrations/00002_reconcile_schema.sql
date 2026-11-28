-- +goose Up
ALTER TABLE laws
  ADD COLUMN aliases text[] NOT NULL DEFAULT '{}';

ALTER TABLE chunks
  ADD COLUMN source_url text;

-- Existing chunks were ingested from the law URL recorded in laws.url.
UPDATE chunks AS c
SET source_url = l.url
FROM laws AS l
WHERE c.law_id = l.id
  AND c.source_url IS NULL;

ALTER TABLE chunks
  ALTER COLUMN source_url SET NOT NULL;

-- +goose Down
ALTER TABLE chunks DROP COLUMN source_url;
ALTER TABLE laws DROP COLUMN aliases;
