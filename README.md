# Shoal Catalog

A private, self-hosted catalogue for physical collectibles. One owner can organize collections and storage locations, record cards, video games, and other items with category-specific details, manage inventory and listing drafts, attach private JPEG/PNG photos, and export listing packets.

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

## Inventory and listing packets

The Inventory & listings screen searches all collections by title, SKU, or item detail and filters by collection, type, item status, and listing state. Results are paginated. Each item can have a SKU, exact-cent acquisition cost and asking price, and a listing draft with title, description, price, channel, state, and selected photos. Supported currencies are USD, CAD, EUR, GBP, AUD, and NZD; amounts are recorded without exchange conversion. Marking a listing posted is a local record, not an online publication. Marking its item sold or traded ends a posted listing.

Download the listing packet from the item drawer. It contains only listing text and selected photos re-encoded to remove camera metadata; JPEG orientation is applied before export. Item notes, SKU, and acquisition cost are excluded. The separate original-photo download retains the source bytes and may retain private metadata.

## Current scope

This release supports a single owner and manual cataloguing. Card and game detail fields are stored as searchable text; user-defined field schemas and typed validation are still future work. Collaborator roles, provider lookups, JSON/CSV interchange, reusable image derivatives, marketplace publishing, and transaction accounting are also planned. Status and quantity are basic item fields; record a separate item for each distinct physical copy. The design documents in [docs](docs/README.md) describe the longer-term contracts and roadmap.
