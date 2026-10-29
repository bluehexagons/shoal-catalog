# Delivery roadmap

The [first usable release](../README.md) covers a single-owner manual catalogue
with photos, card/game detail fields, account preferences, basic inventory and
listing packets, and archive export, add-copy import, and offline restore. The remaining bullets are design targets,
not a claim that each phase is complete.

## Current priority: private hands-on use

As of 2026-10-28, release packaging, production deployment, and public-release work
are deferred until the owner has tested the catalogue and used it with a real
collection. Prioritize comfortable manual entry, reversible archive actions,
visible activity history, and fixes from that trial. Photo management, collection/location editing, session draft recovery, entry templates, save-and-add, bulk updates, mapped CSV/JSON interchange, sale reversals, and location/sort browsing are implemented; hands-on validation is the next priority. The release and deployment
milestones below remain future targets. Batch/front-back photo entry, bounded thumbnails, saved inventory views and missing-data queues, labels/pick lists, a sales ledger, purchase/receipt records, safe lot splitting, and intentional-duplicate review are also implemented.

## Phase 0: executable contracts

Before building screens, establish the durable parts that are costly to change:

- repository and Apache 2.0 license (chosen); release packaging remains;
- archive manifest and export versioning policy;
- SQLite migration policy and data-directory layout;
- local bootstrap/authentication design;
- validated Basaltwater manifest, embedded-UI build, `/healthz`, and `/readyz` contract;
- threat model for private images and external provider disclosure.

**Exit condition:** a blank service deploys through Basaltwater, owns a durable
data directory, and can create/validate an empty full archive.

## Phase 1: private collection core

- Collections, built-in/custom item types, locations, and owned items.
- Local accounts, collection memberships, session revocation, and owner recovery.
- Individual and lot tracking modes, quantity-preserving splits, and basic statuses
  (related copies and stock/cost-preserving splits exist; explicit tracking modes remain).
- Photo/attachment ingest, derivative generation, and authenticated media
  access.
- Search, filters, SQLite FTS, and basic activity timeline (paginated item history
  and archived-item recovery are implemented; FTS remains).
- JSON/CSV import/export with repeat detection, plus full archive backup and restore.

**Exit condition:** a user can catalogue a manual Pokémon item with multiple
photos, place it in a binder or box, move it, back up the installation, and
restore it on a clean instance. Full-archive add-copy import is available now;
CSV/JSON record imports now provide previews, mappings, duplicate checks, and retry-safe commits. Full-archive imports deliberately add copies.
Verify that an unassigned user cannot access collection records, media, search,
or exports; concurrent uploads yield a consistent backup; corrupt archives leave
active data intact; and an interrupted restore can recover. Repeated imports must
report conflicts without silently duplicating records.

## Phase 2: card-aware enrichment

- Optional TCGdex Pokémon and YGOPRODeck Yu-Gi-Oh! adapters.
- Candidate search, accepted metadata snapshots, provider attribution, and
  adapter health/errors.
- Card-specific fields, grades/certification, sealed product, and bulk add.
- Import mappings for common personal spreadsheets.

**Exit condition:** a user can create a physical card copy from an adapter
search, correct its copy-specific fields, and still use it after disabling the
adapter.

## Phase 3: sale and trade preparation

- Sale/trade status transitions and availability filters (basic statuses,
  inventory filtering, and sale finalization exist; trade finalization remains).
- Listing drafts, selected listing images, and exportable listing packets
  (one draft per item and metadata-stripped packet are implemented).
- Acquisition, sale, trade, costs/fees, and realized outcome history (per-item
  sale history with gross, fees, shipping, optional cost basis, and audited reversals exists;
  purchase records, receipts, and a collection-wide sales ledger exist; trade records remain).
- Print-friendly item/location QR labels and location-grouped pick lists (implemented).

**Exit condition:** a user can prepare a card for a marketplace or in-person
sale, retain its private history, and record the eventual outcome without a
marketplace integration.
Verify that listing packets exclude private fields and image metadata, and that
retrying transaction finalization does not duplicate a sale or trade.

## Phase 4: enhanced local recognition

- Optional OCR sidecar, installation profile, and scoped job interface.
- Candidate-review UI, confidence reporting, retry/cancel behavior.
- Optional card-image recognition only after representative test sets and a
  documented false-match policy exist.

**Exit condition:** disabling or losing the enhanced worker leaves all core
collection, image, backup, and export workflows fully functional.

## Later, only when justified

- Read-only public shares with explicit collection/item/media scope.
- OIDC and richer collaborator permissions.
- Price providers with source/freshness/currency disclosure.
- Marketplace exports tailored to particular platforms, then optional direct
  integrations.
- Barcode and grading-certificate lookup adapters.

## Review findings incorporated into this plan

The initial direction had several risks that are now explicit requirements:

| Risk | Decision |
| --- | --- |
| A card-only model excludes merchandise and future categories. | Manual/custom items and typed custom fields are first-class. |
| Quantity records lose the context of unique cards. | Individual-copy tracking is default; lots are explicit and splittable. |
| SQLite-only backups omit photos. | A versioned full archive includes database and originals. |
| External catalogues can disappear or have restrictive media policies. | Adapters are optional, snapshots are local, and no provider catalogue/artwork ships with the app. |
| OCR makes a simple install costly and privacy-sensitive. | Recognition is an isolated optional worker that only proposes candidates. |
| A deployment-time SQLite backup does not protect media. | Basaltwater deployment backups and Shoal Catalog recovery archives have distinct roles. |
| Seller integrations dominate the roadmap. | Listing packets come before marketplace APIs. |
| Generic fields become unsearchable or require an unwieldy schema. | Core behavioral fields are columns; validated typed custom data is JSON. |

## Questions to validate with real use

- Which physical-location layouts matter most: binder pockets, boxes/dividers,
  graded-card cases, shelves, or all of them?
- What spreadsheet columns and photo naming conventions exist in the initial
  collection?
- Is per-copy cost/provenance required for every card, or only selected items?
- Which listing destinations need a tailored export format after generic
  listing packets prove useful?
- Does local OCR reliably extract Yu-Gi-Oh! passcodes and Pokémon set/number
  fields from typical phone photos, or should the first enhanced feature be
  assisted crop/rotation instead?
