#!/usr/bin/env bash
# Back up the shothik. database to backups/ (and optionally to Backblaze B2).
#
#   make backup                                                  # the database in .env
#   BACKUP_DATABASE_URL='postgresql://...supabase...' scripts/backup.sh
#
# - Dumps only the "public" schema (all of shothik.'s data), in pg_dump's
#   compressed custom format. Restore with scripts/restore.sh.
# - Runs pg_dump inside Docker (postgres:17), so no local install is needed
#   and the version is new enough for Supabase.
# - Never deletes anything. When there are more than KEEP (default 30) local
#   backups it prints the old ones so you can remove them yourself.
# - If B2_REMOTE is set (an rclone remote, e.g. "b2:shothik-backups"), the
#   file is also copied there. See docs/deploy.md.
set -euo pipefail
cd "$(dirname "$0")/.."

URL="${BACKUP_DATABASE_URL:-${DATABASE_URL:?set DATABASE_URL (make backup loads it from .env) or BACKUP_DATABASE_URL}}"
KEEP="${KEEP:-30}"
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

if [[ -n "${B2_REMOTE:-}" ]]; then
  echo "→ copying to $B2_REMOTE …"
  rclone copy "$FILE" "$B2_REMOTE"
  echo "✓ uploaded to $B2_REMOTE"
fi

OLD="$(ls -1t backups/shothik-*.dump | tail -n +"$((KEEP + 1))")"
if [[ -n "$OLD" ]]; then
  echo "ℹ more than $KEEP local backups. Older ones you may delete:"
  echo "$OLD" | sed 's/^/    /'
fi
