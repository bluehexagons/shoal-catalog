# Architecture

## Core deployment

Shoal Catalog's standard installation is a single native service:

```text
Browser
   │ HTTPS
Basaltwater-managed Nginx
   │ loopback HTTP
Shoal Catalog Go service
   ├── SQLite database (DATA_DIR/cardhoard.sqlite3)
   ├── original media (DATA_DIR/objects/)
   ├── recreatable derivatives (DATA_DIR/derivatives/)
   └── optional catalogue cache (CACHE_DIR/)
```

The intended release artifact embeds a compiled static web client. The first
usable version serves the built client from `WEB_DIR`; Node is still a build
dependency only. SQLite and media must live on a local POSIX
filesystem; a live data directory must not be shared over SMB/NFS/FUSE.

The service exposes:

- `/healthz`: inexpensive liveness probe;
- `/readyz`: verifies database migration/connection, writable data directory,
  and required local state;
- authenticated application APIs under `/api/`.

The current service listens on `LISTEN_ADDR`, honors `PUBLIC_URL`, and trusts
forwarded headers only when `TRUST_PROXY=loopback` and the peer is loopback.
`BASE_PATH` support remains a design target; current deployments must use `/`.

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

The owner grants editor/viewer membership per collection; other collections are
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

Provider adapters run inside the core service because a normal metadata lookup
is lightweight. They use explicit per-provider settings, timeouts, rate limits,
and a user-initiated refresh. Providers are never queried while an item is
saved unless the user asks for a lookup.

The initial adapters are:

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

Core background tasks are stored in SQLite and processed by a bounded in-process
worker. Initial task kinds are thumbnail generation, archive generation, and
optional catalogue refresh. Each task is idempotent, records a bounded error,
and can be retried from the UI. Long work reports progress without keeping an
HTTP request open.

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
| Runtime | Go | One small, cross-platform native service that fits Basaltwater's service model. |
| UI | Compiled TypeScript web UI embedded in the binary | Responsive camera/photo workflows with no Node runtime. |
| Database | SQLite | Simple recovery, low operational cost, and enough concurrency for small installations. |
| Search | SQLite FTS | Avoids an external search service. |
| Image storage | Filesystem plus database metadata | Originals remain independently inspectable and backup-friendly. |
| Base deployment | Native Basaltwater service | Systemd, TLS, persistent-state isolation, health checks, and managed backup integration. |
| Optional deployment | Docker Compose | Accessible for users who do not use Basaltwater. |

The core should publish amd64 and arm64 binaries. The enhanced profile may have
a narrower supported architecture matrix because its inference dependencies are
substantially heavier.
