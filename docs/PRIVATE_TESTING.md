# Private testing guide

The current changes focus on personal use. Public releases, production deployment,
and release packaging remain deferred until the owner has used and tested the app.

## Updating an existing local installation

Download a full archive before starting the updated service. The service migrates
SQLite through schema 11 automatically, preserving existing records and
photo cover order. Use matching frontend assets and backend code. Earlier binaries
cannot open schema 11; rolling back requires the pre-update archive and the older
binary. No archive format change is required, and older archives can still be
imported or restored with the updated service.

## Workflows to try

Use a small trial collection before repeating these actions on valuable records.

1. **Photo management:** upload two photos, choose a cover, move photos earlier or
   later, and rotate one. Check its collection thumbnail and selected listing
   packet. Download the original and check that its bytes are unchanged. Remove
   a selected photo and confirm that the listing selection updates. Removing the
   final selected photo changes a ready listing to draft or a posted listing to
   ended. Try an incomplete image file: it should fail before attaching. Removing
   a photo detaches it from the item; its immutable stored object is retained on disk, while future full archives include only referenced objects.
2. **Collection and location editing:** use **Manage collection & locations** to
   rename a collection and a location. Check assigned items and their activity
   history. A location used by a current or archived item cannot be removed.
   Removing an empty location also clears that default from saved entry templates
   and preserves readable names in existing movement history.
3. **Draft protection:** change an item, listing, collection, location, or account
   form, then try closing it or navigating away. Keep editing or explicitly discard.
   Reload an interrupted item form, keep the browser's reload confirmation, and
   use **Resume draft**. For an interrupted listing form, reopen its item to
   recover the listing draft. Recovery uses browser session storage, is scoped to
   the account, and is cleared on explicit discard or sign-out. It is best-effort
   recovery within the same browser tab/session, not a server-side autosave or a
   backup; browser storage restrictions can disable recovery.
4. **Faster entry:** save a common form as an entry template, apply it to another
   item, then use **Save and add another**. Common type, condition, location,
   currency, and detail fields carry forward. Titles, SKU, copy links, notes,
   quantity, prices, and certification/serial identifiers start fresh on the next
   item. Template application clears SKU and copy links. Saving an existing
   template name replaces it within that collection.
5. **Bulk changes:** in **Inventory & listings**, select several current items or
   an entire page, review a status/location change, and apply it. The batch succeeds
   together or makes no changes. A chosen location must belong to every selected
   item's collection. Marking sold or traded sets remaining stock to zero and ends
   active listings; it does not create a sale transaction.
6. **Import/export:** use **Import & export** with a CSV file or pasted CSV. Preview
   the rows, map unfamiliar headers, and preview again after changing mappings.
   Try duplicate rows, invalid quantities, and exact decimal prices. Fix invalid
   rows before importing. Duplicate checks include archived items and use SKU, or
   title/type/detail fields when an incoming SKU is absent. Skip duplicates is the
   default; Allow copies deliberately creates separate records. If a response is lost,
   use **Retry pending import** to confirm the original batch. The pending request
   survives navigation or reload in the same tab when session storage is available;
   starting another import stays disabled until it is resolved. **Undo this import**
   archives its new items; restore them from archived inventory if needed.
7. **Sale reversals:** record a partial sale, then reverse it with a reason. Check
   remaining stock, the unchanged original sale amounts, the reversal annotation,
   and item history. Reverse a final-unit sale too: prior availability is restored,
   while ended listings stay ended. Repeated reversal requests do not restore stock
   twice. Archived items must be restored before reversing a sale. If stock was manually
   marked sold or traded after the sale, review the item and restore an appropriate
   inventory status before reversing it; inconsistent stock is rejected. For long
   sale histories and copy families, use Previous/Next to reach older entries.
8. **Browsing and backup:** filter by location or No location; sort by title,
   set/card number, asking price, location, or creation date. Price sorting groups
   currencies rather than converting them, with unknown prices last. Export the
   filtered results as CSV and JSON. Download a full archive and import it into a
   disposable installation to check photos, their order/rotation, templates, sale
   reversals, and history together.

## Record interchange limits

CSV uses a header row, UTF-8, and comma, semicolon, or tab delimiters. Automatic
header matching includes Name/Title, Type/Kind, Count/Quantity, and Price/Asking
price. Prices are nonnegative major-unit decimals with at most two decimal places;
JSON uses integer minor units. Types, statuses, currencies, and details follow the
same validation as manual item entry. JSON imports use Shoal's `shoal-items-v1`
export envelope rather than arbitrary third-party JSON.

Imports accept up to 1,000 rows, with a 4 MB encoded request limit. The file picker
accepts files below 3 MB; heavily escaped content can reach the request limit sooner.
Exports accept up to 10,000 records; narrow the filters for larger inventories.
Imported locations are matched by name or created in the destination collection.

CSV/JSON exports contain item metadata, location names, and private notes/costs.
They omit photos, sale history, listing drafts, activity history, templates, and
copy-family links. For partially sold lots, quantity represents remaining stock;
acquisition cost retains the original recorded lot cost. Sold/traded entries keep
original quantity with no available stock. Use a full archive for faithful recovery.

