# Shoal Catalog — project overview

## Summary

Shoal Catalog is a planned free, open-source, self-hostable application for recording,
organizing, and managing physical collectibles. It is for people who want a
catalogue they control themselves: their collection records, item-specific
photographs, notes, and history stay on infrastructure they own or administer.

The project starts from the needs of a collector who also sells and trades:
individually owned trading cards and collectible merchandise need more than a
name and a quantity. Each physical item may have its own condition, images,
purchase or trade history, location, provenance, and eventual sale outcome.

The initial personal focus is Yu-Gi-Oh! cards, Pokémon cards, and Pokémon or
similar collectible merchandise. The product itself is not restricted to those
categories. A user must be able to catalogue an arbitrary object manually, even
when no external database, barcode, or recognition model knows what it is.

Shoal Catalog does not require a hosted account, a vendor-operated service, or
an eBay connection. It helps prepare information and photos for a sale or trade;
the user remains in control of where and how they publish a listing.

## Intended users and use cases

### Personal collectors

- Keep a searchable record of individual cards, figures, plush, sealed
  products, and other physical items.
- Store multiple photographs and item-specific notes, including historical or
  provenance context.
- Record condition, language, edition, grading details, acquisition details,
  and current storage location when those fields are relevant.
- Find an item later by its identity, custom details, status, or physical
  location.
- Export and back up the complete collection—including original media—without
  depending on a hosted account.

### Collectors who sell or trade

- Mark particular items as available, reserved, sold, traded, or otherwise no
  longer held.
- Select the photographs and details appropriate for a specific listing.
- Prepare a reviewable listing packet that can be copied or uploaded to eBay,
  another marketplace, a show, or a local/community sale.
- Preserve acquisition, sale, trade, fee, and item-history details privately.

### Small hobby sellers and shared households

- Track a modest inventory of unique items without adopting a full retail or
  warehouse-management system.
- Share an installation among a small number of trusted people, with basic
  roles and a record of important changes.
- Keep stock locations understandable across binders, boxes, shelves, display
  cases, and similar storage.

## Goals

1. **Put the owner in control.** Keep the application useful without a hosted
   service. Make user-authored data and original photos portable and recoverable.
2. **Represent the actual object.** Distinguish a catalogue description of a
   card or product from the particular physical copy the user owns.
3. **Support arbitrary collectibles.** Provide useful defaults for cards and
   other common categories while retaining manual entry and typed custom fields
   for everything else.
4. **Make individual records practical.** Make it straightforward to add
   photos, notes, condition, provenance, acquisition details, and location to
   one physical item.
5. **Stay lightweight.** Keep the normal installation small, inexpensive, and
   operable on modest self-hosted hardware.
6. **Make exit and recovery credible.** Treat full backups, restore, and
   interoperable exports as core product features rather than later extras.
7. **Keep automation optional and accountable.** Search, OCR, or image
   recognition may suggest metadata, but the user reviews and accepts changes.
8. **Fit Basaltwater operations.** Make the primary deployment easy for
   Basaltwater to install, update, monitor, back up, and recover on Debian
   Linux.

## Product scope

### Core application

The lightweight core is expected to provide:

- Private collections, item categories, and flexible item details.
- Individual-copy tracking by default, with explicit support for interchangeable
  lots or quantities where appropriate.
- Item photographs and attachments, captions, and a distinction between
  private reference images and images selected for a sale listing.
- Search, filters, statuses, and physical storage locations.
- Item activity and optional acquisition, sale, and trade records.
- Draft listing information and portable listing packets; no marketplace
  account is required.
- Data import/export and full backup/restore covering both structured data and
  original media.
- Manual workflows that remain complete and usable when every external
  provider and optional enhancement is disabled.

### Optional enrichment

Card catalogue lookups, spreadsheet import helpers, OCR, and visual recognition
may reduce repetitive entry. These are optional enhancements, not authorities
over a user's records. They must be transparent about data sources, network
requests, confidence, and errors. Recognition results are suggestions that
require explicit review. Heavier vision/model dependencies may be offered as a
separate deployment profile or worker so they do not burden the standard
installation.

### Deployment and portability

The primary operating target is a **Basaltwater-managed installation on Debian
Linux**. The application should fit Basaltwater's service lifecycle and
conventions: a predictable release artifact, explicit persistent-data paths,
health/readiness checks, controlled configuration and secrets, and clear backup
and restore behavior.

The deployment is intended to be simple enough for a small host: one core
service, a local database, and a persistent media directory. The detailed
runtime and resource contract belongs in [Architecture](ARCHITECTURE.md) and
[Deployment and recovery](DEPLOYMENT.md). Basaltwater is the preferred
management layer, not a hosted dependency: application data should remain in
ordinary documented formats and durable paths so an operator can back it up,
inspect it, and migrate it independently.

## Out of scope for the initial product

- Operating a public marketplace or social network.
- Required eBay or other marketplace integration, listing synchronization, or
  automated price scraping.
- A full point-of-sale, invoicing, tax, or accounting suite.
- A bundled universal catalogue or redistribution of third-party card images.
- Requiring OCR, a GPU, a large model, an external API key, or a cloud account
  for ordinary cataloguing.
- Silently inventing item details or modifying the user's record based on an
  automated guess.
- Enterprise warehouse, multi-organization, or compliance features before
  there is a demonstrated need.

## Product intentions

Shoal Catalog should feel like a dependable personal tool, not a service that
extracts value from a collector's data. The owner should be able to understand
what is stored, where photographs live, how to make a complete backup, and how
to leave the application with their information intact.

The project will favor a small dependable core and clearly bounded optional
features over a large installation that assumes every user needs automation.
The first useful outcome is not a universal card scanner: it is a trustworthy
catalogue where a person can record any item, find it, document its story, and
prepare it for sale or trade when they choose.

## Current status

This document records the intended product, not the feature set of the current
release. The [root README](../README.md) lists implemented behavior and run
instructions. Technical choices elsewhere in `docs/` may still change. Product decisions
should be revised as the initial real collection is catalogued and deployment
is tested through Basaltwater on Debian Linux.
