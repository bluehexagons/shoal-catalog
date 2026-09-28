# Product direction

## Purpose

Shoal Catalog is a private catalogue for physical collectibles. It helps a person
answer practical questions such as:

- What do I own, and where is this exact copy?
- What did I pay for it, what condition is it in, and what happened to it?
- Which photos and notes should accompany it when I trade or sell it?
- Can I move the complete collection to another machine without depending on a
  vendor?

It is not a marketplace, a full POS system, or an accounting product.

## Primary users

### Collector who occasionally sells or trades

This is the initial user. They keep individual cards and merchandise in
binders, boxes, shelves, or graded slabs. They need original photos,
provenance, condition, location, and a convenient way to prepare a listing or
trade record.

### Small household or hobby partnership

They share one server but need clear ownership, access controls, and a record
of who changed or moved an item. They do not need enterprise multi-tenancy or
retail checkout in the first release.

## Principles

1. **Own the data.** An installation can operate indefinitely without a hosted
   Shoal Catalog account. A complete backup includes structured data and original
   media.
2. **The exact physical item matters.** A card printing and an owned copy are
   different things. A PSA-graded copy, an autographed copy, and an ordinary
   copy may all be related to the same catalogue reference but have independent
   photos, condition, value, and history.
3. **Manual entry is never a fallback.** A user can catalogue an arbitrary
   plush, figure, sealed product, or one-off item without waiting for a data
   provider or model to recognize it.
4. **Automation proposes; a person commits.** Catalogue search, OCR, and image
   recognition produce reviewable suggestions. They never silently alter a
   collection record.
5. **Small installs stay small.** The regular installation must remain useful
   without a large card-image corpus, vision model, background queue, or
   external key.
6. **Private by default.** Collections and photos are private. Access for local
   collaborators is explicitly granted per collection; public sharing is deferred.

## Initial workflows

### Add a unique item

1. Choose a collection and item type, such as `Merchandise` or `Trading card`.
2. Take or upload photos.
3. Enter a title, condition, physical location, and any relevant details.
4. Add optional acquisition, provenance, grade/certification, and notes.
5. Save the physical copy and its initial history event.

### Add a known card

1. Search an enabled Pokémon or Yu-Gi-Oh! catalogue adapter.
2. Review the selected printing, then create an owned physical copy from it.
3. Record the actual condition, language, grade, location, photos, and cost.
4. Correct or detach catalogue fields when the upstream reference is incomplete
   or wrong for that copy.

### Prepare a sale or trade

1. Mark a physical copy as available and select its listing photos.
2. Write a title, description, asking price, and private handling notes.
3. Export a reviewable listing packet: text/CSV and selected image files with
   EXIF/location metadata removed. Private notes and unselected media are excluded.
4. After a sale or trade, record the counterparty reference, fees, shipping,
   outcome, and date; then change the copy's status.

Shoal Catalog deliberately does not publish a listing to a marketplace in the
initial product. A reliable listing packet is useful even when the user sells
locally, at a show, in a Discord community, or on a marketplace with no usable
API.

## Item types and custom fields

Built-in item types provide useful defaults:

- `Trading card`: game, set, collector number, language, finish, rarity,
  condition, grading information.
- `Graded card`: trading-card fields plus grading company, grade, and
  certification number.
- `Sealed product`: product name, release, package type, quantity, and lot.
- `Merchandise`: maker, series, dimensions, barcode, and condition.
- `Video game`: platform, region, edition, publisher, release year,
  completeness, and serial or product code.
- `Custom`: a user-defined set of typed fields.

Users can add typed custom fields to a collection or item type. Examples
include `artist`, `autograph`, `event received`, `serial number`, or `figure
scale`. The application ships no assumption that every collectible has a set
number, market price, or barcode.

## Deliberate first-release exclusions

- Marketplace publishing, inventory synchronization, and scraping prices.
- Point-of-sale, tax reporting, invoices, and formal accounting.
- Public collection pages, social features, and automatic buyer messaging.
- A bundled universal catalogue or bundled third-party artwork.
- Fully automatic recognition that changes records without review.
- Enterprise features such as organizations, per-field permissions, SAML, and
  warehouse workflows.

These exclusions protect the lightweight, private core. They can be added only
when the underlying data and recovery contracts are proven.
