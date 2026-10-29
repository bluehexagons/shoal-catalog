# Data model

## Core distinction

```text
Collection
  └── Owned item (individual copy or explicit lot)
        ├── Optional catalogue reference (provider-backed)
        └── Media, location, and history
```

An owned item is the system's primary unit. Every item that can be moved,
photographed, listed, sold, traded, or graded has its own owned-item record.
This prevents a quantity-only record from losing the history of a valuable or
visually distinct copy.

## Entities

| Entity | Responsibility | Important fields |
| --- | --- | --- |
| `user` | Local account and installation ownership. | ID, username, password hash, owner flag, disabled time. |
| `collection` | A private logical grouping. | ID, name, description, currency/locale, timezone, owner. |
| `collection_member` | Explicit collaborator access. | collection ID, user ID, editor/viewer role. |
| `item_type` | Built-in or user-defined schema template. | ID, collection scope, name, field definitions. |
| `catalogue_reference` | Cached reference from a provider, never the source of ownership. | provider, provider ID, captured metadata JSON, imported time, attribution. |
| `owned_item` | A unique physical copy or a tracked lot. | ID, collection, item type, reference, title snapshot, status, condition, location, custom data. |
| `location` | A collection-scoped physical storage tree. | ID, collection ID, parent ID, kind, label, capacity/slot metadata. |
| `media_asset` | An item's logical use of an uploaded original. | ID, owned-item ID, object checksum, kind, caption, sort order, private/listing visibility. |
| `listing_draft` | A reusable, unpublished sale/trade packet. | ID, collection ID, title, description, currency, price, selected media, state. |
| `listing_item` | Items included in a draft. | listing ID, owned-item ID, quantity. |
| `transaction` | Acquisition, sale, trade, or adjustment. | ID, collection ID, type, amount, currency, fees, shipping, counterparty reference, occurred time. |
| `transaction_item` | Items exchanged in a transaction. | transaction ID, owned-item ID, quantity, incoming/outgoing direction. |
| `event` | Append-only user-visible history. | event type, actor, occurred time, entity ID, structured detail. |

`owned_item` includes a `tracking_mode`:

- `individual` is the default. It represents one physically distinct copy.
- `lot` represents interchangeable units stored and sold together. A lot may
  later be split into individual records without losing its source history.

Quantity is a positive integer (exactly one for individuals), except that an
archived, fully split lot has zero remaining units. A split atomically
reduces the source remaining stock and creates child records with a source-item
link and history event. The original source quantity stays unchanged; a fully
split source is archived. Split before moving or
disposing of only part of a lot. Splits preserve total quantity and any allocated
cost; unknown cost remains unknown. Finalizing a transaction updates item status
and history atomically and is safe to retry without duplicate outcomes. The
current sale workflow records immutable per-item sales and keeps original
quantity separate from remaining quantity. A client-supplied sale ID prevents
duplicate stock consumption on retry. A full sale sets remaining quantity to
zero and ends the listing; manual sold/traded status can also set remaining
quantity to zero without creating a sale record. Purchases now record date,
source, currency, total, receipts, and item membership.
Splits retain source history and allocate known cost exactly; the source cost
becomes the retained share. Current stock is original quantity minus unreversed
sales and transferred units. Trade transactions remain future work. The current
copy workflow
groups related items under a family ID while keeping each copy's condition,
photos, notes, grade, inventory, and sales separate. A copied draft starts with
shared identity details; the owner can change print run, edition, and variant
fields before saving it.

## Invariants

1. An `owned_item` belongs to exactly one collection and has at most one active
   location.
2. A location move creates an event; changing the current location does not
   erase previous locations.
3. Deleting an item is a soft archive action. It preserves events and media
   references until a deliberate permanent-purge workflow is introduced. The
   current owner can browse archived inventory and restore individual items.
   Restore only clears the archive flag and records one event; retrying it is
   safe and does not reopen ended listings or change stock/sales.
4. A media asset is not deleted merely because an image derivative is rebuilt.
   Original files are immutable after ingest.
5. A catalogue refresh never overwrites user-entered title, fields, photos,
   condition, cost, grade, or history.
6. A finalized sale or trade does not destroy the item. It changes its status
   and records a transaction/event.
7. Currency values always retain their ISO currency code. The application does
   not silently convert or total unlike currencies.
8. Instants are stored in UTC; display uses an explicit user or collection IANA
   timezone. Date-only fields remain dates; locale controls formatting.
9. Amounts use exact decimal or integer minor-unit storage, never binary floats;
   missing amounts are distinct from zero.
10. Locations are acyclic. Location parents, item types (except built-ins),
    listing items/media, and transaction items must belong to the same collection
    as their parent record. Enforce foreign keys and these scope checks on writes.

## Flexible fields without an unbounded schema

