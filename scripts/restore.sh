#!/usr/bin/env bash
# Restore a backup made by scripts/backup.sh.
#
#   scripts/restore.sh backups/shothik-20261212-210000.dump            # into local Docker Postgres
#   RESTORE_DATABASE_URL='postgresql://...' scripts/restore.sh FILE    # into another database (e.g. a new Supabase project)
#
# It REPLACES the shothik. tables in the target database, so it asks first
# (set YES=1 to skip the question in scripts).
set -euo pipefail
cd "$(dirname "$0")/.."

FILE="${1:?usage: scripts/restore.sh backups/shothik-YYYYMMDD-HHMMSS.dump}"
[[ -f "$FILE" ]] || { echo "no such file: $FILE" >&2; exit 1; }
URL="${RESTORE_DATABASE_URL:-postgres://mcq:mcq@localhost:5432/mcq?sslmode=disable}"
HOST="$(sed -E 's#^[a-z]+://([^@/]*@)?([^:/?]+).*#\2#' <<<"$URL")"

if [[ "${YES:-}" != "1" ]]; then
  read -r -p "Replace all shothik. data in the database on '$HOST' with $FILE? Type yes: " ok
  [[ "$ok" == "yes" ]] || { echo "cancelled"; exit 1; }
fi

run() { docker run --rm -i --network host -e PGCONNECT_TIMEOUT=20 postgres:17-alpine "$@"; }
# pg_trgm (used for search) must exist before the tables that use it
run psql "$URL" -q -c "CREATE EXTENSION IF NOT EXISTS pg_trgm"
echo "→ restoring …"
# One transaction (all or nothing): drop every table in "public", then load
# the backup. If anything fails, the database is left exactly as it was.
# (pg_restore --clean can't drop partitioned tables like attempt_items, so
# the tables are dropped up front instead.)
# The filter removes lines that don't apply here:
#  - "SET transaction_timeout": pg_dump 17 writes it, Postgres 16 and older don't know it
#  - CREATE SCHEMA public: the schema always exists (and holds pg_trgm)
DROP_TABLES="DO \$\$ DECLARE r record; BEGIN
  FOR r IN SELECT tablename FROM pg_tables WHERE schemaname = 'public' LOOP
    EXECUTE format('DROP TABLE IF EXISTS public.%I CASCADE', r.tablename);
  END LOOP; END \$\$;"
{ echo "$DROP_TABLES"; run pg_restore --file=- --no-owner --no-privileges < "$FILE"; } \
  | grep -vE '^(SET transaction_timeout|CREATE SCHEMA public;)' \
  | run psql "$URL" -q -1 -v ON_ERROR_STOP=1 >/dev/null
run psql "$URL" -Atc "SELECT 'questions: ' || count(*) FROM questions" -c "SELECT 'users:     ' || count(*) FROM users" -c "SELECT 'attempts:  ' || count(*) FROM attempts"
echo "✓ restored $FILE"
