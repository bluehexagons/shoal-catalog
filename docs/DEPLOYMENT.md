# Deployment and recovery

## Basaltwater is the preferred deployment path

Shoal Catalog should be a Go service mounted at `/`, running under a dedicated
unprivileged service account. The proposed version-1 manifest below is illustrative
and has not been validated against Basaltwater. Phase 0 must verify its fields,
template variables, health checks, and backup behavior on the target platform.
A runnable Go service and TypeScript frontend now exist. Build the frontend first;
the service serves its `frontend/dist` files from `WEB_DIR`. Packaging the assets
into a release artifact and validating this manifest remain deployment tasks.

```json
{
  "version": 1,
  "components": [
    {
      "name": "cardhoard",
      "type": "service",
      "domain": "{{domain}}",
      "path": "/",
      "build": "npm ci --prefix frontend && npm run build --prefix frontend && go build -trimpath -o .basaltwater/bin/cardhoard ./cmd/server",
      "binary": ".basaltwater/bin/cardhoard",
      "port": "auto",
      "runtime_env": {
        "DATA_DIR": "{{data_dir}}",
        "WEB_DIR": "frontend/dist",
        "LISTEN_ADDR": "127.0.0.1:{{port}}",
        "PUBLIC_URL": "https://{{domain}}",
        "TRUST_PROXY": "loopback"
      },
      "env_file": "{{shared_dir}}/.env",
      "health": "/readyz",
      "sqlite_backup": "{{data_dir}}/cardhoard.sqlite3",
      "backup_retention": 14
    }
  ]
}
```

The manifest requests a SQLite deployment backup, whose behavior must be verified
before release. A database-only backup is not a complete media backup. Shoal
Catalog must provide its own full-archive command and UI workflow for recovery.

The root-controlled `env_file` is created outside the repository and contains
the one-time `CARDHOARD_BOOTSTRAP_TOKEN` during initial owner creation. It is
never committed to `basaltwater.json`, included in a collection export, or
included in a recovery archive. Once the owner account exists, the service
consumes the token and the operator removes it from the environment file.

## Durable paths

```text
DATA_DIR/
  cardhoard.sqlite3       # primary database and SQLite sidecars
  objects/                # original images and attachments
  derivatives/            # recreatable thumbnails and safe export copies
  archives/               # completed full archives, if locally retained
CACHE_DIR/
  catalogue/              # rebuildable provider data and indexes
  models/                 # optional-worker model cache; never user data
```

`DATA_DIR` is owned only by the service account and remains outside release
directories. `CACHE_DIR` may be purged after warning because it contains no
user-authored source material. Do not place `DATA_DIR` on a network filesystem
or inside a Docker image/container layer.

`DATA_DIR` must be explicit and absolute. `CACHE_DIR` defaults to
`DATA_DIR/cache/` and is excluded from archives. `BASE_PATH` defaults to `/`;
any subpath deployment must align proxy routing, `PUBLIC_URL`, cookie paths,
and embedded-client asset/API URLs. Runtime secrets need a protected environment
file readable only by the operator/service as required by the process launcher.

## Full backup

The application creates a full archive by:

1. suspending object cleanup, creating a consistent SQLite online backup, and
   removing transient auth/job state
   from that copy as specified in [Data model](DATA_MODEL.md#full-archive-format);
2. deriving the required original-media inventory from that database snapshot,
   including archived-item references, and pinning those objects until completion;
3. writing the archive to a temporary sibling path;
4. hashing every payload entry and writing `manifest.json` last (it excludes itself);
5. syncing and atomically publishing the completed archive.

Immutable originals must be durable before database references commit. Concurrent
uploads after the snapshot are excluded; deletion/cleanup must respect archive
pins; release pins and resume cleanup on success or failure. Missing originals
fail the backup. Optional derivatives may be omitted if
recorded in the manifest. Never include prior archives or temporary archive files.

The archive must include database and original media, but excludes service
configuration, session-encryption keys, external API credentials, logs, model
caches, and disposable provider caches. Accepted catalogue snapshots and required
attribution remain in the database. Because the SQLite database includes local
account/password-hash records, the archive is private
and must be stored like a credential-bearing backup. It is portable between
supported Shoal Catalog installations.

An operator should then use Basaltwater's generic backup mechanism to mirror
completed archives to independent storage. Mirroring live `DATA_DIR` is not a
recovery-grade substitute for a full archive.

## Restore

Restore is a deliberate maintenance operation:

1. validate archive version and schema compatibility; reject unsafe paths,
   symlinks, duplicate/unlisted entries, and excessive expanded size;
2. unpack into a sibling staging directory on the same filesystem, verify every
   checksum, SQLite integrity/foreign keys, and all original-media references;
3. enter maintenance, stop all writers (including workers), and create a verified
   `before-restore` archive via an offline operator command if current state exists;
4. clear transient auth/job state, run supported migrations on staging, and
   validate again with correct service ownership;
5. retain the old data directory and switch staging into place using a recoverable
   rename sequence recorded outside both directories;
6. start the service and require `/readyz` plus a post-restore integrity check
   before reopening traffic; roll back to retained state on failure.

Preflight must check workspace capacity and fail if the protective backup cannot
complete. Before switching directories, validation failure leaves active data
untouched; interruption during the switch must recover using its recorded state.
Keep rollback data until the operator verifies the restored instance. A
successful restore restores users and password hashes from the source database,
so the owner signs in using their existing source password. It does not restore
session-encryption keys or external API credentials; existing browser sessions
are invalidated and integrations must be reconnected on the target.

## Upgrade compatibility

Archive and database schemas carry independent versions. Reject newer unsupported
versions before changing data. Migrations are ordered and transactional where
possible, run with all other writers stopped, and require a verified full backup.
Do not run an older binary against a migrated database; rollback restores the
matching application release and full archive. Supported upgrade paths and a
restore drill must be documented before each release.

## Minimum operational requirements

| Profile | CPU/RAM planning | Disk planning |
| --- | --- | --- |
| Core | 1 vCPU, 1 GB RAM | Application state plus originals, thumbnails, and backup workspace. |
| Enhanced OCR | 2 vCPU, 2–4 GB RAM | Core needs plus model/cache storage and temporary inference files. |
| GPU vision | Hardware/model-specific | Explicitly provisioned; never assumed by the core installer. |

Image storage, not SQLite, will normally determine capacity. The setup flow
should require the operator to choose a data path and display current free space
before accepting large imports.

## Docker compatibility

Docker Compose is a planned alternative. The core container receives one
bind-mounted data directory. The enhanced worker, when enabled, receives a
separate model/cache volume and only the scoped interface described in the
architecture document. Docker Compose must never create an anonymous volume for
the only copy of user data.
