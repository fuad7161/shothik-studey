.PHONY: run build test vet fmt migrate admin import import-check export questions questions-status import-questions check-pdfs import-written docker-build docker-run backup restore recover check-env

# Every command that touches the database loads .env first (copy .env.example).
# DATABASE_URL there is your Supabase database: the same one the live site uses.
ENV = set -a; . ./.env; set +a;

check-env:
	@[ -f .env ] || { echo "✗ no .env: cp .env.example .env and fill in DATABASE_URL"; exit 1; }
	@$(ENV) [ -n "$$DATABASE_URL" ] || { echo "✗ DATABASE_URL is empty in .env"; exit 1; }

# student site → http://localhost:8080   admin → /admin
run: check-env
	$(ENV) go run ./cmd/web

build:
	CGO_ENABLED=0 go build -o bin/web ./cmd/web

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal web db

# Migrations also run automatically when the server starts (on Render too).
migrate: check-env
	$(ENV) go run ./cmd/web migrate

# make admin EMAIL=you@example.com NAME="Your Name"   (asks for a password)
admin: check-env
	$(ENV) go run ./cmd/web create-admin -email "$(EMAIL)" -name "$(NAME)"

# make import FILE=content/bcs_44th.csv       import a CSV/JSON from the terminal
import: check-env
	$(ENV) go run ./cmd/web import "$(FILE)"

# make import-check FILE=content/bcs_44th.csv  only validate, save nothing
import-check: check-env
	$(ENV) go run ./cmd/web import -dry-run "$(FILE)"

# make import-written FILE=content/written.csv   written-exam questions (content/WRITTEN_FORMAT.md)
import-written: check-env
	$(ENV) go run ./cmd/web import-written "$(FILE)"

# make export [FILE=questions.csv]   all questions from the database in .env, in the import format
export: check-env
	$(ENV) go run ./cmd/web export -o "$(or $(FILE),backups/questions-$$(date +%Y%m%d-%H%M%S).csv)"

# ── past-paper questions (content/questions/SOURCES.md) ─────────────────
# make questions                 scripts/sources/*.py → content/questions/pending/*.csv (skips imported ones)
questions:
	python3 scripts/questions.py build $(NAME)

# make questions-status          what is waiting, what is imported
questions-status:
	@python3 scripts/questions.py status

# make check-pdfs [FILES="a.pdf b.pdf"]   before scanning: which new PDFs (content/sources/*.pdf) are already done?
check-pdfs:
	@python3 scripts/questions.py check $(FILES)

# make import-questions [NAME=x] check → confirm → backup → import → move to imported/ → mark SOURCES.md
import-questions: check-env
	$(ENV) python3 scripts/questions.py import $(NAME)

# ── deploy & backups (see docs/deploy.md) ───────────────────────────────
# builds the same image Render builds
docker-build:
	docker build -t shothik:latest .

# runs that image against the database in .env → http://localhost:8080
docker-run: check-env
	$(ENV) docker run --rm --network host -e DATABASE_URL -e PORT=8080 shothik:latest

# make backup   (backs up the database in .env; override with BACKUP_DATABASE_URL=...)
backup: check-env
	$(ENV) scripts/backup.sh

# make restore FILE=backups/shothik-....dump RESTORE_DATABASE_URL='postgresql://...'
restore:
	scripts/restore.sh "$(FILE)"

# make recover FILE=backups/shothik-....dump   questions from a backup → importable CSV (live DB untouched)
recover:
	scripts/recover.sh "$(FILE)"