CSV exports escape formula-like text with a leading apostrophe and include a
`_shoal_csv` marker so Shoal can reverse that escaping on import. External CSVs
without this marker retain literal leading apostrophes. Spreadsheet applications
can change escaping when resaving files; use JSON for exact automated interchange.
See [OWASP's CSV injection guidance](https://community.owasp.org/attacks/CSV_Injection)
for the limitations of spreadsheet escaping.

## Validation recorded for this change

Backend regression tests cover photo transforms and original bytes, listing
selection integrity, sale reversal retries and subsequent stock edits, atomic
bulk changes, location references, sorting and ownership, CSV/JSON round trips,
invalid/mapped/duplicate rows, stale previews, import retries, schema migration,
and archive copies of new records. Frontend tests cover money handling, entry
field resets, and scoped draft recovery with corrupt/unavailable browser storage.

A live HTTP smoke check against isolated data also exercised the registered routes, authenticated mutations, import receipts, media responses, listing packets, and origin protection.

Interactive checks against isolated data cover interrupted-draft recovery after browsing
another item, successive entries started from inventory, photo removal while a sale is
unsaved, a delayed organization save after changing collections, and import retries
after a simulated lost response. Mixed current/archived imports can be undone and
archive-only retries are idempotent. Desktop and mobile layouts were checked.

Backup regression coverage includes generating and restoring an archive with 5,000
distinct photo objects and a manifest larger than 1 MiB. Archive creation and CLI
restore share limits of 100,000 ZIP entries, 100 GB expanded data, and a 32 MiB
manifest. Web archive import retains its smaller 1 GB upload / 4 GB expanded limits.


## Cataloguing tools added in schema 6–7

- Upload a front/back batch, then include an invalid image in another batch and
  confirm that none of that batch attaches. Download an original and compare
  bytes. Thumbnail requests stay within 320×320 and apply orientation/rotation.
- Save a filtered inventory view and revisit it after signing in again. Check the
  missing-photo, missing-price, and missing-location queues independently.
- Select records across pages and print item/location labels and a location
  checklist. Check QR deep links after signing out/in. Verify paper dimensions,
  printer margins, and scanner readability on the actual printer separately.
- Record sales in different currencies, one with unknown cost, then reverse a
  sale. Check inclusive UTC date/channel filters, currency subtotals, reversal
  labels, and filtered CSV (unknown costs blank, signed minor-unit results).
- Record a purchase for multiple items with unknown costs and allocate an odd
  number of cents. Verify the allocated sum. Upload/download a PDF receipt.
  Existing item costs cannot be overwritten by the allocation action.
- Split a partial lot and a full lot, including one with prior sales. Check
  remaining stock, original quantity, source links, inherited purchase links,
  allocated costs, archive status, and ended listings. Retry the same request;
  no new copies should appear. Edits, bulk status changes, and sale reversals
  must not recreate transferred stock. Unknown costs remain unknown.
- Compare likely duplicate pairs, mark intentional copies, switch queues, and
  undo the decision. Related families do not appear as unreviewed duplicates.
- Export/import a full archive and check receipts, purchase membership, split
  provenance, intentional-copy decisions, and saved filters with remapped IDs.
- Retry a purchase after a lost response, an expired session, or a separate
  receipt/link error. The same purchase request stays retained while its form is
  open. A confirmed validation/conflict response allows correcting the form.
- Review the final duplicate pair on a later page. The remaining pairs should
  become reachable immediately; repeat in the intentional-copies queue.
- Print records in different locations with the same name. Pick-list groups
  remain separate, with IDs to distinguish otherwise identical headings. Escape
  closes the print sheet while leaving its underlying item drawer open. Ordinary
  browser printing without a prepared sheet still shows the application.

Schema 6 stores owner-scoped saved views. Schema 7 adds acquisitions, purchase
membership, receipt objects, split provenance/retry records, and duplicate
review decisions. Photos and receipts share immutable content-addressed object
storage. Generated previews remain outside archives. Add-copy archive imports
retain domain records but start fresh request identities for imported operations.

Automated regression tests cover these storage and calculation invariants,
legacy migrations, authorization boundaries, and archive round trips. A managed
Chromium pass against an isolated loopback fixture checked the main workflows at
1280px and 390px widths, native print sheets and print media, original receipt
attachments, 320px photo derivatives, draft protection, and absence of console
errors. Physical printing, QR scanning, and phone camera capture still need
checks on the owner's devices.

## Nested storage locations

Create a top-level location, then create locations inside it from an item's
location form. The collection management panel can rename or move a location;
it rejects cycles and parents from other collections. Locations containing
child locations or current/archived items cannot be removed. Choosing a parent
in inventory includes its descendants. Full archives retain the hierarchy, and
add-copy archive imports remap location IDs and parent links together.

The October 29 review adds regression coverage for purchase storage failures and
canonical retries, deleted saved-view references and Unicode archive names,
cross-type SKU matches, large intentional families, photo batch byte limits
(including multipart overhead) and the 1,000-photo item limit, complete CSV
generation, sale rollback/retry, and SQLite connection replacement. Browser
failure simulations cover purchase retries after lost/401 responses and receipt
errors, unavailable filters, print grouping/dismissal/media, and removing the
final pair on a second review page. Managed Chromium uses isolated VM loopback
data; physical printer and phone checks remain separate.
