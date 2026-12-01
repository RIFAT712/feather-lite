#!/bin/bash
# Hourly Feather database backup (Toolforge job, image "mariadb", --mount all).
#
#   1. mariadb-dump of the live MariaDB database (consistent snapshot, no locks)
#   2. verified copy kept on Toolforge:  ~/backup/mariadb/   (mode 0700)
#        all hourly dumps for 48 h, the 00:xx dump of each day for 30 days
#   3. encrypted copy uploaded to the Google Drive backup folder, written into
#      rotating slots (24 hourly + 31 daily files), see drive_backup.py
#
# Secrets (never in git, never printed), readable only by tools.feather:
#   ~/replica.my.cnf              ToolsDB credentials (provided by Toolforge)
#   ~/.secrets/backup.key         AES-256 key for the Drive copies
#   ~/.secrets/drive_token.json   Google OAuth token, scope drive.file
#
# Restore: see scripts/backup/README.md
set -euo pipefail
umask 077

DB="${FEATHER_BACKUP_DB:-s57924__feather_lite}"
HOST="tools.db.svc.wikimedia.cloud"
DIR="$HOME/backup/mariadb"
KEY="$HOME/.secrets/backup.key"
TOOLDIR="$(cd "$(dirname "$0")" && pwd)"
NOW="$(date -u +%Y%m%d-%H%M)"
OUT="$DIR/feather-mariadb-$NOW.sql.gz"

log() { echo "$(date -u +%FT%TZ) [backup] $*"; }

mkdir -p "$DIR" && chmod 700 "$DIR"
TMP="$(mktemp "$DIR/.dump.XXXXXX")"
trap 'rm -f "$TMP" "$TMP.enc"' EXIT

log "dumping $DB"
mariadb-dump --defaults-file="$HOME/replica.my.cnf" -h "$HOST" \
  --single-transaction --quick --hex-blob --routines --triggers \
  --default-character-set=utf8mb4 "$DB" | gzip -6 > "$TMP"

# Verify: valid gzip, and mariadb-dump finished (it writes this marker last).
gzip -t "$TMP"
zcat "$TMP" | tail -n 1 | grep -q "^-- Dump completed" || { log "ERROR: dump incomplete"; exit 1; }
TABLES="$(zcat "$TMP" | grep -c '^CREATE TABLE')"
[ "$TABLES" -ge 13 ] || { log "ERROR: only $TABLES tables in dump"; exit 1; }
mv "$TMP" "$OUT"
log "saved $OUT ($(du -h "$OUT" | cut -f1), $TABLES tables, sha256 $(sha256sum "$OUT" | cut -c1-16))"

# Retention on Toolforge: keep 48 h of hourly dumps, and the 00:xx dump of each day for 30 days.
find "$DIR" -maxdepth 1 -name 'feather-mariadb-*.sql.gz' -mmin +$((48 * 60)) ! -name 'feather-mariadb-*-00??.sql.gz' -delete
find "$DIR" -maxdepth 1 -name 'feather-mariadb-*-00??.sql.gz' -mtime +30 -delete
log "toolforge copies: $(find "$DIR" -maxdepth 1 -name 'feather-mariadb-*.sql.gz' | wc -l)"

# Encrypted copy for Google Drive; check that it decrypts before uploading.
openssl enc -aes-256-cbc -pbkdf2 -iter 200000 -salt -pass "file:$KEY" -in "$OUT" -out "$TMP.enc"
openssl enc -d -aes-256-cbc -pbkdf2 -iter 200000 -pass "file:$KEY" -in "$TMP.enc" | gzip -t
python3 "$TOOLDIR/drive_backup.py" "$TMP.enc" "$NOW"
log "done"
