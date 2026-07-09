# Deploying High Rock IMS

## Prerequisites

- Docker and Docker Compose on the host
- A DNS domain you control, able to point an A/AAAA record at this host's public IP

## First-time setup

1. Create the external database volume (required once — `highrock-ims-db-data` is
   declared `external: true` in `docker-compose.prod.yml` specifically so
   `docker compose down -v` can never delete it, which means Compose won't
   create it for you either):

       docker volume create highrock-ims-db-data

2. Point an A (or AAAA) record for your chosen domain at this host's public IP.
   Caddy cannot obtain a Let's Encrypt certificate without this.

3. Bring up the stack:

       make compose/prod

   The first run copies `.env.prod.example` to `.env.prod` and fills in random
   secrets. Open `.env.prod` and set real values for `IMS_DOMAIN` and
   `IMS_ADMINS`, then run `make compose/prod` again.

4. Confirm all four containers are healthy:

       docker compose --env-file .env.prod -f docker-compose.prod.yml ps

   Expect `highrock-ims-go`, `highrock-ims-db`, `highrock-ims-caddy`, and
   `highrock-ims-db-backup` all `Up` (the first two `(healthy)`).

5. Bootstrap the first admin user (use the same handle as `IMS_ADMINS` in
   `.env.prod`; you'll be prompted for a password):

       docker compose --env-file .env.prod -f docker-compose.prod.yml exec ims-go \
         /opt/ims/bin/ims add-user --handle YourHandle --email you@example.org

6. Visit `https://<IMS_DOMAIN>/ims/app` and log in.

See `docs/BACKUP.md` for backup/restore, and `docs/UPSTREAM_SYNC.md` for
pulling in upstream `ranger-ims-go` changes.
