DB_PORT ?= 5432
DATABASE_URL ?= postgres://postgres:pw@localhost:$(DB_PORT)/postgres?sslmode=disable

COMPOSE  := docker compose
MIGRATE  := $(COMPOSE) run --rm migrate
PSQL     := $(COMPOSE) exec -T db psql -U postgres -v ON_ERROR_STOP=1

.PHONY: db-up db-down db-reset migrate rollback seed run test test-db fmt vet build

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

run:          ## Run the API locally against the Compose database
	DATABASE_URL='$(DATABASE_URL)' go run ./cmd/api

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
