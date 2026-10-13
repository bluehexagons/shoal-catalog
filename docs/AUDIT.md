# Maintenance audit — 2026-10-12

This audit reviewed the Go service, frontend, dependencies, tests, and operator documentation. It used a temporary instance with synthetic data for browser checks. No database schema or archive format changes were needed.

## Findings addressed

| Finding | Change |
| --- | --- |
| The locked `source-map-js` build dependency had a high-severity advisory. | Updated it to 1.2.2. [Advisory](https://github.com/advisories/GHSA-68fv-2mgg-jv7q). |
| The minimum Go toolchain was affected by standard-library advisories. | Required Go 1.27.2 and updated crypto, syscall, and SQLite dependencies. [Go release notes](https://go.dev/doc/devel/release#go1.27.2). |
| A failed post-exchange restore rename could delete the old data in deferred cleanup. | Preserve the old staging directory and report its path; lock the restored directory throughout the handoff. Regression test injects a rename failure. |
| Archive checksums could agree with modified photo bytes while the photo filename still addressed different content. | Require each object's manifest checksum to match its content-addressed filename. |
| A theme update could restore old credentials after another request changed them. | Read and update account state inside the same transaction. |
| A sign-in already verifying an old password could create a session after a concurrent password change. | Require the verified password hash to still match when inserting the session. |
| A listing request could publish local listing state after a concurrent sale or archive. | Recheck item availability in the write transaction. |
| Whitespace-only or short trimmed usernames could create an unusable owner account. | Normalize and validate setup usernames consistently; normalize login names too. |
| Concurrent Argon2 requests could allocate unbounded password-hashing memory; changing usernames bypassed the per-address login limit. | Limit password work across login/setup/account endpoints to two operations, bound current-password length, and count login failures by client address. |
| Some database-read errors appeared as successful partial/empty results. | Return an error instead of silently omitting unreadable records or photos. |
| Negative proceeds/results displayed incorrect whole units or negative fractional digits. | Format the sign separately from absolute cents; cover losses and input bounds with frontend tests. |
| Collection views silently omitted records beyond 200. | Use the paginated inventory API with total counts, previous/next controls, and retained notes/type search. |
| The item drawer advertised a modal without enforcing keyboard focus or Escape dismissal. | Use the native modal dialog and preserve backdrop dismissal. |
| A related-copy test assumed creation order despite random-ID ordering within the same second. | Assert each record's independent fields by identity. |
| Checks only ran manually; deployment documentation described unimplemented settings and token consumption. | Add pinned-action CI and replace the deployment sketch with current operator instructions. |

## Verification

Local checks include `go test -race ./...`, `go vet ./...`, Go formatting, `npm run check`, `npm test`, and production frontend/backend builds. Dependency checks use `npm audit` and `govulncheck`.

The Go vulnerability scan reports no affected symbols or imported packages. It also reports an advisory against the unmaintained OpenPGP package in the crypto module; this application imports Argon2 and does not import OpenPGP.

Browser coverage uses T3 Code's collaborative preview against temporary data: owner setup, collection/item creation, sale loss display, collection pagination above 200 items, search, native modal keyboard behavior, and mobile layout. Backend tests cover archive round trips, injected restore failure, mismatched object hashes, interleaved account/listing writes, and authentication limits.

## Useful next steps

The owner deferred release and production work on 2026-10-13 until after private
testing and real use. The recommendations below remain longer-term options;
the immediate focus is local usability and fixes from that trial. Item activity
history and reversible archiving have since been added. The approved private-use improvements are documented in the [private testing guide](PRIVATE_TESTING.md), including mapped CSV/JSON interchange and immutable sale reversals.

1. Package a reproducible release and validate a production deployment on the target host. Include binary and matching web assets, service configuration, an upgrade procedure, and a restore drill.
2. Automate private full-archive backups to independent storage, with retention and recovery verification. Add an offline export command and capacity preflight so this can run without a browser session.
3. Test the implemented CSV/JSON interchange against the owner’s real spreadsheets and refine mappings based on that experience.
4. Generate bounded thumbnails and reusable metadata-stripped export derivatives. Benchmark large collections and concurrent photo/export workloads before adding OCR or provider integrations.
5. Make the stored activity history visible and add reversible corrections for inventory operations. Validate these workflows with a real collection before expanding sale/trade accounting.
