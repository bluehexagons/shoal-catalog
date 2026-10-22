# Deployment and recovery

## Current service

Build with Go 1.27.3 or newer and Node 24.22.1+ within 24.x (LTS) or 26.12.1+ within 26.x (Current) using the [root README](../README.md#run-locally). Deploy the Go binary and matching `frontend/dist` directory together. Node is only needed during the build. The service uses Linux file locking; offline restore also requires `renameat2(RENAME_EXCHANGE)` support.

The service serves the UI and API at `/`. Set these environment variables:

| Variable | Current behavior |
| --- | --- |
| `DATA_DIR` | Local, private, durable data directory; defaults to `./data`. Use an absolute path outside release directories in deployments. |
| `WEB_DIR` | Built frontend directory; defaults to `frontend/dist`. Use an absolute path if the working directory differs from the project. |
| `LISTEN_ADDR` | Defaults to `127.0.0.1:8080`. Keep it on loopback behind an HTTPS proxy. |
| `PUBLIC_URL` | External origin, such as `https://catalog.example.com`. Used for origin checks and secure cookies. |
| `TRUST_PROXY` | Set to `loopback` only when the reverse proxy connects from loopback. This permits its forwarded host/protocol headers. |
| `BOOTSTRAP_TOKEN_FILE` | Protected file containing the owner setup token. Takes precedence over `CARDHOARD_BOOTSTRAP_TOKEN`. |
| `CARDHOARD_BOOTSTRAP_TOKEN` | Alternative setup token supplied through the process environment. Prefer the file option. |

Create a random setup token in an operator-controlled file with mode `0600`, readable by the service account. Never commit it or place it under `WEB_DIR`. The service reads the file on each startup when `BOOTSTRAP_TOKEN_FILE` is configured. It does **not** delete the file or consume the environment variable. Setup closes when the owner exists. Keep the file present for restarts, or remove its environment setting after setup.

Run under a dedicated unprivileged service account. Protect the data directory with mode `0700`. Keep it on a local filesystem, outside release directories and container layers. The durable layout currently is:

```text
DATA_DIR/
  .lock
  cardhoard.sqlite3          # database, with SQLite WAL sidecars while running
  objects/ab/cd/HASH         # immutable original JPEG/PNG bytes
```

The `cardhoard` database name and `cardhoard-archive-v1` format are retained for compatibility. `CACHE_DIR`, `BASE_PATH`, configurable derivative storage, worker caches, and retained scheduled archives are future design targets, not current runtime settings.

`GET /healthz` returns `204` while HTTP is available. `GET /readyz` also checks database access and that the data directory accepts a temporary file. The service must hold the exclusive data-directory lock; password recovery and restore refuse an in-use directory.

## Backups and archive import

Download a full archive from **Account & preferences**. The service creates a consistent SQLite snapshot with `VACUUM INTO`, removes sessions from the copy, and includes every referenced original photo, including photos on archived items. Payload checksums and sizes are recorded in `manifest.json`. Missing or damaged originals fail the export.

The archive contains account password hashes and private records. Store it as a private backup and copy it to independent storage. A database-only deployment backup omits photos. Copying live SQLite files and media independently does not provide the consistency of an application archive.

The current application has no scheduler or offline archive-export command. Automating backups and verifying independent retention remain release work.

Archive import in the account screen adds copies to the current owner's account. It preserves the current account and records, with limits of 1 GB uploaded and 4 GB expanded. Reimporting the same archive adds duplicates. Use offline restore when replacing the entire installation.

## Offline restore

Stop the service and run:

```bash
DATA_DIR=/absolute/path/to/data /path/to/shoal-catalog restore /path/to/archive.zip
```

Restore rejects unsafe paths, non-regular entries, duplicates, unlisted payloads, unsupported formats/schema versions, invalid checksums, invalid SQLite integrity/foreign keys, and missing photo references. Photo contents must also match their content-addressed filenames. Expanded archives are limited to 100 GiB; the manifest is limited to 1 MiB.

Files are staged beside `DATA_DIR` on the same filesystem. Sessions are removed from the restored database. The staging and active directories remain locked during the atomic exchange. The previous directory is retained as `data.before-restore-TIMESTAMP`; do not remove it until you have verified the restored installation.

If retaining the old directory under that name fails after the exchange, the restored data is already active. The error identifies the staging path that now contains the prior data. Preserve that path for rollback. Validation failures before the exchange leave existing data in place.

Plan enough space for the input archive, expanded staging data, and retained prior directory. Restore does not create a separate protective ZIP, perform free-space preflight, or restart the service. Start the matching binary, check `/readyz`, sign in with the source archive's owner credentials, and verify records and photos. Supported older database schemas migrate at service startup. Existing sessions are revoked.

To roll back, stop the service and retain the failed restored directory elsewhere before moving the previous directory back to `DATA_DIR`. Keep the matching application release with each backup; an older binary rejects a newer schema.

## Owner password recovery

With the service stopped, pass a new 12–256-character password on standard input:

```bash
DATA_DIR=/absolute/path/to/data /path/to/shoal-catalog reset-owner-password
```

The command requires an existing real data directory and exactly one owner. It changes the password and revokes all sessions atomically. Do not put the password in arguments or repository files. Restart the service afterward.

## Basaltwater and release work

The managed development-preview command in the [README](../README.md#run-locally) is available for development. A production Basaltwater manifest has not been validated for this project. The previous illustrative manifest was a design sketch, not deployable release configuration.

Before a production release, validate packaging and service ownership, HTTPS origin/proxy settings, durable paths across upgrades, automated private archive retention, and a restore drill on the target host. Container/Compose packaging, subpath hosting, embedded frontend assets, and optional OCR workers remain planned features. Use [the roadmap](ROADMAP.md) for the broader design.
