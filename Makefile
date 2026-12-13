.PHONY: dev run worker build test vet fmt db-up db-down migrate admin import import-check docker-build docker-run backup restore

# Start Postgres, then the server → http://localhost:8080/admin  (demo: /demo/)
dev: db-up run

run:
	go run ./cmd/web

worker:
	go run ./cmd/worker

build:
	CGO_ENABLED=0 go build -o bin/web ./cmd/web
	CGO_ENABLED=0 go build -o bin/worker ./cmd/worker

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal web db

db-up:
	docker compose up -d postgres

db-down:
	docker compose down

# Migrations also run automatically when the server starts.
migrate:
	go run ./cmd/web migrate

# make admin EMAIL=you@example.com NAME="Your Name"   (asks for a password)
admin:
	go run ./cmd/web create-admin -email "$(EMAIL)" -name "$(NAME)"

# make import FILE=content/bcs_44th.csv       import a CSV/JSON from the terminal
import:
	go run ./cmd/web import "$(FILE)"

# make import-check FILE=content/bcs_44th.csv  only validate, save nothing
import-check:
	go run ./cmd/web import -dry-run "$(FILE)"

# ── deploy & backups (see docs/deploy.md) ───────────────────────────────
docker-build:
	docker build -t shothik:latest .

# run the production image against your local Postgres → http://localhost:8080
docker-run:
	docker run --rm --network host -e DATABASE_URL="$${DATABASE_URL:-postgres://mcq:mcq@localhost:5432/mcq?sslmode=disable}" -e PORT=8080 shothik:latest

# make backup BACKUP_DATABASE_URL='postgresql://...'   (defaults to the local db)
backup:
	scripts/backup.sh

# make restore FILE=backups/shothik-....dump [RESTORE_DATABASE_URL=...]
restore:
	scripts/restore.sh "$(FILE)"
