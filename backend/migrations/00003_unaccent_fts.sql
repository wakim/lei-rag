-- Accent-insensitive full-text search (PLAN §5, task 9.3).
-- pt_unaccent strips accents before the Portuguese stemmer, so "previo" and
-- "prévio" produce the same lexeme. Only the generated tsv column and its GIN
-- index change; embeddings and content hashes are untouched.

-- +goose Up
CREATE EXTENSION IF NOT EXISTS unaccent;

CREATE TEXT SEARCH CONFIGURATION pt_unaccent (COPY = portuguese);
ALTER TEXT SEARCH CONFIGURATION pt_unaccent
  ALTER MAPPING FOR hword, hword_part, word WITH unaccent, portuguese_stem;

DROP INDEX chunks_tsv_gin;
ALTER TABLE chunks DROP COLUMN tsv;
ALTER TABLE chunks
  ADD COLUMN tsv tsvector GENERATED ALWAYS AS (to_tsvector('pt_unaccent'::regconfig, content)) STORED;
CREATE INDEX chunks_tsv_gin ON chunks USING gin (tsv);

-- +goose Down
DROP INDEX chunks_tsv_gin;
ALTER TABLE chunks DROP COLUMN tsv;
ALTER TABLE chunks
  ADD COLUMN tsv tsvector GENERATED ALWAYS AS (to_tsvector('portuguese', content)) STORED;
CREATE INDEX chunks_tsv_gin ON chunks USING gin (tsv);
DROP TEXT SEARCH CONFIGURATION pt_unaccent;
DROP EXTENSION IF EXISTS unaccent;
