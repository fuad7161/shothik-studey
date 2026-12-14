#!/usr/bin/env bash
# Back up the shothik. database to backups/ (and optionally to Backblaze B2).
#
#   make backup                                                  # the database in .env
#   BACKUP_DATABASE_URL='postgresql://...supabase...' scripts/backup.sh
#
# - Also writes <name>-questions.csv: all questions in the import format
#   (see `make export` and `make recover`).
# - Dumps only the "public" schema (all of shothik.'s data), in pg_dump's
#   compressed custom format. Restore with scripts/restore.sh.
# - Runs pg_dump inside Docker (postgres:17), so no local install is needed
#   and the version is new enough for Supabase.
# - Keeps the newest KEEP (default 10) backups, locally and in B2, and deletes
#   older ones (scripts/prune-backups.sh). This runs only after the new backup
#   was made, checked and uploaded; if anything fails first, nothing is deleted.
# - If B2_REMOTE is set (an rclone remote, e.g. "b2:shothik-backups"), the
#   file is also copied there. See docs/deploy.md.
set -euo pipefail
cd "$(dirname "$0")/.."

URL="${BACKUP_DATABASE_URL:-${DATABASE_URL:?set DATABASE_URL (make backup loads it from .env) or BACKUP_DATABASE_URL}}"
KEEP="${KEEP:-10}"
mkdir -p backups
FILE="backups/shothik-$(date +%Y%m%d-%H%M%S).dump"

echo "→ dumping public schema …"
docker run --rm --network host -e PGCONNECT_TIMEOUT=20 postgres:17-alpine \
  pg_dump "$URL" --schema=public --format=custom --no-owner --no-privileges --compress=9 > "$FILE.part"
mv "$FILE.part" "$FILE"

# sanity check: the dump must contain the questions table
if ! docker run --rm -i postgres:17-alpine pg_restore --list < "$FILE" | grep -q "TABLE public questions"; then
  echo "✗ backup looks incomplete: $FILE" >&2
  exit 1
fi
echo "✓ $FILE ($(du -h "$FILE" | cut -f1))"

# A second, plain copy of just the questions, in the import format: readable in
# any spreadsheet and loadable with `make import`, no Postgres tools needed.
CSV="${FILE%.dump}-questions.csv"
DATABASE_URL="$URL" go run ./cmd/web export -o "$CSV"

if [[ -n "${B2_REMOTE:-}" ]]; then
  echo "→ copying to $B2_REMOTE …"
  rclone copy "$FILE" "$B2_REMOTE"
  rclone copy "$CSV" "$B2_REMOTE"
  echo "✓ uploaded to $B2_REMOTE"
fi

# keep the newest KEEP (default 10) backups here and in B2; delete older ones
KEEP="$KEEP" scripts/prune-backups.sh
