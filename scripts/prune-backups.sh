#!/usr/bin/env bash
# Keep only the newest KEEP backups (default 10), locally and in B2_REMOTE.
# Called by scripts/backup.sh after a new backup was made, checked and
# uploaded, so the newest copies are always good ones.
#
# A backup is shothik-YYYYMMDD-HHMMSS.dump plus its -questions.csv; both go
# together. The date is in the name, so name order is time order.
# In B2 files are hard-deleted (not just hidden), so they free the space.
set -euo pipefail
cd "$(dirname "$0")/.."

KEEP="${KEEP:-10}"
DIR="${BACKUP_DIR:-backups}"
[[ "$KEEP" =~ ^[0-9]+$ && "$KEEP" -ge 1 ]] || { echo "KEEP must be 1 or more" >&2; exit 1; }

# names (without .dump) of the backups older than the newest KEEP
old() { grep -E '^shothik-[0-9]{8}-[0-9]{6}\.dump$' | sort | head -n "-$KEEP" | sed 's/\.dump$//'; }

for name in $(ls -1 "$DIR" | old); do
  rm -f "$DIR/$name.dump" "$DIR/$name-questions.csv"
  echo "  removed old local backup $name"
done

if [[ -n "${B2_REMOTE:-}" ]]; then
  for name in $(rclone lsf "$B2_REMOTE" | old); do
    rclone deletefile --b2-hard-delete "$B2_REMOTE/$name.dump"
    rclone deletefile --b2-hard-delete "$B2_REMOTE/$name-questions.csv" 2>/dev/null || true
    echo "  removed old backup $name from $B2_REMOTE"
  done
fi
