# Operations, backup & recovery

## Environment variables

| Variable | Default | Purpose |
| :-- | :-- | :-- |
| `LISTEN_ADDR` | `127.0.0.1:8080` standalone, `:8080` in the container | Public Compose publishes the port on host loopback. |
| `DATA_DIR` | `/data` (container) / `data` | Persistent directory for SQLite stores, caches, and `master.key`. Never share between two running instances. |
| `MASTER_KEY_FILE` | `$DATA_DIR/master.key` | 32-byte key protecting stored OAuth tokens, alert channels, and connected service credentials. Back up privately. |
| `APP_MODULES` | `players,studio` | Enabled workspaces: `players,studio`, `players`, or `studio`. |
| `AUTH_MODE` | `admin` (container) / `none` | `admin` (recommended; legacy alias `local`) requires a local administrator login. `none` is for trusted private LANs only and fails closed in production or with public IP literals. |
| `PUBLIC_URL` | `http://localhost:8080` | Exact browser-facing origin (`https://...` behind a proxy, or private LAN `http://...`). |
| `PUBLIC_HOSTS` | *(empty)* | Optional comma-separated additional allowed `Host` values. |
| `PUBLIC_ALIASES` | *(empty)* | Optional comma-separated additional trusted HTTPS origins served by your proxy. |
| `TRUSTED_PROXIES` | *(empty)* | Reverse proxy IP/CIDR list allowed to supply `X-Forwarded-For` for API key logging/throttling. |
| `TZ` | `UTC` | Household IANA timezone for routines and daily listening summaries. |
| `YOTO_PLAYERS_CLIENT_ID` | *(empty)* | Yoto OAuth client ID for Players (also serves Studio if `YOTO_STUDIO_CLIENT_ID` is empty). |
| `YOTO_STUDIO_CLIENT_ID` | *(empty)* | Dedicated Yoto OAuth client ID for Studio (no device scopes). |
| `YOTO_REDIRECT_URI` | *(derived)* | Optional HTTPS (or loopback HTTP) callback URL ending in `/yoto/callback`. |
| `HISTORY_RETENTION_DAYS` | `365` | Default listening history retention (`1`–`3650` days) when no Settings override is saved. |
| `STUDIO_MEDIA` | `on` | Set to `off` to disable local saving of Studio working audio/picture originals. |
| `STUDIO_MEDIA_DIR` | `$DATA_DIR/studio-media` | Use a dedicated volume outside the data folder. Provide the mount and path in a Compose override. Never share it with another installation. |
| `COPY_SPOOL_MB` | `2048` | Max temporary spool size (MiB) while copying audio from a connected service. |
| `CHECKIN_URL` | Optional default receiver | Set to `off` to prohibit weekly check-ins. They start disabled. |

Public Compose forwards `STUDIO_MEDIA`, `HISTORY_RETENTION_DAYS`, `CHECKIN_URL` and `COPY_SPOOL_MB` from your .env file. Recreate the container after edits. Use HTTPS for remote access. Enter a home stream by its private address or local name. Internet imports and their redirects cannot select a private destination.

## Backups and restoration

Make backups before every upgrade from **Settings › Server › Backups**, and keep a stopped volume copy of `DATA_DIR` for fast rollback.

- **Encrypted 7z backup** (uses bundled `7zz`): encrypts archive contents and filenames with your chosen password and includes `master.key`, databases, alerts/service secrets, and Studio working files (when enabled). Keep the password separately.
- **Plain ZIP backup:** omits `master.key` and encrypted credentials (Yoto grants, alert destinations, connected service keys) but contains private household data, recordings when enabled, the administrator password hash and API key permissions. Keep it private. Prefer the encrypted option when offered.
- **Before starting a restored volume copy or an older archive**, keep it isolated. Run `kitandbard storage sanitize-copy` with `DATA_DIR` pointing to the restored copy and the original `APP_MODULES` setting. With Compose targeting the restored volume, use `docker compose run --rm --no-deps kitandbard storage sanitize-copy`. This clears both provider grants, browser sessions and check-in consent before background jobs start. Stop if it fails.
- **After any restore**, read `RESTORE.txt` inside the archive, sign in to the dashboard and Yoto fresh (never replay an old OAuth refresh token), and review API keys and Jukebox links before restoring network access. An old snapshot can reactivate revoked keys. Check-ins require a fresh opt-in.

## Recovering a forgotten administrator password

With local access to the host running Docker Compose, stop the container, back up the volume, and reset the password without putting it in command arguments or logs:

```bash
docker compose stop kitandbard
(
  set +x
  IFS= read -r -s -p 'New administrator password: ' pass || exit 1
  printf '\n'
  IFS= read -r -s -p 'Repeat password: ' again || exit 1
  printf '\n'
  test "$pass" = "$again" || exit 1
  printf '%s\n' "$pass" | docker compose run --rm --no-deps -T kitandbard admin reset-password
) && docker compose up -d
```

## Privacy, deleting data, disconnecting, and resetting

- **Settings › Privacy and your data** shows live record counts, retention settings, and every external destination this server talks to.
- **Settings › Delete and reset** lets you delete Listening History, Battery log, or Cover cache; forget a replaced player; disconnect Players or Studio locally (keeping your household data); or reset all Yoto/household data while preserving your local Kit & Bard administrator account, sessions, access mode, and `master.key`.
- Offline CLI reset (when the server is stopped):
  ```bash
  kitandbard reset-data --data-dir /data --confirm "I understand. Reset my data"
  ```

## Upgrades, rollback, and troubleshooting

1. Before upgrading, create a Settings backup and a stopped copy of `DATA_DIR`. Kit & Bard also saves pre-migration SQLite snapshots under `DATA_DIR/backups/pre-migration/` (up to three per database).
2. Pull the new digest-pinned image and run `docker compose up -d`. Verify `docker compose ps` reports `healthy` (`/kitandbard healthcheck` probes local `/readyz`).
3. To roll back after a schema upgrade, stop the container, restore your pre-upgrade `DATA_DIR` backup (or pre-migration snapshot), sanitize the copy with a compatible build before startup, switch back to the previous image digest and sign in to Yoto fresh. If the schema is incompatible, use a Settings backup from the corresponding release.
4. For bug reports, copy the plain-text snapshot from **Settings › Server › Support summary**. It includes versions, platform, schema versions, helper availability, and sanitized player model/firmware capabilities while omitting names, device IDs, titles, IP addresses, hostnames, and credentials.
