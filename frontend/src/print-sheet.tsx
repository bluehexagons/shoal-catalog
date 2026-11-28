import { CatalogImage } from "./catalog-media";
import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { api } from "./api";
import { Field } from "./ui";
import { locationLabel } from "./location-label";
import { printGroups } from "./print-groups";
import type { Item, Location, Collection } from "./types";
export function PrintTools({
  ids,
  locations,
  collections,
}: {
  ids: string[];
  locations: Location[];
  collections: Collection[];
}) {
  const [items, setItems] = useState<Item[] | null>(null),
    [mode, setMode] = useState("labels"),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    [width, setWidth] = useState(80),
    [height, setHeight] = useState(40);
  const [preparedAt, setPreparedAt] = useState("");
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const current = dialog.current;
    if (items && current && !current.open) current.showModal();
    return () => current?.close();
  }, [items]);
  async function print() {
    setBusy(true);
    try {
      await Promise.all(
        Array.from(dialog.current?.querySelectorAll("img") ?? []).map((img) => img.decode()),
      );
      window.print();
    } catch {
      setError("A QR code could not load. Close the sheet and try again.");
    } finally {
      setBusy(false);
    }
  }
  async function prepare() {
    setBusy(true);
    setError("");
    try {
      setPreparedAt(new Date().toLocaleDateString());
      setItems(await api<Item[]>("/api/print", { method: "POST", body: JSON.stringify({ ids }) }));
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  const place = (i: Item) =>
    `${collections.find((c) => c.id === i.collectionId)?.name ?? "Collection"} / ${locationLabel(
      locations.find((l) => l.id === i.locationId),
      locations,
    )}`;
  const places = items
    ? Array.from(new Set(items.map((i) => i.locationId)))
        .filter(Boolean)
        .map((id) => locations.find((l) => l.id === id))
        .filter((l): l is Location => !!l)
    : [];
  const groups = items ? printGroups(items, collections, locations) : [];
  return (
    <>
      <div className="photo-actions print-actions">
        <button
          className="button secondary"
          disabled={busy || ids.length === 0 || ids.length > 200}
          onClick={() => void prepare()}
        >
          Prepare labels / pick list ({ids.length})
        </button>
        {ids.length > 200 && <span className="hint">Select up to 200 items to print.</span>}
      </div>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      {items &&
        createPortal(
          <dialog
            ref={dialog}
            onCancel={(event) => {
              event.preventDefault();
              event.stopPropagation();
              setItems(null);
            }}
            className="print-sheet"
            aria-label="Print inventory"
          >
            <div className="print-controls">
              {error && (
                <p className="error" role="alert">
                  {error}
                </p>
              )}
              <h2>Print inventory</h2>
              <div className="form-grid">
                <Field label="Sheet">
                  <select value={mode} onChange={(e) => setMode(e.target.value)}>
                    <option value="labels">Item labels</option>
                    <option value="locations">Location labels</option>
                    <option value="pick">Pick checklist by location</option>
                  </select>
                </Field>
                {mode !== "pick" && (
                  <>
                    <Field label="Label width (mm)">
                      <input
                        type="number"
                        min={50}
                        max={200}
                        value={width}
                        onChange={(e) =>
                          setWidth(Math.max(50, Math.min(200, Number(e.target.value))))
                        }
                      />
                    </Field>
                    <Field label="Minimum height (mm)">
                      <input
                        type="number"
                        min={30}
                        max={200}
                        value={height}
                        onChange={(e) =>
                          setHeight(Math.max(30, Math.min(200, Number(e.target.value))))
                        }
                      />
                    </Field>
                  </>
                )}
              </div>
              <p className="hint">
                Use your browser's print settings for paper size and margins. Print labels at 100%
                scale. QR links require sign-in; use your public HTTPS address when printing for
                phone scanning.
              </p>
              <div className="photo-actions">
                <button className="button primary" disabled={busy} onClick={() => void print()}>
                  Print
                </button>
                <button className="button quiet" onClick={() => setItems(null)}>
                  Close print sheet
                </button>
              </div>
            </div>
            {mode === "labels" && (
              <div
                className="label-sheet"
                style={{ gridTemplateColumns: `repeat(auto-fill, ${width}mm)` }}
              >
                {items.map((item) => (
                  <article
                    className="print-label"
                    style={{ minHeight: `${height}mm` }}
                    key={item.id}
                  >
                    <CatalogImage
                      src={`/api/items/${item.id}/qr`}
                      alt={`QR code for ${item.title}`}
                    />
                    <div>
                      <strong>{item.title}</strong>
                      <p>{item.sku || `ID ${item.id}`}</p>
                      <small>{place(item)}</small>
                    </div>
                  </article>
                ))}
              </div>
            )}
            {mode === "locations" && (
              <div
                className="label-sheet"
                style={{ gridTemplateColumns: `repeat(auto-fill, ${width}mm)` }}
              >
                {places.length === 0 ? (
                  <p>No assigned locations in this selection.</p>
                ) : (
                  places.map((location) => (
                    <article
                      key={location.id}
                      className="print-label"
                      style={{ minHeight: `${height}mm` }}
                    >
                      <CatalogImage
                        src={`/api/locations/${location.id}/qr`}
                        alt={`QR code for ${location.name}`}
                      />
                      <div>
                        <strong>{locationLabel(location, locations)}</strong>
                        <p>{collections.find((c) => c.id === location.collectionId)?.name}</p>
                        <small>{location.id}</small>
                      </div>
                    </article>
                  ))
                )}
              </div>
            )}
            {mode === "pick" && (
              <div className="pick-list">
                <h1>Sales preparation checklist</h1>
                <p>
                  Prepared {preparedAt} · {items.length} item records
                </p>
                {groups.map((group) => (
                  <section key={group.id}>
                    <h2>{group.label}</h2>
                    <table>
                      <thead>
                        <tr>
                          <th>Picked</th>
                          <th>SKU / item</th>
                          <th>Status</th>
                          <th>Units to pick / remaining</th>
                        </tr>
                      </thead>
                      <tbody>
                        {group.items.map((item) => (
                          <tr key={item.id}>
                            <td>☐</td>
                            <td>
                              <strong>{item.sku || "No SKU"}</strong>
                              <br />
                              {item.title}
                            </td>
                            <td>{item.archivedAt ? "Archived" : item.status}</td>
                            <td>____ / {item.remainingQuantity}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </section>
                ))}
              </div>
            )}
          </dialog>,
          document.body,
        )}
    </>
  );
}
