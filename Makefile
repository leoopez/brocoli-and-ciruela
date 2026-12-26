DB_PORT ?= 5432
DATABASE_URL ?= postgres://postgres:pw@localhost:$(DB_PORT)/postgres?sslmode=disable

COMPOSE  := docker compose
MIGRATE  := $(COMPOSE) run --rm migrate
PSQL     := $(COMPOSE) exec -T db psql -U postgres -v ON_ERROR_STOP=1

.PHONY: db-up db-down db-reset staff migrate rollback seed run api-up api-down api-logs test test-db fmt vet build web-install web-dev web-test agent-install agent-serve agent-up agent-down agent-logs agent-setup agent-check agent-test agent-eval

db-up:        ## Start Postgres + PostGIS
	$(COMPOSE) up -d --wait db

db-down:      ## Stop Postgres and delete its data
	$(COMPOSE) down -v

migrate:      ## Apply pending migrations
	$(MIGRATE) up

rollback:     ## Undo the latest migration
	$(MIGRATE) rollback

seed:         ## Load development sample data
	$(PSQL) < db/seed.sql

db-reset: db-down db-up migrate seed  ## Fresh database with sample data

staff:        ## Make an account platform staff, who verify associations: make staff EMAIL=you@example.com
	@test -n "$(EMAIL)" || { echo "usage: make staff EMAIL=you@example.com"; exit 1; }
	@echo "UPDATE users SET role = 'staff' WHERE email = :'email' RETURNING email, role;" \
	  | $(PSQL) -v email='$(EMAIL)'

DEMO_USERS ?= 100

run:          ## Run the API locally against the Compose database, with DEMO_USERS demo owners
	DATABASE_URL='$(DATABASE_URL)' DEMO_USERS=$(DEMO_USERS) go run ./cmd/api

api-up:       ## Build and start the API in Docker on :8080, with demo owners (rebuilds on code changes)
	$(COMPOSE) --profile app up -d --build --wait api

api-down:     ## Stop and remove the API container; the database keeps running
	$(COMPOSE) --profile app rm -sf api

api-logs:     ## Follow the API container's logs
	$(COMPOSE) --profile app logs -f api

test:         ## Unit tests (DB tests are skipped)
	go test ./...

test-db: db-reset  ## All tests, against a fresh seeded database
	TEST_DATABASE_URL='$(DATABASE_URL)' go test -count=1 ./...

fmt:
	gofmt -l -w .

vet:
	go vet ./...

build:
	CGO_ENABLED=0 go build -o bin/api ./cmd/api

web-install:  ## Install frontend dependencies
	cd web && npm ci

web-dev:      ## Frontend dev server on :5173, logged in as dev@example.com (needs the API running)
	cd web && npm run dev

web-test:     ## Frontend typecheck, lint and tests
	cd web && npm run typecheck && npm run lint && npm test

agent-install: ## Create agent/.venv with Python and the agent's dependencies
	cd agent && uv sync

agent-serve:  ## Run the assistant in this terminal on :8090 instead of Docker (needs the API)
	cd agent && uv run uvicorn --factory donation_agent.server:create_app --port 8090 --no-access-log

agent-up:     ## Build and start the assistant in Docker on :8090, with the API (needs a key in agent/.env)
	$(COMPOSE) --profile app up -d --build --wait agent

agent-down:   ## Stop and remove the assistant container; the API keeps running
	$(COMPOSE) --profile app rm -sf agent

agent-logs:   ## Follow the assistant container's logs
	$(COMPOSE) --profile app logs -f agent

agent-setup:  ## Create the agent's development account (needs the API running)
	cd agent && uv run donation-agent setup

agent-check:  ## Check the API, the development account and model access (one tiny model call)
	cd agent && uv run donation-agent check

agent-test:   ## Agent lint and tests; no API or model needed
	cd agent && uv run ruff check . && uv run ruff format --check . && uv run pytest -rs

agent-eval:   ## Score item extraction on the example messages (one model call per example)
	cd agent && uv run donation-agent eval
