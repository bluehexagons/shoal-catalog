# Architecture

## Core deployment

Shoal Catalog's standard installation is a single native service:

```text
Browser
   │ HTTPS
HTTPS reverse proxy (optional)
   │ loopback HTTP
Shoal Catalog Go service
   ├── SQLite database (DATA_DIR/cardhoard.sqlite3)
   ├── original photos and receipts (DATA_DIR/objects/)
   └── recreatable photo views and thumbnails (DATA_DIR/cache/photos/)
```

The service serves the compiled web client from `WEB_DIR`. Node is a build
dependency. Keep the live SQLite database and media on a local filesystem.

The Go backend uses [`ncruces/go-sqlite3`](https://github.com/ncruces/go-sqlite3)
through `database/sql` and registers FTS5 on every connection.

The service exposes:

- `/healthz`: inexpensive liveness probe;
- `/readyz`: verifies database migration/connection, writable data directory,
  and required local state;
- authenticated application APIs under `/api/`.

The current service listens on `LISTEN_ADDR`, honors `PUBLIC_URL`, and trusts
forwarded headers only when `TRUST_PROXY=loopback` and the peer is loopback.
`BASE_PATH` support remains a design target; current deployments must use `/`.

## Offline browser edition

The static build serves the React app and the Go engine compiled for
`js/wasm`. A dedicated worker dispatches local requests to the same Go API
handlers the native service uses. Photos and downloads use the same worker
transport. The frontend keeps its session token in tab-local session storage.

A worker holds a Web Lock for the catalog's site and path and processes one
request at a time. SQLite uses an in-memory rollback journal inside the worker.
The worker's filesystem copies changed SQLite and media files to IndexedDB in
one transaction before replying. On a storage write failure the worker stops so
a reload starts from the last committed files. Temporary files and derivative
images live only in the worker. A separate service worker caches the versioned
static build for offline reloads.

See the [offline guide](OFFLINE.md) for user setup, storage limits and Pages
publishing.

## Authentication and access

Initial owner creation must not be granted to whichever browser reaches a new
public hostname first. Setup supplies a cryptographically random, one-time
bootstrap token in an operator-managed secret file. The owner obtains it through
the deployment/host's private recovery path and presents it only to the setup
screen. The current service closes registration when the owner exists, but reads
the configured token file again on restarts; it does not consume or delete that
file. Storing a verifier and consuming the token remain design targets. Passwords use a modern memory-hard
password hash; sessions are secure, HTTP-only, same-site cookies. The first
version implements only the single owner. The planned collaborator roles are:

- `owner`: installation-wide collection, user, backup, and configuration access;
- `editor`: create and edit records and listing drafts in assigned collections;
- `viewer`: read-only access to assigned collections.

In the collaborator design, the owner grants editor/viewer membership per collection. Other collections are
inaccessible by default. Collection-data exports follow that membership, while
full recovery archives and restore are owner/operator-only. Media, search,
background-job results, and downloads enforce the same collection authorization.
Disabling an account revokes its sessions. State-changing browser requests require
CSRF protection, and login/setup endpoints require rate limits. Lost-owner
recovery uses an operator-only local command, never reopened public registration.

There is no anonymous collection route in the first release. Password reset,
if enabled, is owner-mediated rather than dependent on a mandatory email
provider. OIDC can be an optional later Basaltwater-oriented integration, not a
core prerequisite.

## Catalogue and enrichment boundary

The planned metadata adapters would run inside the core service. They would use
per-provider settings, timeouts, rate limits, and user-initiated lookups and refreshes.

The first adapter candidates are:

- Pokémon metadata through TCGdex.
- Yu-Gi-Oh! metadata through YGOPRODeck.
- A manual adapter for every other item.

The application must not ship third-party card databases or artwork in a
release. Cache policy is adapter-specific and is visible to the user. Provider
availability, terms, incorrect fields, and rate limits are normal failure
states: an unavailable adapter returns a clear error without preventing manual
cataloguing.

## Optional enhanced profile

Recognition must not make the primary service larger or less reliable. The
enhanced profile adds one worker service:

```text
Shoal Catalog core ── scoped recognition job ──► OCR/vision worker
       ▲                                         │
       └──── candidate text, references, confidence┘
```

The core owns job state in SQLite; Redis or another queue is not required. The
worker receives a short-lived, single-object URL or a job-specific read-only mount,
not the database, user credentials, or unrestricted media library. It returns
candidates only. The core records suggestions and requires an explicit user
acceptance before creating or changing a catalogue reference.

The initial enhanced worker can provide local OCR through Tesseract. A larger
profile may add PaddleOCR or image-embedding/card-recognition models. Each
worker image declares its CPU/GPU support, memory/disk requirements, model
version, and network behavior. Model downloads are explicit setup actions and
their cache is disposable/rebuildable.

The worker remains optional even after it is configured. A failed worker creates
a failed or retryable recognition job; it cannot block photo uploads, item
editing, exports, or backups.

## Background work

The service generates photo views on demand and prepares archives during the
download request. The proposed background runner would keep task state in
SQLite and let the UI show progress and retry failures across requests.

One task runner is sufficient for a personal or small shared installation. Do
not add distributed workers, event brokers, or automatic horizontal scaling
until a demonstrated use case requires them.

## Security and privacy boundaries

- Media is served only after authorization; object paths are never public URLs.
- Uploads are content-validated, size-limited, and stored outside the release
  directory.
- Catalogue, OCR, and future marketplace credentials live in an operator-owned
  environment/configuration file, never in exported archives.
- Logs redact cookies, credentials, filenames when configured as sensitive, and
  external-provider responses that may include credentials.
- External recognition and catalogue lookups are opt-in network disclosures. The UI
  identifies the destination and data sent before enabling them. Local OCR does
  not send images externally; model downloads are a separate setup action.
- An audit event records user-facing actions but should not capture secret data
  or full private notes by default.

## Technology choices and constraints

| Concern | Choice | Reason |
| --- | --- | --- |
| Runtime | Go on Linux | One native service and a local data directory. |
| UI | Compiled TypeScript web UI served from disk | Responsive camera/photo workflows with no Node runtime. |
| Database | SQLite | Simple recovery, low operational cost, and enough concurrency for small installations. |
| Search | SQLite FTS | Avoids an external search service. |
| Image storage | Filesystem plus database metadata | Originals remain independently inspectable and backup-friendly. |
| Base deployment | Native service with optional HTTPS proxy | Explicit persistent paths and health checks. |
| Planned packaging | Docker Compose and native release archives | Repeatable installation and deployment. |

The core should publish amd64 and arm64 binaries. The enhanced profile may have
a narrower supported architecture matrix because its inference dependencies are
substantially heavier.
