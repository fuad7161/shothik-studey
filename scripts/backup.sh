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
# - Never hangs: TCP keepalives notice a dropped connection within about a
#   minute, and every step has a time limit. A failed dump is retried
#   (ATTEMPTS, default 3). Half-written files are always deleted, so
#   backups/ only ever holds complete, checked backups.
# - Keeps the newest KEEP (default 10) backups, locally and in B2, and deletes
#   older ones (scripts/prune-backups.sh). This runs only after the new backup
#   was made, checked and uploaded; if anything fails first, nothing is deleted.
# - If B2_REMOTE is set (an rclone remote, e.g. "b2:shothik-backups"), the
#   file is also copied there. See docs/deploy.md.
#
# Limits (seconds): DUMP_TIMEOUT (default 600) per pg_dump attempt,
# STEP_TIMEOUT (default 300) for the check, the CSV export and each upload.
set -euo pipefail
cd "$(dirname "$0")/.."

URL="${BACKUP_DATABASE_URL:-${DATABASE_URL:?set DATABASE_URL (make backup loads it from .env) or BACKUP_DATABASE_URL}}"
KEEP="${KEEP:-10}"
ATTEMPTS="${ATTEMPTS:-3}"
DUMP_TIMEOUT="${DUMP_TIMEOUT:-600}"
STEP_TIMEOUT="${STEP_TIMEOUT:-300}"
IMAGE="postgres:17-alpine"
mkdir -p backups
FILE="backups/shothik-$(date +%Y%m%d-%H%M%S).dump"
CSV="${FILE%.dump}-questions.csv"
CONTAINER="shothik-backup-$$"
DONE=0

# with_keepalive adds libpq settings that make a dead connection fail fast
# instead of waiting forever on a socket that will never answer (what made
# earlier backups hang): probe after 20 s idle, every 10 s, give up after 3
# misses; and fail when sent data stays unacknowledged for 60 s.
with_keepalive() {
  local sep="?"
  [[ "$1" == *\?* ]] && sep="&"
  printf '%s%skeepalives=1&keepalives_idle=20&keepalives_interval=10&keepalives_count=3&tcp_user_timeout=60000' "$1" "$sep"
}
DUMP_URL="$(with_keepalive "$URL")"

# On any exit that isn't a finished backup: stop the dump container and
# delete partial files, so a broken backup can never look like a good one.
cleanup() {
  docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
  rm -f "$FILE.part"
  if [[ "$DONE" != 1 ]]; then
    rm -f "$FILE" "$CSV"
  fi
}
trap cleanup EXIT

# Long steps run in the background and the script waits for them: `wait` returns
# at once on Ctrl+C, while a foreground `timeout` would hold the signal until
# its time limit. On interrupt, stop that step too.
CHILD=""
interrupted() {
  echo "✗ backup interrupted: nothing was kept" >&2
  [[ -n "$CHILD" ]] && kill -TERM "$CHILD" 2>/dev/null
  exit 130
}
trap interrupted INT TERM
bg() {
  "$@" &
  CHILD=$!
  local code=0
  wait "$CHILD" || code=$?
  CHILD=""
  return "$code"
}

# Leftover .part files come from old runs that were killed or hung: never usable.
find backups -maxdepth 1 -name 'shothik-*.dump.part' -delete

dump() {
  docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
  # timeout stops the docker client; the cleanup above also removes the container
  bg timeout --kill-after=20 "$DUMP_TIMEOUT" \
    docker run --rm --name "$CONTAINER" --network host -e PGCONNECT_TIMEOUT=20 "$IMAGE" \
      pg_dump "$DUMP_URL" --schema=public --format=custom --no-owner --no-privileges --compress=9 \
      > "$FILE.part"
}

ok=0
for ((try = 1; try <= ATTEMPTS; try++)); do
  echo "→ dumping public schema (attempt $try of $ATTEMPTS, limit ${DUMP_TIMEOUT}s) …"
  if dump; then
    ok=1
    break
  else
    code=$?
  fi
  docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
  rm -f "$FILE.part"
  if [[ "$code" == 124 || "$code" == 137 ]]; then
    echo "  ✗ pg_dump took longer than ${DUMP_TIMEOUT}s and was stopped" >&2
  else
    echo "  ✗ pg_dump failed (exit $code)" >&2
  fi
  if ((try < ATTEMPTS)); then
    wait_s=$((try * 10))
    echo "  retrying in ${wait_s}s …" >&2
    sleep "$wait_s"
  fi
done
if [[ "$ok" != 1 ]]; then
  echo "✗ backup failed after $ATTEMPTS attempts: check your internet connection and DATABASE_URL" >&2
  exit 1
fi
mv "$FILE.part" "$FILE"

# sanity check: the dump must contain the questions table
# (list into a variable first: piping into grep -q can kill pg_restore early,
# which pipefail would report as a broken backup)
if ! listing="$(timeout "$STEP_TIMEOUT" docker run --rm -i "$IMAGE" pg_restore --list < "$FILE")" ||
   ! grep -q "TABLE public questions" <<<"$listing"; then
  echo "✗ backup looks incomplete: $FILE (deleted)" >&2
  exit 1
fi
echo "✓ $FILE ($(du -h "$FILE" | cut -f1))"

# A second, plain copy of just the questions, in the import format: readable in
# any spreadsheet and loadable with `make import`, no Postgres tools needed.
if ! DATABASE_URL="$URL" bg timeout "$STEP_TIMEOUT" go run ./cmd/web export -o "$CSV"; then
  echo "✗ question CSV export failed or timed out (the .dump was deleted too)" >&2
  exit 1
fi

if [[ -n "${B2_REMOTE:-}" ]]; then
  echo "→ copying to $B2_REMOTE …"
  timeout "$STEP_TIMEOUT" rclone copy "$FILE" "$B2_REMOTE"
  timeout "$STEP_TIMEOUT" rclone copy "$CSV" "$B2_REMOTE"
  echo "✓ uploaded to $B2_REMOTE"
fi
DONE=1

# keep the newest KEEP (default 10) backups here and in B2; delete older ones
KEEP="$KEEP" scripts/prune-backups.sh
