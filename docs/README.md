# Shoal Catalog documentation

Shoal Catalog is a lightweight, self-hosted catalogue for physical collectibles.
It is designed for people who want to control their collection data, original
photos, and history without making a hosted account or adopting a full retail
system.

The initial focus is Yu-Gi-Oh!, Pokémon cards, and Pokémon merchandise. The
data model deliberately supports any physical collectible.

## Documents

| Document | Purpose |
| --- | --- |
| [Offline browser edition](OFFLINE.md) | Local browser storage, offline testing, and GitHub Pages publishing. |
| [User guide](USER_GUIDE.md) | Inventory, entry tools, listing packets, and recovery workflows. |
| [Project overview](PROJECT_OVERVIEW.md) | Project summary, intended users, use cases, goals, scope, and deployment intentions. |
| [Product](PRODUCT.md) | Users, product principles, workflows, and scope. |
| [Architecture](ARCHITECTURE.md) | Runtime shape, storage, security, adapters, and enhancement boundary. |
| [Data model](DATA_MODEL.md) | Domain entities, invariants, custom fields, and export format. |
| [Deployment and recovery](DEPLOYMENT.md) | Current runtime settings, backup/restore procedures, and remaining release work. |
| [Testing guide](PRIVATE_TESTING.md) | Migration guidance, validation, and hands-on checks. |
| [Maintenance audit](AUDIT.md) | Historical findings and verification. |
| [Roadmap](ROADMAP.md) | Sequenced delivery plan and explicit non-goals. |

## Design commitments

- The core installation is one service, one SQLite database, and one local data
  directory. It has no mandatory cloud service, API key, object store, queue,
  or GPU dependency.
- A physical copy, its original images, and its history are user-owned records.
  Third-party catalogue data may enrich them but must never replace them.
- Complete backups and interoperable exports are first-class features.
- Recognition, OCR, bulk catalogue caches, and other expensive capabilities are
  optional sidecars with a narrow interface to the core service.

## Status

The database filename, archive format, and legacy bootstrap environment variable
retain the `cardhoard` identifier for compatibility. See the [README](../README.md)
for build instructions and the [user guide](USER_GUIDE.md) for current workflows.
The product, architecture, and data model also record design targets.
