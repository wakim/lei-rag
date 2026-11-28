# Backend tasks. Run from backend/.
#
ENV_VARS := DATABASE_URL OPENCODE_API_KEY OPENCODE_BASE_URL \
  EMBED_MODEL EMBED_DIMS EMBED_QUERY_INSTRUCTION CHAT_MODEL CONDENSE_MODEL \
  HISTORY_TURNS TOP_K MIN_SCORE RETRIEVE_CANDIDATES RRF_K \
  API_ADDR CORS_ALLOWED_ORIGINS LAWS_FILE LOG_LEVEL

# Protect non-empty process-environment values before parsing .env. The
# override directive prevents included assignments from replacing them,
# matching config.Load's environment-first behavior. $(value ...) keeps the raw
# value from being expanded; $$ passes that function call through eval.
$(foreach v,$(ENV_VARS),$(if $(and $(filter environment,$(origin $(v))),$(strip $(value $(v)))),$(eval override $(v) := $$(value $(v)))))

-include ../.env

# Fallback matching .env.example, used only when neither the environment nor
# ../.env defines DATABASE_URL.
DATABASE_URL ?= postgres://rag:rag@localhost:5432/rag?sslmode=disable

export $(ENV_VARS)

# Extra flags for the Go commands, e.g. make ingest ARGS="--law cdc --dry-run".
ARGS ?=

.PHONY: db-up db-down migrate sqlc ingest api eval test test-integration check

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

test:
	go test ./...

test-integration:
	go test -tags integration ./...

check:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		printf 'gofmt needed on:\n%s\n' "$$unformatted" >&2; exit 1; \
	fi
	go vet ./...
	go test ./...
	go build ./...
