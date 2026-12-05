.PHONY: demo run worker build test vet fmt db-up db-down migrate

# Frontend prototype served by the Go binary → http://localhost:8080
demo run:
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
	gofmt -w cmd internal web

db-up:
	docker compose up -d

db-down:
	docker compose down

# needs: go install github.com/pressly/goose/v3/cmd/goose@latest
migrate:
	goose -dir db/migrations postgres "$${DATABASE_URL:-postgres://mcq:mcq@localhost:5432/mcq?sslmode=disable}" up
