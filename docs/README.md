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
| [Project overview](PROJECT_OVERVIEW.md) | Project summary, intended users, use cases, goals, scope, and deployment intentions. |
| [Product](PRODUCT.md) | Users, product principles, workflows, and scope. |
| [Architecture](ARCHITECTURE.md) | Runtime shape, storage, security, adapters, and enhancement boundary. |
| [Data model](DATA_MODEL.md) | Domain entities, invariants, custom fields, and export format. |
| [Deployment and recovery](DEPLOYMENT.md) | Basaltwater-first deployment and full backup/restore contract. |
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

The public project name and workspace are **Shoal Catalog** (`shoal-catalog`).
`cardhoard` is the current internal database, environment-variable, and
archive-format identifier; it does not describe the workspace name.

A first usable version is implemented; see the [root README](../README.md) for
run instructions and current feature limits. These documents remain design targets
for later phases. The Basaltwater manifest is still illustrative and unvalidated.
