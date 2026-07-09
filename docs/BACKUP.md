# Backing up High Rock IMS

## What's protected automatically

The `db-backup` service in `docker-compose.prod.yml` runs `mysqldump` inside
the stack every night at 03:00 (`CRON_TIME`), gzips the result, and writes it
to `./backups` on the host — a bind mount, not a Docker volume, so it is
never touched by `docker compose down -v`. The last 14 nightly backups are
kept (`MAX_BACKUPS`); older ones are pruned automatically. A backup is also
taken immediately on first container start (`INIT_BACKUP`).

Separately, `highrock-ims-db-data` (the live database) is declared
`external: true`, so `docker compose down -v` cannot delete it either — that
flag now only removes volumes Compose actually owns (attachments, Caddy's
cert cache).

## KNOWN LIMITATION: this is local-disk-only durability

Both the live database and its nightly backups live on this one host's disk.
**None of this protects against loss of the host itself** — hardware
failure, disk corruption, accidental `rm -rf`, the VM being destroyed, etc.
This was a deliberate, explicit tradeoff to get the stack running quickly;
it is not a "we'll get to it eventually" gap, it is the current state.

To close this gap later, either:

- Add off-host shipping to the existing `db-backup` service — it already
  supports pushing to S3-compatible storage via `S3_BUCKET` / `S3_ENDPOINT` /
  `AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY` env vars (same image, no new
  service needed), or
- `rsync`/`scp` the `./backups` directory to another host on a schedule.

Until one of those is in place, periodically copy `./backups` somewhere else
by hand.

## Manual one-off dump

    docker compose --env-file .env.prod -f docker-compose.prod.yml exec ims-db \
      sh -c 'exec mysqldump --single-transaction -u"$MARIADB_USER" -p"$MARIADB_PASSWORD" "$MARIADB_DATABASE"' \
      > highrock-ims-backup-$(date +%Y%m%d).sql

## Restoring from an automated (gzipped) backup

    gunzip -c backups/<database>_<timestamp>.sql.gz | docker compose --env-file .env.prod \
      -f docker-compose.prod.yml exec -T ims-db \
      sh -c 'exec mysql -u"$MARIADB_USER" -p"$MARIADB_PASSWORD" "$MARIADB_DATABASE"'

## Restoring from a manual dump

    cat highrock-ims-backup-YYYYMMDD.sql | docker compose --env-file .env.prod \
      -f docker-compose.prod.yml exec -T ims-db \
      sh -c 'exec mysql -u"$MARIADB_USER" -p"$MARIADB_PASSWORD" "$MARIADB_DATABASE"'
