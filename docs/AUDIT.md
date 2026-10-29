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

## Follow-up review — 2026-10-20

The follow-up review addressed defects in the private-use features:

- Archives with thousands of distinct photos could exceed the old 1 MiB manifest
  limit and fail recovery. Creation and restore now share compatible size/count
  limits; a 5,000-object archive round trip is covered by a regression test.
- Item edits and photo uploads now recheck archiving inside their write
  transactions. Listing photo validation also runs inside the save transaction.
- Sale reversals reject stock that was changed manually after the sale, preventing
  inconsistent quantities that later metadata edits would silently recalculate.
- Duplicate detection handles mixed-SKU rows consistently with existing records.
  Import undo accepts archived rows and can be retried without adding history.
- Interrupted item drafts survive browsing unrelated records; replacing one
  requires explicit discard. Repeated entry from inventory retains its collection.
- Photo-removal confirmations respect unsaved sales/listings. Late organization
  saves cannot replace another collection's displayed records or locations.
- An uncertain import retains its exact request for explicit retry, including
  after navigation/reload in the same tab when session storage is available.
- Removing an empty location preserves its readable name in movement history.
- Updated Vite to 8.3.4 to address the build-tool advisories reported by npm audit.
  See the [upstream advisory](https://github.com/vitejs/launch-editor/security/advisories/GHSA-r825-w8mm-5pxw).

Go race tests, vet, frontend checks/tests, both builds, and dependency scans pass.
Interactive desktop/mobile checks used isolated data and included delayed-save
and lost-response simulations. The database remains at schema 5; no migration
or archive format change is required for these fixes. Production remains deferred.

## Dependency and workflow maintenance — 2026-10-20

- Updated React/React DOM to 19.3.1, the React Vite plugin to 6.1.2, Oxlint to
  1.89.0, and Oxfmt to 0.74.0. Refreshed SQLite's indirect Go dependencies:
  go-humanize 1.1.0 and go-strftime 1.1.0. Retained libc 1.77.1 to match
  SQLite's generated-code/runtime pair, as required by its upstream guidance.
  Direct Go dependencies, pinned CI actions, TypeScript, and govulncheck were
  already current. Updated the Go requirement to 1.27.3 for the October 19
  crypto/x509 security fix; see the [Go release notes](https://go.dev/doc/devel/release#go1.27.3).
- Sales and related-copy endpoints now return bounded pages with total counts;
  their drawer sections have Previous/Next controls and explicit read retries.
  This removes the silent 200-record cap, including for reversing older sales.
  Related pages exclude the selected item, archived copies, and other collections.
- Uploads validate image pixels after checking dimensions, rejecting PNG/JPEG
  files with intact headers but truncated content before they become attachments.
- Saving a listing without a price retains the item's currency in the drawer,
  matching the backend and preventing a later edit from saving a wrong currency.
- Collection headers wrap their action buttons on narrow screens, and long
  collection names wrap inside headings and overview cards rather than overflowing.

The private GET endpoints `/api/items/{id}/sales` and
`/api/items/{id}/related` now return `{sales,total,limit,offset}` and
`{items,total,limit,offset}` respectively. Both accept `limit` (1–100, default
50) and `offset` (0–1,000,000), consistent with inventory/history pagination.
No database migration or archive format change is required.

Verification passed: Go vet/race tests, frontend checks/tests, both builds,
module verification, and dependency scans. Regression tests cover 205 sales
and related copies across five pages, reversal of the oldest sale, pagination
bounds, and truncated/valid JPEG and PNG uploads. Browser checks reached the
last pages, retried simulated failed reads, and confirmed that a blank-price
listing with a different currency preserves item amounts and the edit form. Mobile
checks at 390 px also covered a 96-character collection name without spaces.

## Cataloguing tools review — 2026-10-29

- Purchase retries return the stored record, including creation time and current
  linked-item count. Storage errors return a retryable server failure, with
  validation/conflicts distinguished. Separate receipt/link failures and expired
  sessions no longer discard an uncertain purchase or split request.
- Archive imports preserve deleted saved-view references instead of changing
  them to unfiltered results. Imported names truncate on Unicode boundaries;
  unavailable references remain explicit in the inventory controls.
- Pick lists group by collection/location identity and distinguish identical
  display names. Print-sheet Escape stays inside the sheet, and print styles
  hide the application only while a prepared sheet is open.
- Duplicate review joins identity keys and intentional families before expanding
  candidate pairs. Matching SKUs work across item types, repeated identity matches
  produce one pair, and reasons handle case consistently. Reviewing the final
  pair on a later page returns to a reachable page; queue/page controls stay
  disabled while the decision is saving.
- Photo batches enforce both individual and aggregate byte limits, allow
  multipart framing beyond the 100 MiB photo payload, and reject additions beyond
  1,000 photos so all accepted attachments remain reorderable.
- Ledger CSV generation finishes in a private temporary file before response
  headers are sent. Scan/write errors fail the request, temporary files are
  removed, and the database snapshot is released before download.
- Runtime SQLite connections receive foreign-key enforcement, busy timeout, and
  WAL configuration whenever they open, including replacements. Sale failures
  now log the underlying storage error while retaining the generic HTTP message.

Regression checks cover these cases, including a 2,500-copy intentional family,
forced connection replacement, sale rollback/retry after an injected event error,
and a photo batch exactly at 100 MiB versus one byte over. Frontend tests cover
batch limits and print groups with repeated names. Managed Chromium checks use
isolated loopback data, purchase failure simulations, desktop/mobile review
queues, nested print dialogs, print media, and complete signed ledger CSV output.
No schema or archive-format change is required.

One observation remains unconfirmed: sale writes returned HTTP 500 in the initial
browser fixture. Restarting that isolated service cleared the error; subsequent
sale writes, cancelled reads, repeated purchase failure simulations, and CSV
export succeeded. The original storage error was not captured, so its cause is
not established. The added server diagnostic and rollback/retry test support
investigation if it recurs during private use.

## Useful next steps

The owner deferred release and production work on 2026-10-13 until after private
testing and real use. The recommendations below remain longer-term options;
the immediate focus is local usability and fixes from that trial. Item activity
history and reversible archiving have since been added. The approved private-use improvements are documented in the [private testing guide](PRIVATE_TESTING.md), including mapped CSV/JSON interchange and immutable sale reversals.

1. Package a reproducible release and validate a production deployment on the target host. Include binary and matching web assets, service configuration, an upgrade procedure, and a restore drill.
2. Automate private full-archive backups to independent storage, with retention and recovery verification. Add an offline export command and capacity preflight so this can run without a browser session.
3. Test the implemented CSV/JSON interchange against the owner’s real spreadsheets and refine mappings based on that experience.
4. Generate bounded thumbnails and reusable metadata-stripped export derivatives. Benchmark large collections and concurrent photo/export workloads before adding OCR or provider integrations.
5. Validate activity history, archiving, and sale reversals with a real collection before expanding sale/trade accounting.
