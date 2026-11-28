# Shoal Catalog

Shoal Catalog is a self-hosted catalogue for physical collectibles. Organize
cards, games, and other items in collections and nested storage locations. Keep
item photos, notes, and transaction history on your own machine.

- Search and filter inventory using tags, custom fields, and saved views.
- Track quantities, purchases, sales, trades, and related physical copies.
- Prepare listing packets with selected photos stripped of camera metadata.
- Print location labels, item labels with authenticated QR links, and pick lists.
- Exchange inventory as CSV or JSON and back up records and original media in
  full archives.

The app supports one owner and manual cataloguing. It runs as a single Go service
with a local SQLite database and media directory. The offline browser edition
runs from static hosting and keeps each catalog in its browser profile.

## Run locally

Build on Linux with Go 1.27.4 or newer and Node.js 24.22.3+ within 24.x or
26.13.1+ within 26.x. The Go service serves the compiled frontend, so the running
service only needs the binary and built web assets.

```bash
npm ci --prefix frontend
npm run build --prefix frontend
go build -o bin/shoal-catalog ./cmd/server

install -d -m 700 data
if [ ! -s bootstrap-token ]; then
  (umask 077; openssl rand -hex 32 > bootstrap-token)
fi
DATA_DIR="$PWD/data" BOOTSTRAP_TOKEN_FILE="$PWD/bootstrap-token" ./bin/shoal-catalog
```

Open [Shoal Catalog on localhost](http://127.0.0.1:8080/) and create the owner
with the token stored in `bootstrap-token`. For an existing installation,
sign in with the owner account. Setup closes after the owner is created.
You can omit `BOOTSTRAP_TOKEN_FILE` on subsequent starts.

See the [deployment guide](docs/DEPLOYMENT.md) for HTTPS, durable storage,
upgrades, backups, and owner password recovery.

## Offline browser edition

Open the [offline browser edition on GitHub Pages](https://bluehexagons.github.io/shoal-catalog/)
while connected and wait for **Ready to reopen offline**. You can then use the
same URL without an internet connection.

To host your own copy, build with `scripts/build-offline.sh` and serve
`bin/pages` over HTTPS or on localhost. See the [offline guide](docs/OFFLINE.md)
for storage, backups, local testing, and publishing.

## Development

Run these checks from the repository root after installing the frontend dependencies.

```bash
go vet ./...
go test -race ./...
npm run check --prefix frontend
npm test --prefix frontend
```

For frontend hot reload, run `npm run dev --prefix frontend` with the Go service
listening on its default loopback address. Open the Vite URL shown in the
terminal. Vite forwards API requests to the Go service.

## Documentation

- [User guide](docs/USER_GUIDE.md) for inventory, entry, listing, and recovery workflows.
- [Deployment and recovery](docs/DEPLOYMENT.md) for operators.
- [Project documentation](docs/README.md) for architecture, data model, and roadmap.

Licensed under [Apache 2.0](LICENSE).
