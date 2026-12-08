#!/bin/sh
# The nightly database backup.
# The backup service of each app runs it in a postgres:16-alpine container (see the *.public.yml files).
# Each day at BACKUP_AT (UTC, HH:MM, default 03:15), it dumps BACKUP_DATABASE_URL.
# The dump goes to /backups/<BACKUP_NAME>-<UTC time>.dump (pg_dump custom format, owner-only).
# It keeps the newest BACKUP_KEEP dumps (default 7) and deletes older dumps.
# It works the same with the bundled database and an external database, because the URL is the app's own.
# BACKUP_NOW=1 also makes one dump at start, for a check.
# To restore a dump:
#   pg_restore --clean --if-exists -d "$DATABASE_URL" <file>.dump
set -u
: "${BACKUP_DATABASE_URL:?set BACKUP_DATABASE_URL}"
name=${BACKUP_NAME:-app} at=${BACKUP_AT:-03:15} keep=${BACKUP_KEEP:-7}
umask 077

dump() {
  i=0; until pg_isready -q -d "$BACKUP_DATABASE_URL" || [ $i -ge 60 ]; do i=$((i + 1)); sleep 2; done
  f=/backups/$name-$(date -u +%Y%m%dT%H%MZ).dump
  if pg_dump "$BACKUP_DATABASE_URL" -Fc -f "$f.part" 2>/tmp/err; then
    mv "$f.part" "$f"
    echo "backup: wrote $(basename "$f") ($(du -k "$f" | cut -f1) KB)"
  else
    rm -f "$f.part"
    # The pg_dump message names the host, never the password. Remove URLs as a second safety step.
    echo "backup: FAILED: $(sed 's|postgres[a-z]*://[^ ]*|the database|g' /tmp/err | head -3)"
  fi
  # Sort newest first by the UTC time in the name. Delete all files after the first $keep.
  ls -1 /backups/"$name"-*.dump 2>/dev/null | sort -r | tail -n +$((keep + 1)) | while read -r old; do
    rm -f "$old" && echo "backup: removed $(basename "$old")"
  done
}

[ "${BACKUP_NOW:-}" = 1 ] && dump
while :; do
  now=$(date -u +%s)
  next=$(date -u -d "$(date -u +%Y-%m-%d) $at" +%s 2>/dev/null) || { echo "backup: BACKUP_AT must be HH:MM"; exit 1; }
  [ "$next" -le "$now" ] && next=$((next + 86400))
  echo "backup: next at $(date -u -d "@$next" '+%Y-%m-%d %H:%M') UTC, keeping $keep"
  sleep $((next - now))
  dump
done
