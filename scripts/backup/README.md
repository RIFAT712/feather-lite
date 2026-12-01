# Feather database backups

An hourly Toolforge job (`feather-db-backup`, image `mariadb`) runs
`feather_backup.sh`. It dumps the live MariaDB database
(`s57924__feather_lite` on ToolsDB) and keeps it in two places:

| Where | What | Retention |
|---|---|---|
| Toolforge `/data/project/feather/backup/mariadb/` (mode 0700) | `feather-mariadb-YYYYMMDD-HHMM.sql.gz`, plain gzip | every hour for 48 h, the 00:xx dump of each day for 30 days |
| Google Drive folder "Database backup" (2026 WikiConnect shared drive) | `feather-mariadb-hour-HH.sql.gz.enc` (24 slots) and `feather-mariadb-day-DD.sql.gz.enc` (31 slots), **AES-256 encrypted** | last 24 hours + last month |

The Drive copies are encrypted because the database contains every user's
Wikimedia OAuth tokens and the shared drive is readable by several people.
The key and the Drive token live in `/data/project/feather/.secrets/` (mode
0400, only `tools.feather`, i.e. tool maintainers via `become feather`).
**Keep a copy of `backup.key` in a password manager**: without it the Drive
copies cannot be decrypted if Toolforge itself is lost.

Failures are emailed to the tool maintainers (`--emails onfailure`). The job
log is `~/feather-db-backup.out` / `.err`.

## Install / update the job (as `tools.feather`)

```bash
mkdir -p ~/backup-tool && chmod 700 ~/backup-tool
# copy feather_backup.sh and drive_backup.py from this directory into ~/backup-tool/, then:
chmod 700 ~/backup-tool/feather_backup.sh
toolforge jobs run feather-db-backup --image mariadb --mount all \
  --schedule "17 * * * *" --emails onfailure \
  --command "$HOME/backup-tool/feather_backup.sh"
toolforge jobs list
```

## Restore

From a Toolforge copy:
```bash
zcat ~/backup/mariadb/feather-mariadb-YYYYMMDD-HHMM.sql.gz | \
  mariadb --defaults-file=$HOME/replica.my.cnf -h tools.db.svc.wikimedia.cloud <target_db>
```

From a Drive copy (download the `.enc` file first):
```bash
openssl enc -d -aes-256-cbc -pbkdf2 -iter 200000 -pass file:$HOME/.secrets/backup.key \
  -in feather-mariadb-hour-HH.sql.gz.enc | zcat | \
  mariadb --defaults-file=$HOME/replica.my.cnf -h tools.db.svc.wikimedia.cloud <target_db>
```

Restore into a **new** database (e.g. `s57924__feather_restore`) and check it
before pointing the app at it with `toolforge envvars create MYSQL_DATABASE <db>`
(then stop/start the webservice).
