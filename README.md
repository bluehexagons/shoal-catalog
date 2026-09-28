# Shoal Catalog

A private, self-hosted catalogue for physical collectibles. One owner can organize collections and storage locations, record cards, video games, and other items with category-specific details, search items, attach private JPEG/PNG photos, and download individual or bundled photos.

Licensed under [Apache 2.0](LICENSE).

## Run locally

Requires Go 1.27.1 and Node 24 or newer. The web build is served as static files by the Go service; Node is not needed at runtime.

```bash
npm ci --prefix frontend
npm run check --prefix frontend
npm run build --prefix frontend
go test ./...
go build -o bin/shoal-catalog ./cmd/server

mkdir -p data
openssl rand -hex 32 > data/bootstrap-token
chmod 600 data/bootstrap-token
DATA_DIR="$PWD/data" BOOTSTRAP_TOKEN_FILE="$PWD/data/bootstrap-token" WEB_DIR="$PWD/frontend/dist" ./bin/shoal-catalog
```

Open `http://127.0.0.1:8080/` and create the owner using the token in `data/bootstrap-token`. Keep that file private and present for service restarts; setup is closed once an owner exists. Later visits sign in with the chosen username and password; there is no default account. The service listens on loopback by default. For an HTTPS reverse proxy, set `PUBLIC_URL` to the external origin, keep `LISTEN_ADDR` on loopback, and set `TRUST_PROXY=loopback` only when the proxy is on the same host. Keep `DATA_DIR` on a local filesystem outside release directories.

For a Basaltwater VM, build first, then run `basaltwater-web preview start shoal-catalog --project "$PWD" --wait 30 --health /readyz -- ./scripts/preview.sh '{host}' '{port}'`. The managed preview uses private data under `~/.local/share/shoal-catalog-dev/` and creates a bootstrap token there. The configured owner can start it without sudo.

If the sole owner loses their password, stop the service and run `DATA_DIR=/absolute/path/to/data ./bin/shoal-catalog reset-owner-password` with the new password on standard input (12–256 characters). The command refuses to run while the data directory is in use and revokes existing sessions. Restart the service afterward. Do not put the password in a command argument or repository file.

## Recovery

The Account & preferences screen offers username and password changes, light/dark/auto themes, archive download, and archive import. Import validates a Shoal Catalog ZIP and adds its collections, items, history, and photos to the current account. It does not replace the current account or records; importing the same archive twice adds duplicates. Uploads are limited to 1 GB and 4 GB expanded. An archive contains a consistent SQLite snapshot and every referenced original photo. Keep it private because it contains password hashes.

To replace all data from an archive instead, stop the service and run:

```bash
DATA_DIR=/absolute/path/to/data ./bin/shoal-catalog restore /path/to/archive.zip
```

Restore verifies checksums, database integrity, and media references before an atomic directory switch. The previous data directory remains beside the restored one as `data.before-restore-TIMESTAMP` for rollback. Restore currently requires Linux with `renameat2` support and enough space for staging and the retained directory.

## Current scope

This release supports a single owner and manual cataloguing. Card and game detail fields are stored as searchable text; user-defined field schemas and typed validation are still future work. Collaborator roles, provider lookups, listing packets, JSON/CSV interchange, image derivatives, and transaction accounting are also planned. Status and quantity are basic item fields; record a separate item for each distinct physical copy. The design documents in [docs](docs/README.md) describe the longer-term contracts and roadmap.
