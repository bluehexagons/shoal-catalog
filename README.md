# Shoal Catalog

A private, self-hosted catalogue for physical collectibles. One owner can organize collections and storage locations, record cards, video games, and other items with category-specific details, manage inventory and listing drafts, record sales, attach private JPEG/PNG photos, and export listing packets.

Licensed under [Apache 2.0](LICENSE).

## Run locally

Requires Go 1.27.3 and Node.js 24.22.1+ within 24.x (LTS) or 26.12.1+ within 26.x (Current). The web build is served as static files by the Go service; Node is not needed at runtime.

```bash
npm ci --prefix frontend
npm run check --prefix frontend
npm test --prefix frontend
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

Archiving an item hides it from current inventory while preserving its photos,
notes, sales, and history. In **Inventory & listings**, set **Records** to
**Archived items**, open the item, and select **Restore item** to return it to
its collection. Restoring preserves remaining stock and sale records; ended
listings stay ended. Archived items can be inspected and their original photos
downloaded, but must be restored before editing or recording a new sale.

Each item's drawer includes a paginated **Activity history** with additions,
edits, location moves, photo uploads, listing changes, sales, archives, and
restores. History is retained in full archives and archive imports.

The Account & preferences screen offers username and password changes, light/dark/auto themes, archive download, and archive import. Import validates a Shoal Catalog ZIP and adds its collections, items, history, and photos to the current account. It does not replace the current account or records; importing the same archive twice adds duplicates. Uploads are limited to 1 GB and 4 GB expanded. An archive contains a consistent SQLite snapshot and every referenced original photo and receipt. Keep it private because it contains password hashes.

To replace all data from an archive instead, stop the service and run:

```bash
DATA_DIR=/absolute/path/to/data ./bin/shoal-catalog restore /path/to/archive.zip
```

Restore verifies checksums, database integrity, and media references before an atomic directory switch. The previous data directory remains beside the restored one as `data.before-restore-TIMESTAMP` for rollback. Restore currently requires Linux with `renameat2` support and enough space for staging and the retained directory.

## Inventory and listing packets

Both collection views and inventory results use pages of 50 items with total counts and previous/next controls. Collection search includes titles, SKUs, notes, types, and item details.

The Inventory & listings screen searches all collections by title, SKU, notes, type, tags, or item detail and filters by collection, storage location (including unassigned items), type, item status, and listing state. Each search word must match, but words may appear in different fields. Choose full-text search for indexed word-prefix matching, or use the tag filter for an exact tag. Edit tags in an item’s drawer; split copies inherit them and saved views can include the search mode and tag. Collection and inventory views can sort by date, title, set/card number, asking price, or location. Price sorting groups currencies and puts unset prices last. Results are paginated. Each item can have a SKU, exact-cent acquisition cost and asking price, and a listing draft with title, description, price, channel, state, and selected photos. Supported currencies are USD, CAD, EUR, GBP, AUD, and NZD; amounts are recorded without exchange conversion. Marking a listing posted is a local record, not an online publication. Marking its item sold or traded ends a posted listing.

The item drawer records sales with units, gross price, fees, shipping paid, optional cost basis, channel, and private notes. A sale reduces remaining quantity; selling the last unit marks the item sold and ends its listing. Gross and cost basis apply to the units in that sale, while an item's acquisition cost applies to the whole item or lot. The result shown is net proceeds minus the entered cost basis; it is not a tax or accounting report. Sale records are immutable and included in private archives. Use **Reverse sale** with a reason to restore stock once while retaining the original amounts and reversal history. Ended listings stay ended; later item edits count only unreversed sales. A failed network response can be retried without recording the same sale twice.

Use **Add copy or variant** in an item's drawer to create a related entry. It carries over shared identity fields such as set and card number, while condition, photos, notes, grade, location, SKU, and prices start fresh. Edit print run, edition, finish, or other variant details on each copy. Related entries remain separate inventory records and can be opened from each other's drawer. Sales and related copies use Previous/Next controls in groups of 50, so older records remain accessible.

Download the listing packet from the item drawer. It contains only listing text and selected photos re-encoded to remove camera metadata; JPEG orientation and manual display rotation are applied before export. Item notes, SKU, and acquisition cost are excluded. The separate original-photo download retains the source bytes and may retain private metadata.

## Entry and organization tools

Use **Manage collection & locations** inside a collection to edit its name and description or rename storage locations. Locations used by current or archived items cannot be removed. Removing an empty location preserves readable names in movement history. Item photos support cover selection, ordering, display rotation, and removal, while original downloads retain their uploaded bytes.

Locations can be nested, for example a pocket inside a binder page. Create a
location inside another from the item form, or change its parent in collection
management. Inventory filters include items in child locations. Empty locations
can be removed after moving any children; movement history keeps the earlier path when a location or ancestor is renamed, moved, or removed. Full archives retain the hierarchy.

Use **Custom collection fields** in a collection to define text, number, date, yes/no, URL, and choice fields. Edit values in each item’s drawer; inventory search includes their values. Field types and choice lists remain fixed, while fields can be renamed or retired without losing values. Split copies inherit their values.

Item forms support reusable entry templates and **Save and add another**. Select current inventory records to review and apply a bulk status/location change atomically. Unsaved forms warn before dismissal or navigation; interrupted item and listing drafts can be recovered from browser session storage in the same tab. Explicit discard and sign-out clear recovered drafts.

**Import & export** supports CSV and Shoal items JSON. CSV imports offer column mapping, row previews, validation, duplicate skipping or deliberate copies, and retry-safe commits. If an import response is lost, use **Retry pending import** to confirm that same batch before starting another. New location names are created in the destination collection. Filtered inventory exports are available as CSV and JSON and include location paths, tags, and populated custom fields (CSV uses JSON arrays in the locationPath, tags, and customFields columns). Import checks field types and choices against the destination before committing. For a partially disposed lot, exported cost is allocated to the remaining quantity; full archives preserve complete cost and transaction history. Full archives also preserve definitions without values. Record interchange excludes photos and transaction history; use full archives for complete backups. See the [private testing guide](docs/PRIVATE_TESTING.md) for workflows, migration notes, and interchange limits.

## Trades

Use **Trades** to record given inventory, newly received items, and an optional cash adjustment as one transaction. Each outgoing line captures the available quantity shown when selected; if stock changes, review the trade and try again. Received items start with unknown cost unless you enter a recorded cost, and cash is not allocated automatically. A retry after an interrupted response uses the same trade ID, avoiding duplicate stock changes.

A trade can be reversed once with a reason. Given quantities return to stock and received item records are archived. Reversal requires all received units to be available and outgoing stock to be consistent; reverse later sales or trades and restore archived records first. Returned records cannot be restored after reversal. Ended listings stay ended. Full archives retain trade history and support reversal after archive import.

## Current scope

The current app supports a single owner and manual cataloguing. Card and game detail fields are stored as searchable text. Collaborator roles, provider lookups, and marketplace publishing are also planned. Record a separate item for each distinct physical copy; use quantity for interchangeable units. The design documents in [docs](docs/README.md) describe the longer-term contracts and roadmap.

### Photo batches and saved views

In an item's Photos section, choose several JPEG/PNG files or use the phone's
front/back capture controls, review the pending photos, then upload the batch.
A batch contains up to 20 photos (10 MB each, 100 MB total) and attaches all
photos together after validation. Each item supports up to 1,000 photos.
Browsing uses cached thumbnails bounded to
320 pixels; original downloads retain the uploaded bytes.

Inventory includes saved filter views and work queues for missing photos,
asking prices, or storage locations. Saved views belong to the signed-in owner
and retain search, sorting, and all inventory filters across devices. Views that
refer to a deleted collection or location continue matching no records, including
after archive import; their filters display an unavailable reference.

### Printing and the sales ledger

Select up to 200 inventory records and choose **Prepare labels / pick list**.
Print item labels (title, SKU or ID, location, authenticated QR link), labels
for their assigned locations, or a checklist grouped by collection and location.
Label width and minimum height are configurable in millimetres; choose matching
paper and margins in the browser print dialog and print at 100% scale. Item
drawers also offer printing. Set `PUBLIC_URL` to your reachable HTTPS origin
before printing QR codes for use on another device. QR codes grant no access;
scanning one still requires signing in.

**Sales ledger** includes sales from current and archived records. Filter by
inclusive UTC dates, channel, or reversal state, and export the filtered ledger
as CSV with integer minor-unit amounts. Currency totals exclude reversed sales.
Unknown costs remain blank in CSV and visibly unknown in the ledger; the result
subtotal covers only sales with recorded cost basis. Original reversed amounts
and reasons stay visible for review.


### Purchases, lot splitting, and duplicate review

Use **Purchases** to record a date, source/seller, currency, optional total, and
private notes. Attach original PDF/JPEG/PNG receipts (up to 10 MB each). Select
up to 200 inventory records and choose **Link selection to a purchase** to create
one purchase for the selection or link it to an existing purchase. Each item
belongs to at most one purchase. Item drawers show their purchase records.

Optional cost allocation distributes a purchase total by original item quantity,
keeping the exact total in minor units. Allocation requires matching currencies,
unknown existing costs, and source records that have not already been split.
Without allocation, purchase totals and item costs remain independently recorded.
Purchase records are immutable; additional items and receipts can be attached.

**Split interchangeable lot** in the item drawer creates up to 200 individual
copies at once. Available stock transfers to the copies, while original quantity,
photos, sales, and history stay on the source. Related copies link back to the
source and inherit its purchase link, identity, condition, notes, and location.
Each new copy has quantity one and starts without photos, SKU, asking price, or
listing. Known cost is allocated proportionally, with rounding cents retained
exactly; unknown cost stays unknown. A fully split source is archived and its
history remains accessible. Splitting ends ready/posted source listings. Failed
responses can be retried with the same request without duplicating purchases or
split copies; the retry is retained while the form remains open.

**Duplicate review** compares current records within each collection using title
and type, SKU, or set/card number. Review photos and details side by side, then
mark intentional physical copies. Those pairs leave the review queue and can be
returned using **Intentional copies**. Related families already represent known
copies and are excluded. Open a record to edit or archive a mistaken duplicate;
review decisions never merge or delete records automatically.

Full archives preserve receipts, purchases, split links, duplicate decisions, and
saved views. Archive import remaps their references and gives imported saved
views distinct names. CSV/JSON inventory interchange remains a record export;
use a full archive to preserve provenance and transaction history.
