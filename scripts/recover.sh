#!/usr/bin/env bash
# Get the questions out of a backup file, as an importable CSV.
#
#   scripts/recover.sh backups/shothik-20261214-232359.dump
#   → backups/shothik-20261214-232359-recovered.csv
#
# It starts a throwaway Postgres in Docker, loads the dump into it, exports
# every question in the import format (content/QUESTION_FORMAT.md, with
# explanations) and deletes the throwaway database again. The live database
# is never touched. Load the result with: make import FILE=<the csv>
set -euo pipefail
cd "$(dirname "$0")/.."

FILE="${1:?usage: scripts/recover.sh backups/shothik-YYYYMMDD-HHMMSS.dump}"
[[ -f "$FILE" ]] || { echo "no such file: $FILE" >&2; exit 1; }
OUT="${OUT:-${FILE%.dump}-recovered.csv}"
NAME="shothik-recover-$$"
PORT="${PORT:-55433}"

cleanup() { docker rm -f "$NAME" >/dev/null 2>&1 || true; }
trap cleanup EXIT

echo "→ starting a temporary database …"
docker run -d --name "$NAME" -e POSTGRES_PASSWORD=recover -p "127.0.0.1:$PORT:5432" postgres:17-alpine >/dev/null
for _ in $(seq 60); do docker exec "$NAME" pg_isready -U postgres >/dev/null 2>&1 && break; sleep 1; done
sleep 1
TMP_URL="postgres://postgres:recover@127.0.0.1:$PORT/postgres?sslmode=disable"

echo "→ loading $FILE …"
YES=1 RESTORE_DATABASE_URL="$TMP_URL" scripts/restore.sh "$FILE"

echo "→ exporting questions …"
DATABASE_URL="$TMP_URL" go run ./cmd/web export -o "$OUT"
echo "✓ done. Check it with:  make import-check FILE=$OUT"
