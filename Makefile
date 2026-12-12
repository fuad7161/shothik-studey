.PHONY: dev run worker build test vet fmt db-up db-down migrate admin import import-check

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
