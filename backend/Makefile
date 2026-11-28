# Backend tasks. Run from backend/.
#
# ../.env is loaded when present and its values are exported so the Go programs
# and the Go tools (goose) see the same configuration.

-include ../.env

# Fallback matching .env.example, used only when neither the environment nor
# ../.env defines DATABASE_URL.
DATABASE_URL ?= postgres://rag:rag@localhost:5432/rag?sslmode=disable

export DATABASE_URL OPENCODE_API_KEY OPENCODE_BASE_URL \
  EMBED_MODEL EMBED_DIMS CHAT_MODEL CONDENSE_MODEL \
  HISTORY_TURNS TOP_K MIN_SCORE API_ADDR CORS_ALLOWED_ORIGINS

# Extra flags for the Go commands, e.g. make ingest ARGS="--law cdc --dry-run".
ARGS ?=

.PHONY: db-up db-down migrate sqlc ingest api eval check

db-up:
	podman compose -f ../compose.yaml up -d --wait postgres

# Plain "down" removes containers and networks but keeps the named pgdata volume.
db-down:
	podman compose -f ../compose.yaml down

migrate:
	go tool goose -dir migrations postgres "$$DATABASE_URL" up

sqlc:
	go tool sqlc generate

ingest:
	go run ./cmd/ingest $(ARGS)

api:
	go run ./cmd/api $(ARGS)

eval:
	go run ./cmd/eval $(ARGS)

check:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		printf 'gofmt needed on:\n%s\n' "$$unformatted" >&2; exit 1; \
	fi
	go vet ./...
	go build ./...