Core fields that drive behavior, such as status, condition, location, and
dates, receive normal database columns. User-defined typed fields are stored
in a validated JSON object on `owned_item`.

An item type defines each custom field's stable key, label, type, required
state, and optional select choices. Supported initial types are text, number,
date, boolean, URL, and select. This avoids a complex entity-attribute-value
model while retaining arbitrary collectible metadata. Frequently filtered
custom fields can later receive generated SQLite indexes only after real use
demands it.

Collection-level fields apply to every item type in that collection. Field keys
must be unique across collection and type definitions. Renaming a label preserves
the key; incompatible type changes require a validated migration. Retiring a
field preserves existing values and exportability.

## Images and attachments

The current release keeps immutable originals and builds selected listing photos
on demand by decoding and re-encoding JPEG/PNG files. This removes camera metadata
and applies JPEG orientation and manual rotation before packet download. Photo
order and cover selection are stored per attachment. Display views and browsing
thumbnails (bounded to 320 pixels) are cached under `DATA_DIR/cache/photos/`;
this cache is recreatable and excluded from archives.
Batches attach up to 20 validated originals atomically. Receipt attachments
support private PDF/JPEG/PNG originals. Captions and media visibility settings
remain future work.

Original uploads live below `DATA_DIR/objects/` using a SHA-256 content address,
for example `objects/ab/cd/<sha256>`. The database stores logical media records
so one byte-identical source image can be used by more than one item while each
usage retains its own caption, ordering, and context.

Display derivatives use the recreatable cache. Metadata-stripped listing copies
are generated within listing packets on demand. Neither is treated as the
authoritative original. Item photos support JPEG and PNG; receipts also support
PDF. Additional formats such as WebP and HEIC remain future work. Unsupported
formats fail before an item is changed.

Upload processing must:

- enforce configurable file-count and size limits;
- inspect content rather than trust a filename or MIME header;
- record checksum, original filename, media type, dimensions, and capture time
  when available;
- preserve original EXIF privately unless the user opts to strip it before
  checksumming and storing the immutable object;
- generate derivatives asynchronously without blocking the save operation.

Publish and sync an original before committing its database reference. A failed
commit may leave an unreferenced object, never a reference to a partial file.
Listing packets use metadata-stripped derivatives and fail clearly if those are
unavailable; they must never fall back to private originals.

## Catalogue adapters

A catalogue adapter returns candidates and an explicit snapshot for the user to
accept. It must declare its provider name, source URL/identifier, attribution,
data freshness, and whether any media may be cached. Adapter output is stored
as a versioned snapshot on `catalogue_reference`; raw provider responses can be
discarded after normalization unless needed for attribution or debugging.

Adapters are optional configuration. A user can disable one, continue using
already imported records, and create manual records at all times.

## Interoperable import/export

Versioned JSON carries the complete collection-data relationships. CSV uses a
documented table bundle with stable IDs; arbitrary spreadsheets require explicit
column mappings. Imports validate types, references, quantities, and collection
scope before a preview and explicit commit. Report row errors; invalid imports
make no changes. Import IDs support repeat detection, and existing records are
never overwritten without an explicit conflict choice. Referenced media must be
supplied locally or reported missing before commit; imports never create dangling
media references or automatically fetch URLs.

These exports exclude accounts and credentials but can contain private notes,
costs, and counterparties. Listing packets are a separate, explicitly selected
subset intended for sharing.

## Full archive format

The current UI can import a full archive as additional collections. This
validated recovery-data path assigns new IDs and preserves item history and
photos, but it does not deduplicate repeat imports. JSON/CSV interoperability
imports described above are separate planned workflows with stable-ID conflict
handling.

A complete export is a portable `cardhoard-archive-v1` ZIP or tar archive:

```text
manifest.json             # archive version, schema version, checksums
database.sqlite           # consistent SQLite backup, never a live file copy
objects/<sha-prefix>/...  # original photos and attachments
derivatives/<sha-prefix>/ # optional recreatable previews/listing copies
README.txt                # recovery instructions and export time
```

The manifest includes hashes for every payload entry (excluding itself), archive
creation time, source application/schema versions, and a list of omitted optional
derivatives. The
manifest itself contains no password hashes, sessions, OAuth tokens, or server
secrets. The SQLite recovery copy necessarily retains local user and password-
hash records and accepted catalogue snapshots. Remove sessions, bootstrap/reset
verifiers, and queued jobs from the backup copy, never from the live database.
Rebuild/compact that copy so deleted secrets do not remain in free pages; exclude
its journal/WAL files. Recovery archives are therefore private, sensitive backups.

JSON and CSV exports are separate interoperability features. They are
sanitized collection-data exports: they exclude user accounts, password hashes,
sessions, and external credentials while including stable IDs, reference
provenance, custom-field definitions, and enough relation information to
reconstruct locations and owned items outside Shoal Catalog.
