-- +goose Up
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE laws (
  id          serial PRIMARY KEY,
  slug        text NOT NULL UNIQUE,          -- 'cdc'
  title       text NOT NULL,                 -- 'Código de Defesa do Consumidor'
  short_name  text NOT NULL,                 -- 'CDC' (used in citations)
  url         text NOT NULL,
  fetched_at  timestamptz
);

CREATE TABLE chunks (
  id           bigserial PRIMARY KEY,
  law_id       int  NOT NULL REFERENCES laws(id) ON DELETE CASCADE,
  article      text NOT NULL,                -- 'Art. 49'
  ordinal      int  NOT NULL,                -- position within the law (for neighbor lookup)
  part         int  NOT NULL DEFAULT 0,      -- >0 when a long article was split
  path         text NOT NULL,                -- 'Título I > Capítulo VI > Seção II'
  content      text NOT NULL,                -- clean article text shown to users
  notes        text,                         -- '(Redação dada pela Lei ...)' annotations
  embed_text   text NOT NULL,                -- what was actually embedded (with context prefix)
  content_hash text NOT NULL,                -- sha256(embed_text + model + dims)
  embedding    vector(1024) NOT NULL,
  tsv          tsvector GENERATED ALWAYS AS (to_tsvector('portuguese', content)) STORED,
  UNIQUE (law_id, article, part)
);

CREATE INDEX chunks_embedding_hnsw ON chunks USING hnsw (embedding vector_cosine_ops);
CREATE INDEX chunks_tsv_gin        ON chunks USING gin (tsv);
CREATE INDEX chunks_law_ordinal    ON chunks (law_id, ordinal);

-- +goose Down
DROP TABLE chunks;
DROP TABLE laws;
