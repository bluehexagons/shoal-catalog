import { CatalogDownload } from "./catalog-media";
import { useState } from "react";
import { api, ApiError } from "./api";
import { Field, Pagination } from "./ui";
import type { Collection } from "./types";
type Row = {
  row: number;
  item: { title: string; kind: string; quantity: number; location: string; sku: string };
  error: string;
  duplicate: string;
};
type Preview = {
  rows: Row[];
  columns: string[];
  mapping: Record<string, string>;
  valid: number;
  invalid: number;
  duplicates: number;
  digest: string;
};
const fields: [string, string][] = [
  ["title", "Title"],
  ["kind", "Type"],
  ["condition", "Condition"],
  ["status", "Status"],
  ["quantity", "Quantity"],
  ["sku", "SKU"],
  ["currency", "Currency"],
  ["askingPrice", "Asking price"],
  ["cost", "Acquisition cost"],
  ["location", "Location"],
  ["locationPath", "Location path JSON array"],
  ["notes", "Notes"],
  ["details", "Details JSON"],
  ["tags", "Tags JSON array"],
  ["customFields", "Custom fields JSON array"],
  ["detail:franchise", "Game / franchise"],
  ["detail:set", "Set"],
  ["detail:cardNumber", "Card number"],
  ["detail:platform", "Platform"],
  ["detail:edition", "Edition"],
  ["detail:language", "Language"],
  ["detail:year", "Year"],
  ["archived", "Archived"],
];
export function TransferPanel({
  collections,
  onImported,
  owner,
}: {
  collections: Collection[];
  owner: string;
  onImported: () => Promise<void>;
}) {
  const retryKey = `shoal:import:${owner}`;
  const [pendingImport, setPendingImport] = useState<string | null>(() => {
    try {
      return sessionStorage.getItem(retryKey);
    } catch {
      return null;
    }
  });
  function rememberImport(body: string | null) {
    setPendingImport(body);
    try {
      if (body === null) sessionStorage.removeItem(retryKey);
      else sessionStorage.setItem(retryKey, body);
    } catch {
      /* Retry still works in this view when browser storage is unavailable. */
    }
  }
  const [collectionId, setCollectionId] = useState(collections[0]?.id ?? ""),
    [format, setFormat] = useState("csv"),
    [content, setContent] = useState(""),
    [mapping, setMapping] = useState<Record<string, string>>({}),
    [delimiter, setDelimiter] = useState(","),
    [duplicates, setDuplicates] = useState("skip"),
    [preview, setPreview] = useState<Preview | null>(null),
    [columns, setColumns] = useState<string[]>([]),
    [requestId, setRequestId] = useState(() => crypto.randomUUID()),
    [offset, setOffset] = useState(0),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [notice, setNotice] = useState(""),
    [importedIds, setImportedIds] = useState<string[]>([]);
  function invalidate() {
    setPreview(null);
    setRequestId(crypto.randomUUID());
    setOffset(0);
    setNotice("");
  }
  async function choose(file: File | undefined) {
    invalidate();
    setError("");
    setMapping({});
    setColumns([]);
    if (!file) return;
    setContent("");
    if (file.size > 3 * 1024 * 1024) {
      setError("Choose a file smaller than 3 MB. Imports support up to 1000 rows.");
      return;
    }
    setFormat(file.name.toLowerCase().endsWith(".json") ? "json" : "csv");
    setBusy(true);
    try {
      setContent(await file.text());
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : "Could not read this file");
    } finally {
      setBusy(false);
    }
  }
  function input() {
    return {
      collectionId: collectionId || collections[0]?.id,
      format,
      content,
      mapping,
      delimiter,
      duplicates,
      requestId,
    };
  }
  async function inspect() {
    setBusy(true);
    setError("");
    try {
      const result = await api<Preview>("/api/items/import/preview", {
        method: "POST",
        body: JSON.stringify(input()),
      });
      setPreview(result);
      setColumns(result.columns);
      setMapping(result.mapping);
      setOffset(0);
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : "Preview failed");
    } finally {
      setBusy(false);
    }
  }
  async function commit() {
    if (!pendingImport && !preview) return;
    const body = pendingImport ?? JSON.stringify({ ...input(), digest: preview!.digest });
    rememberImport(body);
    setBusy(true);
    setError("");
    try {
      const result = await api<{ imported: number; skipped: number; ids: string[] }>(
        "/api/items/import",
        { method: "POST", body },
      );
      rememberImport(null);
      setRequestId(crypto.randomUUID());
      setImportedIds(result.ids);
      setNotice(`Imported ${result.imported} items; skipped ${result.skipped} duplicates.`);
      setPreview(null);
      await onImported();
    } catch (failure) {
      // These responses guarantee the transaction did not commit. Network/5xx
      // errors retain the exact request so retrying cannot create another batch.
      if (
        failure instanceof ApiError &&
        [400, 403, 404, 409, 413, 415, 422].includes(failure.status)
      ) {
        rememberImport(null);
        setPreview(null);
      }
      setError(failure instanceof Error ? failure.message : "Import failed");
    } finally {
      setBusy(false);
    }
  }
  async function undo() {
    setBusy(true);
    setError("");
    try {
      await api("/api/items/bulk", {
        method: "POST",
        body: JSON.stringify({ ids: importedIds, archive: true }),
      });
      setImportedIds([]);
      setNotice("Imported items archived. They can be restored from archived inventory.");
      await onImported();
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : "Could not undo import");
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="page transfer-page" data-view="inventory">
      <div className="page-head">
        <div>
          <p className="eyebrow">Your data</p>
          <h1>Import & export</h1>
          <p className="muted">
            Move item records between spreadsheets and Shoal. Preview every import before adding
            records.
          </p>
        </div>
      </div>
      <section className="panel compact-form">
        <h2>Export inventory</h2>
        <p>For filtered exports, use the CSV and JSON links in Inventory & listings.</p>
        <div className="actions">
          <CatalogDownload
            className="button secondary"
            href="/api/inventory/export?format=csv"
            download
          >
            Export current items as CSV
          </CatalogDownload>
          <CatalogDownload
            className="button secondary"
            href="/api/inventory/export?format=json"
            download
          >
            Export current items as JSON
          </CatalogDownload>
        </div>
        <p className="hint">
          Exports record remaining stock for partially sold lots. Use the full account archive for
          photos, sales, listings, templates, and complete history.
        </p>
      </section>
      <section className="panel compact-form">
        {pendingImport && (
          <output className="notice">
            <p>
              Confirm the pending import before starting another. Retrying checks the same batch and
              does not add copies twice.
            </p>
            {error && (
              <p className="error" role="alert">
                {error}
              </p>
            )}
            <button className="button primary" disabled={busy} onClick={() => void commit()}>
              Retry pending import
            </button>
          </output>
        )}
        <fieldset className="panel-controls" disabled={busy || Boolean(pendingImport)}>
          <h2>Import item records</h2>
          {error && !pendingImport && (
            <p className="error" role="alert">
              {error}
            </p>
          )}
          {notice && <output className="notice">{notice}</output>}
          <div className="form-grid">
            <Field label="Destination collection">
              <select
                value={collectionId || collections[0]?.id || ""}
                onChange={(event) => {
                  setCollectionId(event.target.value);
                  invalidate();
                }}
              >
                {collections.length === 0 && <option value="">Create a collection first</option>}
                {collections.map((collection) => (
                  <option key={collection.id} value={collection.id}>
                    {collection.name}
                  </option>
                ))}
              </select>
            </Field>
            <Field label="CSV or Shoal items JSON">
              <input
                type="file"
                accept=".csv,.json,text/csv,application/json"
                onChange={(event) => void choose(event.target.files?.[0])}
              />
            </Field>
            {format === "csv" && (
              <Field label="CSV delimiter">
                <select
                  value={delimiter}
                  onChange={(event) => {
                    setDelimiter(event.target.value);
                    setMapping({});
                    invalidate();
                  }}
                >
                  <option value=",">Comma</option>
                  <option value=";">Semicolon</option>
                  <option value="tab">Tab</option>
                </select>
              </Field>
            )}
            <Field label="Possible duplicates">
              <select
                value={duplicates}
                onChange={(event) => {
                  setDuplicates(event.target.value);
                  invalidate();
                }}
              >
                <option value="skip">Skip duplicates</option>
                <option value="allow">Allow copies</option>
              </select>
            </Field>
          </div>
          <p className="hint">
            Duplicate checks use SKU, or title, type and detail fields when SKU is absent. Choose
            Allow copies for intentionally distinct copies. New location names will be added to the
            destination collection.
          </p>
          <details>
            <summary>Paste CSV or JSON instead</summary>
            <Field label="Input format">
              <select
                value={format}
                onChange={(event) => {
                  setFormat(event.target.value);
                  setMapping({});
                  setColumns([]);
                  invalidate();
                }}
              >
                <option value="csv">CSV</option>
                <option value="json">Shoal items JSON</option>
              </select>
            </Field>
            <Field label="Item records">
              <textarea
                rows={7}
                value={content}
                onChange={(event) => {
                  setContent(event.target.value);
                  setMapping({});
                  setColumns([]);
                  invalidate();
                }}
              />
            </Field>
          </details>
          <button
            className="button primary"
            disabled={busy || !content || !(collectionId || collections[0]?.id)}
            onClick={() => void inspect()}
          >
            Preview import
          </button>
          {format === "csv" && columns.length > 0 && (
            <details>
              <summary>Map spreadsheet columns</summary>
              <div className="form-grid">
                {fields.map(([field, label]) => (
                  <Field key={field} label={label}>
                    <select
                      value={mapping[field] ?? ""}
                      onChange={(event) => {
                        setMapping({ ...mapping, [field]: event.target.value });
                        invalidate();
                      }}
                    >
                      <option value="">Ignore / use default</option>
                      {columns.map((column) => (
                        <option key={column}>{column}</option>
                      ))}
                    </select>
                  </Field>
                ))}
              </div>
            </details>
          )}
          {preview && (
            <>
              <p>
                {preview.valid} valid rows · {preview.invalid} invalid · {preview.duplicates}{" "}
                possible duplicates
              </p>

              <div className="preview-table">
                <table>
                  <thead>
                    <tr>
                      <th>Row</th>
                      <th>Title</th>
                      <th>Type</th>
                      <th>Quantity</th>
                      <th>Location</th>
                      <th>Review</th>
                    </tr>
                  </thead>
                  <tbody>
                    {preview.rows.slice(offset, offset + 25).map((row) => (
                      <tr key={row.row}>
                        <td>{row.row}</td>
                        <td>{row.item.title}</td>
                        <td>{row.item.kind}</td>
                        <td>{row.item.quantity}</td>
                        <td>{row.item.location}</td>
                        <td>{row.error || row.duplicate || "Ready"}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <Pagination
                label="Import preview pages"
                page={{ total: preview.rows.length, limit: 25, offset }}
                loading={busy}
                onPage={setOffset}
              />
              <button
                className="button primary"
                disabled={
                  busy ||
                  preview.invalid > 0 ||
                  preview.valid === 0 ||
                  (duplicates === "skip" && preview.valid === preview.duplicates)
                }
                onClick={() => void commit()}
              >
                Import {duplicates === "skip" ? preview.valid - preview.duplicates : preview.valid}{" "}
                reviewed items
              </button>
            </>
          )}
          {importedIds.length > 0 && (
            <button className="button quiet" disabled={busy} onClick={() => void undo()}>
              Undo this import by archiving its items
            </button>
          )}
        </fieldset>
      </section>
    </div>
  );
}
