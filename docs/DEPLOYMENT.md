# Deployment and recovery

## Current service

Build on Linux using the [README](../README.md#run-locally). Deploy the Go binary
and matching `frontend/dist` directory together. Offline restore requires a
filesystem that supports `renameat2(RENAME_EXCHANGE)`.

The service serves the UI and API at `/`. Set these environment variables:

| Variable | Current behavior |
| --- | --- |
| `DATA_DIR` | Local, private, durable data directory; defaults to `./data`. Use an absolute path outside release directories in deployments. |
| `WEB_DIR` | Built frontend directory; defaults to `frontend/dist`. Use an absolute path if the working directory differs from the project. |
| `LISTEN_ADDR` | Defaults to `127.0.0.1:8080`. Keep it on loopback behind an HTTPS proxy. |
| `PUBLIC_URL` | External origin, such as `https://catalog.example.com`. Used for origin checks and secure cookies. |
| `TRUST_PROXY` | Set to `loopback` when a trusted same-host proxy sets `X-Forwarded-Host` and `X-Forwarded-Proto` on upstream requests. |
| `BOOTSTRAP_TOKEN_FILE` | Protected file containing the owner setup token. Takes precedence over `CARDHOARD_BOOTSTRAP_TOKEN`. |
| `CARDHOARD_BOOTSTRAP_TOKEN` | Alternative setup token supplied through the process environment. Prefer the file option. |

Create a random setup token in an operator-controlled file with mode `0600`,
readable by the service account. Keep it outside both `DATA_DIR` and `WEB_DIR`.
The service reads the configured file on each startup. After setup, you can
remove `BOOTSTRAP_TOKEN_FILE` from the service configuration and retire the token.

Run under a dedicated unprivileged service account. Protect the data directory with mode `0700`. Keep it on a local filesystem, outside release directories and container layers. The durable layout currently is:

```text
DATA_DIR/
  .lock
  cardhoard.sqlite3          # database, with SQLite WAL sidecars while running
  objects/ab/cd/HASH         # original photos and receipts
  cache/photos/              # generated image views and thumbnails
```

The `cardhoard` database name and `cardhoard-archive-v1` format are retained for compatibility. `CACHE_DIR`, `BASE_PATH`, configurable derivative storage, worker caches, and retained scheduled archives are future design targets, not current runtime settings.

`GET /healthz` returns `204` while HTTP is available. `GET /readyz` also checks
that the built entry page is readable, the database is reachable, and the data
directory accepts a temporary file. Both probes bypass HTTP caches. The service
holds an exclusive data-directory lock. Password recovery and restore require
the service to release that lock.

## Backups and archive import

Download a full archive from **Account & preferences**. The service creates a
consistent SQLite snapshot with `VACUUM INTO`, removes sessions from the copy, and
includes referenced original photos and receipts, including photos on archived
items. Payload checksums and sizes are recorded in `manifest.json`. Missing or
damaged originals fail the export.

The archive contains account password hashes and private records. Store it as a private backup and copy it to independent storage. A database-only deployment backup omits photos. Copying live SQLite files and media independently does not provide the consistency of an application archive.

The current application has no scheduler or offline archive-export command. Automating backups and verifying independent retention remain release work.

Archive import in the account screen adds copies to the current owner's account.
It preserves the current account and records, with limits of 1 GiB for the ZIP
and 4 GiB for expanded data. If using a reverse proxy, allow multipart overhead
above the ZIP limit. Reimporting the same archive adds duplicates. Use offline
restore when replacing the entire installation.

## Offline restore

Stop the service. If an existing installation stores its setup token inside
`DATA_DIR`, move it outside that directory and update `BOOTSTRAP_TOKEN_FILE`,
or remove that setting if the restored archive already has an owner. Restore
replaces the entire data directory, including files that were never in the archive.

Then run:

```bash
DATA_DIR=/absolute/path/to/data /path/to/shoal-catalog restore /path/to/archive.zip
```

Restore validates paths, archive entries, checksums, the database schema and
integrity, and all photo and receipt references. Media must match its
content-addressed filenames. Limits are 100,000 ZIP entries, 100 GiB of expanded
data, and a 32 MiB manifest.

Files are staged beside `DATA_DIR` on the same filesystem. Sessions are removed from the restored database. The staging and active directories remain locked during the atomic exchange. The previous directory is retained as `data.before-restore-TIMESTAMP`; do not remove it until you have verified the restored installation.

If retaining the old directory under that name fails after the exchange, the restored data is already active. The error identifies the staging path that now contains the prior data. Preserve that path for rollback. Validation failures before the exchange leave existing data in place.

Plan enough space for the input archive, expanded staging data, and retained prior directory. Restore does not create a separate protective ZIP, perform free-space preflight, or restart the service. Start the matching binary, check `/readyz`, sign in with the source archive's owner credentials, and verify records and photos. Supported older database schemas migrate at service startup. Existing sessions are revoked.

To roll back, stop the service and retain the failed restored directory elsewhere before moving the previous directory back to `DATA_DIR`. Keep the matching application release with each backup; an older binary rejects a newer schema.

## Owner password recovery

With the service stopped, pass a new password of 12–256 UTF-8 bytes on standard
input. In Bash, read it without terminal echo:

```bash
IFS= read -r -s -p 'New owner password: ' shoal_password
printf '\n'
printf '%s\n' "$shoal_password" |
  DATA_DIR=/absolute/path/to/data /path/to/shoal-catalog reset-owner-password
unset shoal_password
```

The command requires an existing real data directory and exactly one owner. It changes the password and revokes all sessions atomically. Do not put the password in arguments or repository files. Restart the service afterward.

## Basaltwater development preview

For an existing managed development service, follow the checkout's
[preview instructions](../AGENTS.md). To start a new managed development preview
on a configured Basaltwater VM, build first and run:

```bash
basaltwater-web preview start shoal-catalog --project "$PWD" --wait 30 --health /readyz -- ./scripts/preview.sh '{host}' '{port}'
```

The launcher keeps preview data and its setup token under
`${XDG_DATA_HOME:-$HOME/.local/share}/shoal-catalog-dev`. The
[roadmap](ROADMAP.md) tracks production packaging.
