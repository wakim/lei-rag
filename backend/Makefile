# Backend tasks. Run from backend/.
#
ENV_VARS := DATABASE_URL OPENCODE_API_KEY OPENCODE_BASE_URL \
  EMBED_MODEL EMBED_DIMS EMBED_QUERY_INSTRUCTION CHAT_MODEL CONDENSE_MODEL \
  HISTORY_TURNS TOP_K MIN_SCORE RETRIEVE_CANDIDATES RRF_K \
  API_ADDR CORS_ALLOWED_ORIGINS LAWS_FILE LOG_LEVEL \
  RATE_LIMIT_PER_MINUTE RATE_LIMIT_BURST TRUSTED_PROXIES \
  NEIGHBOR_RADIUS NEIGHBOR_ANCHORS NEIGHBOR_MAX \
  RERANK_CANDIDATES RERANK_TIMEOUT_SECONDS \
  HISTORY_SUMMARY_MAX_CHARS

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

# Extra flags for ingest and eval, e.g. make ingest ARGS="--law cdc --dry-run".
ARGS ?=

.PHONY: db-up db-down migrate sqlc ingest api eval check images app-up app-down

# Only PostgreSQL: the host-mode flow runs the API with `go run ./cmd/api`.
db-up:
	podman compose -f ../compose.yaml up -d --wait postgres

# Plain "down" removes containers and networks but keeps the named pgdata volume.
db-down:
	podman compose -f ../compose.yaml down

# Container images for the API and frontend (task 9.12). podman build honors
# .containerignore. The frontend bundles VITE_API_URL at build time.
images:
	podman build -t localhost/lei-rag-api:local -f Containerfile --target api .
	podman build -t localhost/lei-rag-migrate:local -f Containerfile --target migrate .
	podman build -t localhost/lei-rag-frontend:local -f ../frontend/Containerfile \
		--build-arg VITE_API_URL=http://localhost:8080 ../frontend

# Start/stop only the application containers. Plain `docker compose up` / `podman
# compose up` starts PostgreSQL too, and both build missing images automatically.
app-up:
	podman compose -f ../compose.yaml up -d --wait api frontend

app-down:
	podman compose -f ../compose.yaml rm -s -f api frontend migrate

migrate:
	go tool goose -dir migrations postgres "$$DATABASE_URL" up

sqlc:
	go tool sqlc generate

ingest:
	go run ./cmd/ingest $(ARGS)

api:
	go run ./cmd/api

eval:
	go run ./cmd/eval $(ARGS)

check:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		printf 'gofmt needed on:\n%s\n' "$$unformatted" >&2; exit 1; \
	fi
	go vet ./...
	go build ./...
