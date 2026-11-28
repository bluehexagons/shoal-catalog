import { enableOfflineReload, offlineEdition } from "./offline-api";
import { CatalogDownload, CatalogImage } from "./catalog-media";
import { useEffect, useEffectEvent, useRef, useState, type FormEvent } from "react";
import { createRoot } from "react-dom/client";
import { Icon, type IconName } from "./icons";
import { moneyLabel, moneyText, parseMoney } from "./money";
import { describeEvent } from "./history";
import { api } from "./api";
import { Field, Pagination } from "./ui";
import { locationLabel } from "./location-label";
import type {
  Theme,
  Session,
  Account,
  Collection,
  Location,
  Item,
  ItemDraft,
  Listing,
  InventoryPage,
  HistoryPage,
  SalesPage,
  Sale,
  View,
  ImportResult,
} from "./types";
import { Acquisitions } from "./acquisitions";
import { DuplicateReview } from "./duplicates";
import { SplitLot } from "./split-lot";
import { TagsPanel } from "./tags";
import { FieldDefinitions, FieldValues } from "./custom-fields";
import { SalesLedger } from "./ledger";
import { Trades } from "./trades";
import { PrintTools } from "./print-sheet";
import { PhotoEntry } from "./photo-entry";
import { SavedViews, defaultFilters } from "./saved-views";
import { PhotoManager } from "./photo-manager";
import { OrganizationPanel } from "./organization";
import { TemplateControls } from "./templates";
import { nextDraft } from "./entry";
import { TransferPanel } from "./transfer";
import { BulkTools } from "./bulk-tools";
import { useUnsavedGuard } from "./unsaved";
import {
  clearItemRecovery,
  clearRecovery,
  readDraft,
  recoveryKey,
  type RecoveredDraft,
} from "./drafts";
import "./style.css";

const passwordMinLength = offlineEdition ? 8 : 12;
const kinds = [
  "Trading card",
  "Graded card",
  "Sealed product",
  "Video game",
  "Merchandise",
  "Other",
];
const statuses = ["owned", "available", "reserved", "sold", "traded"];
const currencies = ["USD", "CAD", "EUR", "GBP", "AUD", "NZD"];
const detailFields: Record<string, [string, string][]> = {
  "Trading card": [
    ["franchise", "Game / franchise"],
    ["set", "Set"],
    ["cardNumber", "Card number"],
    ["rarity", "Rarity"],
    ["finish", "Finish"],
    ["printRun", "Print run"],
    ["variant", "Other variant"],
    ["language", "Language"],
    ["edition", "Edition"],
    ["year", "Year"],
  ],
  "Graded card": [
    ["franchise", "Game / franchise"],
    ["set", "Set"],
    ["cardNumber", "Card number"],
    ["rarity", "Rarity"],
    ["finish", "Finish"],
    ["printRun", "Print run"],
    ["variant", "Other variant"],
    ["language", "Language"],
    ["grader", "Grader"],
    ["grade", "Grade"],
    ["certNumber", "Certificate number"],
  ],
  "Sealed product": [
    ["franchise", "Game / franchise"],
    ["set", "Set / series"],
    ["edition", "Edition"],
    ["language", "Language"],
    ["year", "Year"],
  ],
  "Video game": [
    ["platform", "Platform"],
    ["region", "Region"],
    ["edition", "Edition"],
    ["publisher", "Publisher"],
    ["year", "Release year"],
    ["completeness", "Completeness"],
    ["serial", "Serial / product code"],
  ],
  Merchandise: [
    ["franchise", "Franchise"],
    ["manufacturer", "Manufacturer"],
    ["series", "Series"],
    ["year", "Year"],
    ["identifier", "Identifier"],
  ],
  Other: [
    ["franchise", "Franchise"],
    ["year", "Year"],
    ["identifier", "Identifier"],
  ],
};
const commonFields: [string, string][] = [
  ["acquiredFrom", "Acquired from"],
  ["acquiredOn", "Acquired on"],
  ["identifier", "Other identifier"],
];
const emptyDraft = (): ItemDraft => ({
  title: "",
  familyId: "",
  kind: "Trading card",
  condition: "",
  status: "owned",
  locationId: "",
  notes: "",
  quantity: 1,
  details: {},
  sku: "",
  askingPriceText: "",
  costText: "",
  currency: "USD",
});

function variantLabel(item: Item): string {
  return [
    item.details?.printRun,
    item.details?.edition,
    item.details?.finish,
    item.details?.variant,
  ]
    .filter(Boolean)
    .join(" · ");
}

function itemIcon(kind: string): IconName {
  if (kind === "Trading card" || kind === "Graded card") return "card";
  if (kind === "Video game") return "gamepad";
  if (kind === "Sealed product") return "package";
  if (kind === "Merchandise") return "tag";
  return "inventory";
}

function BrandMark({ size = 32 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 48 48" fill="none" aria-hidden="true">
      <path
        d="M5 17c7-5 13-5 19 0s12 5 19 0M5 25c7-5 13-5 19 0s12 5 19 0M5 33c7-5 13-5 19 0s12 5 19 0"
        stroke="currentColor"
        strokeWidth="3"
        strokeLinecap="round"
      />
    </svg>
  );
}

function HistoryPanel({ itemId, locations }: { itemId: string; locations: Location[] }) {
  const [page, setPage] = useState<HistoryPage | null>(null);
  const [offset, setOffset] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    api<HistoryPage>(`/api/items/${itemId}/history?limit=50&offset=${offset}`, {
      signal: controller.signal,
    })
      .then((found) => {
        if (!controller.signal.aborted) {
          setPage(found);
          setLoading(false);
        }
      })
      .catch((failure) => {
        if (!controller.signal.aborted) {
          setError(failure.message);
          setLoading(false);
        }
      });
    return () => controller.abort();
  }, [itemId, offset]);
  return (
    <section className="history-section">
      <h3 className="section-title">
        <Icon name="history" size={19} />
        Activity history
      </h3>
      {error ? (
        <p className="error" role="alert">
          {error}
        </p>
      ) : loading ? (
        <output className="muted">Loading history…</output>
      ) : page?.events.length ? (
        <ol className="history-list">
          {page.events.map((event) => {
            const description = describeEvent(event, locations);
            return (
              <li key={event.id}>
                <strong>{description.title}</strong>
                <time dateTime={event.createdAt}>{new Date(event.createdAt).toLocaleString()}</time>
                {description.detail && <p>{description.detail}</p>}
              </li>
            );
          })}
        </ol>
      ) : (
        <p className="muted">No activity recorded yet.</p>
      )}
      <Pagination
        page={page}
        loading={loading}
        label="History pages"
        onPage={(next) => {
          setOffset(next);
          setLoading(true);
          setError("");
        }}
      />
    </section>
  );
}

function ListingPanel({
  item,
  onSaved,
  disabled,
  recoveryOwner,
  onBusyChange,
  onDirtyChange,
}: {
  item: Item;
  disabled: boolean;
  recoveryOwner?: string;
  onBusyChange: (busy: boolean) => void;
  onDirtyChange: (dirty: boolean) => void;
  onSaved: (state: string, price: number | null, currency: string) => void;
}) {
  const [listing, setListing] = useState<Listing | null>(null);
  const [priceText, setPriceText] = useState("");
  const [dirty, setDirty] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [loadedKey, setLoadedKey] = useState<string | null>(null);
  const storageKey = recoveryOwner ? `shoal:listing:${recoveryOwner}:${item.id}` : "";
  useEffect(() => {
    onDirtyChange(dirty);
  }, [dirty, onDirtyChange]);
  useEffect(() => {
    if (!storageKey || !listing || loadedKey !== storageKey) return;
    try {
      if (dirty) sessionStorage.setItem(storageKey, JSON.stringify({ listing, priceText }));
      else sessionStorage.removeItem(storageKey);
    } catch {
      /* optional recovery */
    }
  }, [dirty, listing, priceText, storageKey, loadedKey]);
  useEffect(() => {
    const controller = new AbortController();
    api<Listing>(`/api/items/${item.id}/listing`, { signal: controller.signal })
      .then((value) => {
        if (!controller.signal.aborted) {
          setListing(value);
          setPriceText(moneyText(value.priceMinor));
          if (storageKey)
            try {
              const recovered = JSON.parse(sessionStorage.getItem(storageKey) ?? "null");
              if (
                recovered &&
                recovered.listing?.itemId === item.id &&
                typeof recovered.listing.title === "string" &&
                typeof recovered.listing.description === "string" &&
                Array.isArray(recovered.listing.photoIds) &&
                typeof recovered.priceText === "string"
              ) {
                setListing({
                  ...value,
                  ...recovered.listing,
                  photoIds: recovered.listing.photoIds.filter((id: string) =>
                    item.photos.some((photo) => photo.id === id),
                  ),
                });
                setPriceText(recovered.priceText);
                setDirty(true);
                setNotice("Recovered your interrupted listing draft.");
              }
            } catch {
              /* Ignore invalid browser drafts. */
            }
          setLoadedKey(storageKey);
        }
      })
      .catch((failure) => {
        if (!controller.signal.aborted) setError(failure.message);
      });
    return () => controller.abort();
  }, [item.id, item.photos, storageKey]);
  function change(changes: Partial<Listing>) {
    setListing((old) => (old ? { ...old, ...changes } : old));
    setDirty(true);
    setNotice("");
  }
  async function save(event: FormEvent) {
    event.preventDefault();
    if (!listing) return;
    setBusy(true);
    onBusyChange(true);
    setError("");
    setNotice("");
    try {
      const saved = await api<Listing>(`/api/items/${item.id}/listing`, {
        method: "PUT",
        body: JSON.stringify({ ...listing, priceMinor: parseMoney(priceText) }),
      });
      setListing(saved);
      setPriceText(moneyText(saved.priceMinor));
      setDirty(false);
      setNotice("Listing saved.");
      onSaved(saved.state, saved.priceMinor, saved.currency);
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : "Could not save listing");
    } finally {
      setBusy(false);
      onBusyChange(false);
    }
  }
  return (
    <section className="listing-section">
      <fieldset className="panel-controls" disabled={disabled || busy}>
        <h3 className="section-title">
          <Icon name="tag" size={19} />
          Listing draft
        </h3>
        <p className="muted small-copy">
          Prepare listing text and select the photos to share. Marking a listing as posted records
          its status here; it does not publish it.
        </p>
        {error && (
          <p className="error" role="alert">
            {error}
          </p>
        )}
        {notice && <output className="notice">{notice}</output>}
        {!listing ? (
          <p className="muted">Loading listing…</p>
        ) : (
          <form onSubmit={save}>
            <div className="form-grid">
              <Field label="Listing title" wide>
                <input
                  value={listing.title}
                  onChange={(e) => change({ title: e.target.value })}
                  maxLength={160}
                  required
                />
              </Field>
              <Field label="Price">
                <input
                  inputMode="decimal"
                  value={priceText}
                  onChange={(e) => {
                    setPriceText(e.target.value);
                    setDirty(true);
                  }}
                  placeholder="0.00"
                />
              </Field>
              <Field label="Currency">
                <select
                  value={listing.currency}
                  onChange={(e) => change({ currency: e.target.value })}
                >
                  {currencies.map((currency) => (
                    <option key={currency}>{currency}</option>
                  ))}
                </select>
              </Field>
              <Field label="Channel / shop">
                <input
                  value={listing.channel}
                  onChange={(e) => change({ channel: e.target.value })}
                  maxLength={100}
                  placeholder="e.g. Local shop"
                />
              </Field>
              <Field label="Listing state">
                <select
                  value={listing.state}
                  onChange={(e) => change({ state: e.target.value as Listing["state"] })}
                >
                  <option value="draft">Draft</option>
                  <option value="ready">Ready</option>
                  <option value="posted">Posted</option>
                  <option value="ended">Ended</option>
                </select>
              </Field>
              <Field label="Description" wide>
                <textarea
                  rows={5}
                  value={listing.description}
                  onChange={(e) => change({ description: e.target.value })}
                  maxLength={10000}
                />
              </Field>
            </div>
            <fieldset className="listing-photos">
              <legend>Photos to include</legend>
              {item.photos.length === 0 ? (
                <p className="muted small-copy">Upload photos above, then select them here.</p>
              ) : (
                item.photos.map((photo) => (
                  <label key={photo.id} className="listing-photo-option">
                    <input
                      type="checkbox"
                      checked={listing.photoIds.includes(photo.id)}
                      onChange={(e) =>
                        change({
                          photoIds: e.target.checked
                            ? [...listing.photoIds, photo.id]
                            : listing.photoIds.filter((id) => id !== photo.id),
                        })
                      }
                    />
                    <CatalogImage src={photo.thumbnailUrl ?? photo.url} alt="" />
                    <span>{photo.name}</span>
                  </label>
                ))
              )}
            </fieldset>
            <div className="drawer-actions">
              <button className="button primary" disabled={busy}>
                <Icon name="check" />
                Save listing
              </button>
              {listing.id && !dirty && listing.photoIds.length > 0 && (
                <CatalogDownload
                  className="button secondary"
                  href={`/api/items/${item.id}/listing.zip`}
                  download
                >
                  <Icon name="download" />
                  Download listing packet
                </CatalogDownload>
              )}
            </div>
            <p className="hint">
              The packet includes listing text and selected photos re-encoded without camera
              metadata. Private item notes and cost stay out of it.
            </p>
          </form>
        )}
      </fieldset>
    </section>
  );
}

function RelatedPanel({
  item,
  onAdd,
  onOpen,
  disabled,
}: {
  item: Item;
  onAdd: () => void;
  onOpen: (id: string) => void;
  disabled: boolean;
}) {
  const [page, setPage] = useState<InventoryPage | null>(null);
  const [pageRequest, setPageRequest] = useState({ offset: 0 });
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    api<InventoryPage>(`/api/items/${item.id}/related?limit=50&offset=${pageRequest.offset}`, {
      signal: controller.signal,
    })
      .then((found) => {
        if (!controller.signal.aborted) {
          setPage(found);
          setLoading(false);
        }
      })
      .catch((failure) => {
        if (!controller.signal.aborted) {
          setError(failure.message);
          setLoading(false);
        }
      });
    return () => controller.abort();
  }, [item.id, pageRequest]);
  return (
    <section className="related-section">
      <div className="section-head">
        <h3 className="section-title">
          <Icon name="copy" size={19} />
          Copies and variants
        </h3>
        <button
          className="text-button"
          onClick={onAdd}
          disabled={disabled || Boolean(item.archivedAt)}
        >
          <Icon name="copy" size={16} />
          Add copy or variant
        </button>
      </div>
      <p className="hint">
        Shared item details are prefilled. Condition, photos, notes, grade, and inventory fields
        start fresh.
      </p>
      {page?.items.map((copy) => (
        <button className="related-row" key={copy.id} onClick={() => onOpen(copy.id)}>
          <span className="inventory-thumb">
            {copy.photos[0] ? (
              <CatalogImage src={copy.photos[0].thumbnailUrl ?? copy.photos[0].url} alt="" />
            ) : (
              <Icon name={itemIcon(copy.kind)} size={22} />
            )}
          </span>
          <span>
            <strong>{copy.title}</strong>
            <small>
              {[copy.details.printRun, copy.details.edition, copy.details.variant, copy.condition]
                .filter(Boolean)
                .join(" · ") || "No variant or condition entered"}
            </small>
          </span>
          <span>{copy.remainingQuantity} in stock</span>
        </button>
      ))}
      {loading && <output className="muted">Loading related items…</output>}
      {error && (
        <p className="error" role="alert">
          {error}{" "}
          <button
            className="text-button"
            onClick={() => {
              setLoading(true);
              setError("");
              setPageRequest((value) => ({ ...value }));
            }}
          >
            Retry related items
          </button>
        </p>
      )}
      <Pagination
        page={page}
        loading={loading}
        label="Related item pages"
        onPage={(next) => {
          setPageRequest({ offset: next });
          setLoading(true);
          setError("");
        }}
      />
    </section>
  );
}

function SalesPanel({
  item,
  onSaved,
  onDirtyChange,
  disabled,
  onBusyChange,
}: {
  item: Item;
  disabled: boolean;
  onBusyChange: (busy: boolean) => void;
  onSaved: () => void;
  onDirtyChange: (dirty: boolean) => void;
}) {
  const [sales, setSales] = useState<Sale[]>([]);
  const [page, setPage] = useState<SalesPage | null>(null);
  const [pageRequest, setPageRequest] = useState({ offset: 0 });
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState("");
  const [quantity, setQuantity] = useState(1);
  const [gross, setGross] = useState("");
  const [fees, setFees] = useState("");
  const [shipping, setShipping] = useState("");
  const [basis, setBasis] = useState("");
  const [channel, setChannel] = useState("");
  const [notes, setNotes] = useState("");
  const [requestId, setRequestId] = useState(() => crypto.randomUUID());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    const controller = new AbortController();
    api<SalesPage>(`/api/items/${item.id}/sales?limit=50&offset=${pageRequest.offset}`, {
      signal: controller.signal,
    })
      .then((found) => {
        if (!controller.signal.aborted) {
          setSales(found.sales);
          setPage(found);
          setLoading(false);
        }
      })
      .catch((failure) => {
        if (!controller.signal.aborted) {
          setLoadError(failure.message);
          setLoading(false);
        }
      });
    return () => controller.abort();
  }, [item.id, pageRequest]);

  const [reversing, setReversing] = useState(""),
    [reason, setReason] = useState("");
  const dirty =
    quantity !== 1 || !!(gross || fees || shipping || basis || channel || notes || reversing);
  useEffect(() => onDirtyChange(dirty), [dirty, onDirtyChange]);
  async function reverse(sale: Sale) {
    setBusy(true);
    onBusyChange(true);
    setError("");
    try {
      await api(`/api/items/${item.id}/sales/${sale.id}/reverse`, {
        method: "POST",
        body: JSON.stringify({ reason }),
      });
      setReversing("");
      setReason("");
      onDirtyChange(false);
      onSaved();
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : "Could not reverse sale");
    } finally {
      setBusy(false);
      onBusyChange(false);
    }
  }
  async function recordSale(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    onBusyChange(true);
    setError("");
    try {
      const grossMinor = parseMoney(gross);
      if (grossMinor == null) throw new Error("Enter the total sale price.");
      const sale = await api<Sale>(`/api/items/${item.id}/sales`, {
        method: "POST",
        body: JSON.stringify({
          id: requestId,
          quantity,
          grossMinor,
          feesMinor: parseMoney(fees) ?? 0,
          shippingMinor: parseMoney(shipping) ?? 0,
          costBasisMinor: parseMoney(basis),
          currency: item.currency,
          channel,
          notes,
        }),
      });
      setSales((old) => [sale, ...old.filter((record) => record.id !== sale.id)]);
      setRequestId(crypto.randomUUID());
      setGross("");
      setFees("");
      setShipping("");
      setBasis("");
      setNotes("");
      setChannel("");
      setQuantity(1);
      onDirtyChange(false);
      onSaved();
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : "Could not record sale");
    } finally {
      setBusy(false);
      onBusyChange(false);
    }
  }

  return (
    <section className="sales-section">
      <fieldset className="panel-controls" disabled={disabled || busy}>
        <h3 className="section-title">
          <Icon name="sale" size={19} />
          Sales
        </h3>
        <p className="hint">
          {item.remainingQuantity} of {item.quantity} units remaining. Amounts use {item.currency}.
        </p>
        {error && (
          <p className="error" role="alert">
            {error}
          </p>
        )}
        {!item.archivedAt &&
          item.remainingQuantity > 0 &&
          item.status !== "traded" &&
          item.status !== "sold" && (
            <form onSubmit={recordSale}>
              <div className="form-grid">
                <Field label="Units sold">
                  <input
                    type="number"
                    min={1}
                    max={item.remainingQuantity}
                    value={quantity}
                    onChange={(event) => setQuantity(Number(event.target.value))}
                    required
                  />
                </Field>
                <Field label="Total sale price">
                  <input
                    inputMode="decimal"
                    value={gross}
                    onChange={(event) => setGross(event.target.value)}
                    placeholder="0.00"
                    required
                  />
                </Field>
                <Field label="Selling fees">
                  <input
                    inputMode="decimal"
                    value={fees}
                    onChange={(event) => setFees(event.target.value)}
                    placeholder="0.00"
                  />
                </Field>
                <Field label="Shipping paid">
                  <input
                    inputMode="decimal"
                    value={shipping}
                    onChange={(event) => setShipping(event.target.value)}
                    placeholder="0.00"
                  />
                </Field>
                <Field label="Cost basis for units sold">
                  <input
                    inputMode="decimal"
                    value={basis}
                    onChange={(event) => setBasis(event.target.value)}
                    placeholder="Unknown"
                  />
                </Field>
                <Field label="Channel">
                  <input
                    value={channel}
                    onChange={(event) => setChannel(event.target.value)}
                    maxLength={100}
                    placeholder="e.g. local shop"
                  />
                </Field>
                <Field label="Private sale notes" wide>
                  <textarea
                    value={notes}
                    onChange={(event) => setNotes(event.target.value)}
                    rows={2}
                    maxLength={10000}
                  />
                </Field>
              </div>
              {item.costMinor != null && (
                <button
                  type="button"
                  className="text-button"
                  onClick={() =>
                    setBasis(
                      moneyText(
                        Math.round(
                          (item.costMinor! * quantity) / (item.quantity - item.transferredQuantity),
                        ),
                      ),
                    )
                  }
                >
                  Use proportional item cost (
                  {moneyLabel(
                    Math.round(
                      (item.costMinor * quantity) / (item.quantity - item.transferredQuantity),
                    ),
                    item.currency,
                  )}
                  )
                </button>
              )}
              <p className="hint">
                Net proceeds subtract fees and shipping. Result also subtracts the cost basis when
                entered.
              </p>
              <div className="drawer-actions">
                <button className="button primary" disabled={busy}>
                  <Icon name="sale" />
                  Record sale
                </button>
              </div>
            </form>
          )}
        {loading && <output className="muted">Loading sales…</output>}
        {loadError && (
          <p className="error" role="alert">
            {loadError}{" "}
            <button
              className="text-button"
              onClick={() => {
                setLoading(true);
                setLoadError("");
                setPageRequest((value) => ({ ...value }));
              }}
            >
              Retry sales
            </button>
          </p>
        )}
        {sales.length > 0 && (
          <div className="sales-history">
            <h4>Recorded sales</h4>
            {sales.map((sale) => (
              <div className="sale-row" key={sale.id}>
                <div>
                  <strong>
                    {sale.quantity} sold · {moneyLabel(sale.grossMinor, sale.currency)}
                  </strong>
                  <small>
                    {new Date(sale.soldAt).toLocaleDateString()}{" "}
                    {sale.channel && `· ${sale.channel}`}
                  </small>
                </div>
                <div>
                  <span>Net {moneyLabel(sale.netMinor, sale.currency)}</span>
                  <small>Result {moneyLabel(sale.resultMinor, sale.currency)}</small>
                </div>
                {sale.notes && <p>{sale.notes}</p>}
                {sale.reversedAt ? (
                  <p className="notice">
                    Reversed {new Date(sale.reversedAt).toLocaleDateString()}: {sale.reversalReason}
                    . Original amounts retained for reference.
                  </p>
                ) : (
                  !item.archivedAt &&
                  item.status !== "traded" && (
                    <div className="sale-reversal">
                      {reversing !== sale.id ? (
                        <button
                          className="button quiet"
                          disabled={busy || dirty}
                          onClick={() => {
                            setReversing(sale.id);
                            setReason("");
                          }}
                        >
                          Reverse sale
                        </button>
                      ) : (
                        <form
                          onSubmit={(event) => {
                            event.preventDefault();
                            void reverse(sale);
                          }}
                        >
                          <Field label="Reason for reversal">
                            <textarea
                              value={reason}
                              onChange={(event) => setReason(event.target.value)}
                              required
                              maxLength={1000}
                            />
                          </Field>
                          <p className="hint">
                            Restore {sale.quantity} units to stock and keep the original sale. Ended
                            listings stay ended.
                          </p>
                          <button className="button danger" disabled={busy || !reason.trim()}>
                            Confirm reversal
                          </button>
                          <button
                            type="button"
                            className="button quiet"
                            onClick={() => {
                              setReversing("");
                              setReason("");
                            }}
                          >
                            Keep sale
                          </button>
                        </form>
                      )}
                    </div>
                  )
                )}
              </div>
            ))}
          </div>
        )}
        <Pagination
          page={page}
          loading={loading || busy || Boolean(reversing)}
          label="Sale pages"
          onPage={(next) => {
            setPageRequest({ offset: next });
            setLoading(true);
            setLoadError("");
          }}
        />
      </fieldset>
    </section>
  );
}

const sortOptions = [
  ["newest", "Newest added"],
  ["oldest", "Oldest added"],
  ["title", "Title A–Z"],
  ["set", "Set / card number"],
  ["price_asc", "Asking price: low to high"],
  ["price_desc", "Asking price: high to low"],
  ["location", "Location A–Z"],
];

function App() {
  const deepLinkHandled = useRef(false);
  const [session, setSession] = useState<Session | null>(null);
  const [offlineStatus, setOfflineStatus] = useState("");
  const [account, setAccount] = useState<Account | null>(null);
  const [collections, setCollections] = useState<Collection[]>([]);
  const [view, setView] = useState<View>(() =>
    new URLSearchParams(window.location.search).has("location") ? "inventory" : "overview",
  );
  const [activeId, setActiveId] = useState<string | null>(null);
  const [items, setItems] = useState<Item[]>([]);
  const [collectionPage, setCollectionPage] = useState<InventoryPage | null>(null);
  const [collectionOffset, setCollectionOffset] = useState(0);
  const [query, setQuery] = useState("");
  const [loading, setLoading] = useState(false);
  const [inventoryFilters, setInventoryFilters] = useState(() => ({
    ...defaultFilters,
    location: new URLSearchParams(window.location.search).get("location") ?? "",
  }));
  const [inventoryOffset, setInventoryOffset] = useState(0);
  const [inventoryPage, setInventoryPage] = useState<InventoryPage | null>(null);
  const [inventoryLoading, setInventoryLoading] = useState(false);
  const [selected, setSelected] = useState<Item | null>(null);
  const [dataRevision, setDataRevision] = useState(0);
  const [historyRevision, setHistoryRevision] = useState(0);
  const [confirmArchive, setConfirmArchive] = useState(false);
  const [editor, setEditor] = useState<"new" | "edit" | null>(null);
  const [newItemCollectionId, setNewItemCollectionId] = useState<string | null>(null);
  const [draft, setDraft] = useState<ItemDraft>(emptyDraft);
  const [draftBase, setDraftBase] = useState(() => JSON.stringify(emptyDraft()));
  const [purchaseIDs, setPurchaseIDs] = useState<string[]>([]);
  const [purchaseDirty, setPurchaseDirty] = useState(false);
  const [drawerPurchaseDirty, setDrawerPurchaseDirty] = useState(false);
  const [photoDirty, setPhotoDirty] = useState(false);
  const [tagsDirty, setTagsDirty] = useState(false);
  const [fieldValuesDirty, setFieldValuesDirty] = useState(false);
  const [fieldDefsDirty, setFieldDefsDirty] = useState(false);
  const [tradeDirty, setTradeDirty] = useState(false);
  const [listingDirty, setListingDirty] = useState(false),
    [salesDirty, setSalesDirty] = useState(false);
  const [organizationDirty, setOrganizationDirty] = useState(false);
  const [formRevision, setFormRevision] = useState(0);
  const [recoveredDraft, setRecoveredDraft] = useState<RecoveredDraft | null>(null);
  const [allLocations, setAllLocations] = useState<Location[]>([]);
  const [selectedIDs, setSelectedIDs] = useState<string[]>([]);
  const [collectionSort, setCollectionSort] = useState("newest"),
    [collectionLocation, setCollectionLocation] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [authName, setAuthName] = useState("");
  const [authPassword, setAuthPassword] = useState("");
  const [setupToken, setSetupToken] = useState("");
  const [newCollectionName, setNewCollectionName] = useState("");
  const [newCollectionDescription, setNewCollectionDescription] = useState("");
  const [showCollectionForm, setShowCollectionForm] = useState(false);
  const [newLocationName, setNewLocationName] = useState("");
  const [newLocationParent, setNewLocationParent] = useState("");
  const [showLocationForm, setShowLocationForm] = useState(false);
  const [nextUsername, setNextUsername] = useState("");
  const [accountPassword, setAccountPassword] = useState("");
  const [nextPassword, setNextPassword] = useState("");
  const [archiveFile, setArchiveFile] = useState<File | null>(null);
  const selectedRequest = useRef(0);
  const drawer = useRef<HTMLDialogElement>(null);
  const drawerOpen = Boolean(selected || editor);

  const active = collections.find((c) => c.id === activeId) ?? null;
  const activeLocations = allLocations.filter((location) => location.collectionId === activeId);
  const drawerCollectionId = editor === "new" ? newItemCollectionId : selected?.collectionId;
  const drawerLocations = allLocations.filter(
    (location) => location.collectionId === drawerCollectionId,
  );
  const owner = account?.userId ?? "";
  const itemDirty = Boolean(editor) && JSON.stringify(draft) !== draftBase;
  const auxiliaryDirty =
    organizationDirty ||
    (showCollectionForm && !!(newCollectionName || newCollectionDescription)) ||
    (showLocationForm && !!newLocationName) ||
    (view === "account" &&
      !!(accountPassword || nextPassword || (account && nextUsername !== account.username)));
  const guard = useUnsavedGuard(
    itemDirty ||
      listingDirty ||
      salesDirty ||
      photoDirty ||
      tagsDirty ||
      fieldValuesDirty ||
      fieldDefsDirty ||
      tradeDirty ||
      purchaseDirty ||
      drawerPurchaseDirty ||
      auxiliaryDirty,
    () => {
      if (owner && editor) clearItemRecovery(owner);
      if (owner && selected) clearRecovery(owner, selected.id);
      if (editor) setRecoveredDraft(null);
      setListingDirty(false);
      setSalesDirty(false);
      setOrganizationDirty(false);
      setPurchaseDirty(false);
      setDrawerPurchaseDirty(false);
      setPhotoDirty(false);
      setTagsDirty(false);
      setFieldValuesDirty(false);
      setFieldDefsDirty(false);
      setTradeDirty(false);
      setNewCollectionName("");
      setNewCollectionDescription("");
      setNewLocationName("");
      setNewLocationParent("");
      setAccountPassword("");
      setNextPassword("");
      setNextUsername(account?.username ?? "");
      setFormRevision((old) => old + 1);
    },
  );
  async function openItem(id: string) {
    setListingDirty(false);
    setSalesDirty(false);
    setConfirmArchive(false);
    resetLocationForm();
    const request = ++selectedRequest.current;
    setSelected(null);
    setEditor(null);
    setError("");
    try {
      const item = await api<Item>(`/api/items/${id}`);
      if (selectedRequest.current === request) setSelected(item);
    } catch (e) {
      if (selectedRequest.current === request)
        setError(e instanceof Error ? e.message : "Could not load item");
    }
  }
  function closeDrawer() {
    if (busy) return;
    guard.request(closeDrawerNow);
  }
  function closeDrawerNow() {
    setListingDirty(false);
    setSalesDirty(false);
    setConfirmArchive(false);
    resetLocationForm();
    selectedRequest.current++;
    drawer.current?.close();
    setSelected(null);
    setEditor(null);
  }
  const openDeepLink = useEffectEvent((id: string) => openItem(id));
  const closeDrawerOnBackdrop = useEffectEvent(() => closeDrawer());
  useEffect(() => {
    if (!owner || !editor) return;
    if (!itemDirty) {
      try {
        sessionStorage.removeItem(recoveryKey(owner));
      } catch {
        /* optional storage */
      }
      return;
    }
    if (!drawerCollectionId) return;
    const value: RecoveredDraft = {
      collectionId: drawerCollectionId,
      itemId: editor === "edit" ? (selected?.id ?? "") : "",
      mode: editor,
      draft,
    };
    try {
      sessionStorage.setItem(recoveryKey(owner), JSON.stringify(value));
    } catch {
      /* Browser storage may be disabled. */
    }
  }, [owner, editor, itemDirty, draft, drawerCollectionId, selected]);

  useEffect(() => {
    if (offlineEdition) {
      void enableOfflineReload().then(
        () => setOfflineStatus("Ready to reopen offline."),
        () => setOfflineStatus("Offline caching failed. Reload while online to try again."),
      );
    }
    api<Session>("/api/session")
      .then(setSession)
      .catch((e) => setError(e.message));
  }, []);
  useEffect(() => {
    if (!session?.authenticated) return;
    api<Collection[]>("/api/collections")
      .then(setCollections)
      .catch((e) => setError(e.message));
    api<Location[]>("/api/locations")
      .then(setAllLocations)
      .catch((e) => setError(e.message));
    api<Account>("/api/account")
      .then((value) => {
        setAccount(value);
        setNextUsername(value.username);
        setRecoveredDraft(readDraft(value.userId));
      })
      .catch((e) => setError(e.message));
  }, [session?.authenticated]);
  useEffect(() => {
    if (!session?.authenticated || deepLinkHandled.current) return;
    deepLinkHandled.current = true;
    const params = new URLSearchParams(window.location.search);
    const itemId = params.get("item");
    if (itemId) queueMicrotask(() => void openDeepLink(itemId));
  }, [session?.authenticated]);
  useEffect(() => {
    document.documentElement.dataset.theme = account?.theme ?? "auto";
  }, [account?.theme]);
  useEffect(() => {
    const dialog = drawer.current;
    if (!drawerOpen || !dialog) return;
    function closeOnBackdrop(event: MouseEvent) {
      if (!dialog || event.target !== dialog) return;
      const bounds = dialog.getBoundingClientRect();
      if (
        event.clientX < bounds.left ||
        event.clientX > bounds.right ||
        event.clientY < bounds.top ||
        event.clientY > bounds.bottom
      )
        closeDrawerOnBackdrop();
    }
    dialog.addEventListener("click", closeOnBackdrop);
    dialog.showModal();
    if (editor) dialog.querySelector<HTMLInputElement>('input[name="item-title"]')?.focus();
    return () => {
      dialog.removeEventListener("click", closeOnBackdrop);
      dialog.close();
    };
  }, [drawerOpen, editor]);
  useEffect(() => {
    if (view !== "collection" || !activeId || !session?.authenticated) return;
    const controller = new AbortController();
    const timer = window.setTimeout(
      () => {
        api<InventoryPage>(
          `/api/inventory?${new URLSearchParams({ collection: activeId, q: query, sort: collectionSort, location: collectionLocation, limit: "50", offset: String(collectionOffset) })}`,
          { signal: controller.signal },
        )
          .then((found) => {
            if (!controller.signal.aborted) {
              if (found.offset > 0 && found.offset >= found.total) {
                setCollectionOffset(
                  found.total ? Math.floor((found.total - 1) / found.limit) * found.limit : 0,
                );
                return;
              }
              setItems(found.items);
              setCollectionPage(found);
              setLoading(false);
            }
          })
          .catch((e) => {
            if (!controller.signal.aborted) {
              setError(e.message);
              setLoading(false);
            }
          });
      },
      query ? 180 : 0,
    );
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [
    activeId,
    query,
    collectionSort,
    collectionLocation,
    collectionOffset,
    // Item mutations invalidate the page even when its filters stay the same.
    // oxlint-disable-next-line react/exhaustive-effect-dependencies
    dataRevision,
    view,
    session?.authenticated,
  ]);
  useEffect(() => {
    if (view !== "inventory" || !session?.authenticated) return;
    const controller = new AbortController();
    const timer = window.setTimeout(
      () => {
        const params = new URLSearchParams({
          ...inventoryFilters,
          limit: "50",
          offset: String(inventoryOffset),
        });
        api<InventoryPage>(`/api/inventory?${params}`, { signal: controller.signal })
          .then((page) => {
            if (!controller.signal.aborted) {
              if (page.offset > 0 && page.offset >= page.total) {
                setInventoryOffset(
                  page.total ? Math.floor((page.total - 1) / page.limit) * page.limit : 0,
                );
                return;
              }
              setInventoryPage(page);
              setInventoryLoading(false);
            }
          })
          .catch((failure) => {
            if (!controller.signal.aborted) {
              setError(failure.message);
              setInventoryLoading(false);
            }
          });
      },
      inventoryFilters.q ? 180 : 0,
    );
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
    // Item mutations also invalidate inventory results.
    // oxlint-disable-next-line react/exhaustive-effect-dependencies
  }, [view, session?.authenticated, inventoryFilters, inventoryOffset, dataRevision]);

  async function act(task: () => Promise<void>) {
    if (busy) return;
    setError("");
    setNotice("");
    setBusy(true);
    try {
      await task();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Something went wrong");
    } finally {
      setBusy(false);
    }
  }
  async function refreshCollections() {
    const [updatedCollections, updatedLocations] = await Promise.all([
      api<Collection[]>("/api/collections"),
      api<Location[]>("/api/locations"),
    ]);
    setCollections(updatedCollections);
    setAllLocations(updatedLocations);
  }
  async function refreshItems() {
    setDataRevision((r) => r + 1);
    if (view === "inventory") setInventoryLoading(true);
    if (view === "collection") setLoading(true);
    await refreshCollections();
  }
  function navigate(next: View, id: string | null = null) {
    guard.request(() => navigateNow(next, id));
  }
  function navigateNow(next: View, id: string | null = null) {
    setOrganizationDirty(false);
    setListingDirty(false);
    setSalesDirty(false);
    setSelectedIDs([]);
    setCollectionLocation("");
    setCollectionSort("newest");
    setConfirmArchive(false);
    selectedRequest.current++;
    setSelected(null);
    setEditor(null);
    setQuery("");
    setCollectionOffset(0);
    setCollectionPage(null);
    setError("");
    setNotice("");
    setShowCollectionForm(false);
    resetLocationForm();
    setActiveId(id);
    setView(next);
    if (next === "collection") {
      setLoading(true);
      setItems([]);
    }
    if (next === "inventory") {
      setInventoryLoading(true);
      setInventoryPage(null);
    }
  }
  function updateInventoryFilter(key: keyof typeof inventoryFilters, value: string) {
    setSelectedIDs([]);
    setInventoryFilters((old) => ({
      ...old,
      [key]: value,
      ...(key === "collection" ? { location: "" } : {}),
    }));
    setInventoryOffset(0);
    setInventoryLoading(true);
    setInventoryPage(null);
  }
  function openGuardedItem(id: string) {
    if (busy) return;
    guard.request(() => void openItem(id));
  }
  async function signIn(event: FormEvent) {
    event.preventDefault();
    await act(async () => {
      const path = session?.configured ? "/api/login" : "/api/setup";
      await api(path, {
        method: "POST",
        body: JSON.stringify(
          session?.configured
            ? { username: authName, password: authPassword }
            : { username: authName, password: authPassword, token: setupToken },
        ),
      });
      setAuthPassword("");
      setSetupToken("");
      setSession({ configured: true, authenticated: true, username: authName });
    });
  }
  function signOut() {
    guard.request(() => void signOutNow());
  }
  async function signOutNow() {
    if (owner) clearRecovery(owner);
    setRecoveredDraft(null);
    await act(async () => {
      await api("/api/logout", { method: "POST" });
      selectedRequest.current++;
      setSession({ configured: true, authenticated: false });
      setAccount(null);
      setCollections([]);
      setItems([]);
      setAllLocations([]);
      setView("overview");
      setActiveId(null);
      setSelected(null);
      setEditor(null);
    });
  }
  async function createCollection(event: FormEvent) {
    event.preventDefault();
    await act(async () => {
      const collection = await api<Collection>("/api/collections", {
        method: "POST",
        body: JSON.stringify({ name: newCollectionName, description: newCollectionDescription }),
      });
      await refreshCollections();
      setNewCollectionName("");
      setNewCollectionDescription("");
      setShowCollectionForm(false);
      navigateNow("collection", collection.id);
    });
  }
  function resetLocationForm() {
    setNewLocationName("");
    setNewLocationParent("");
    setShowLocationForm(false);
  }
  async function createLocation() {
    if (!drawerCollectionId) return;
    await act(async () => {
      const location = await api<Location>(`/api/collections/${drawerCollectionId}/locations`, {
        method: "POST",
        body: JSON.stringify({ name: newLocationName, parentId: newLocationParent }),
      });
      const parent = drawerLocations.find((place) => place.id === newLocationParent);
      location.path = parent ? `${parent.path || parent.name} / ${location.name}` : location.name;
      setAllLocations((old) =>
        [...old, location].toSorted((a, b) => (a.path || a.name).localeCompare(b.path || b.name)),
      );
      resetLocationForm();
      setDraft((old) => ({ ...old, locationId: location.id }));
    });
  }
  async function saveItem(event: FormEvent) {
    event.preventDefault();
    const another =
      (event.nativeEvent as SubmitEvent).submitter?.getAttribute("value") === "another";
    const targetCollection = drawerCollectionId;
    if (!targetCollection) return;
    await act(async () => {
      const { askingPriceText, costText, ...fields } = draft;
      const cleaned = {
        ...fields,
        askingPriceMinor: parseMoney(askingPriceText),
        costMinor: parseMoney(costText),
        details: Object.fromEntries(
          Object.entries(draft.details)
            .filter(([, value]) => value.trim())
            .map(([key, value]) => [key, value.trim()]),
        ),
      };
      if (editor === "edit" && selected) {
        await api(`/api/items/${selected.id}`, { method: "PUT", body: JSON.stringify(cleaned) });
        await openItem(selected.id);
      } else {
        const created = await api<Item>(`/api/collections/${targetCollection}/items`, {
          method: "POST",
          body: JSON.stringify(cleaned),
        });
        if (!another) await openItem(created.id);
      }
      if (owner)
        try {
          sessionStorage.removeItem(recoveryKey(owner));
        } catch {
          /* optional storage */
        }
      setRecoveredDraft(null);
      if (another) {
        const value = nextDraft(draft);
        setSelected(null);
        setDraft(value);
        setDraftBase(JSON.stringify(value));
        setEditor("new");
        requestAnimationFrame(() =>
          drawer.current?.querySelector<HTMLInputElement>('input[name="item-title"]')?.focus(),
        );
      } else setEditor(null);
      await refreshItems();
    });
  }
  function requestItemEditor(action: () => void) {
    guard.request(() => {
      if (owner && recoveredDraft) clearItemRecovery(owner);
      setRecoveredDraft(null);
      action();
    }, Boolean(recoveredDraft));
  }
  function addRelatedCopy() {
    if (!selected) return;
    const details = { ...selected.details };
    for (const key of [
      "acquiredFrom",
      "acquiredOn",
      "grader",
      "grade",
      "certNumber",
      "serial",
      "identifier",
    ])
      delete details[key];
    const value = {
      ...emptyDraft(),
      title: selected.title,
      familyId: selected.familyId,
      kind: selected.kind,
      details,
      currency: selected.currency,
    };
    setDraft(value);
    setDraftBase(JSON.stringify(value));
    setNewItemCollectionId(selected.collectionId);
    setEditor("new");
  }
  async function archiveItem() {
    if (!selected) return;
    await act(async () => {
      await api(`/api/items/${selected.id}`, { method: "DELETE" });
      closeDrawerNow();
      await refreshItems();
    });
  }
  async function restoreItem() {
    if (!selected) return;
    const itemId = selected.id;
    const request = selectedRequest.current;
    await act(async () => {
      await api(`/api/items/${itemId}/restore`, { method: "POST" });
      if (selectedRequest.current === request) await openItem(itemId);
      await refreshItems();
      setNotice("Item restored to its collection.");
    });
  }

  async function saveTheme(theme: Theme) {
    await act(async () => {
      const updated = await api<Account>("/api/account", {
        method: "PATCH",
        body: JSON.stringify({ theme }),
      });
      setAccount(updated);
      setNotice("Theme saved.");
    });
  }
  async function saveAccount(event: FormEvent) {
    event.preventDefault();
    await act(async () => {
      const updated = await api<Account>("/api/account", {
        method: "PATCH",
        body: JSON.stringify({
          username: nextUsername,
          currentPassword: accountPassword,
          ...(nextPassword ? { newPassword: nextPassword } : {}),
        }),
      });
      setAccount(updated);
      setSession((old) => (old ? { ...old, username: updated.username } : old));
      setAccountPassword("");
      setNextPassword("");
      setNotice("Account updated.");
    });
  }
  async function resumeDraft() {
    if (!recoveredDraft) return;
    const saved = recoveredDraft;
    if (!collections.some((collection) => collection.id === saved.collectionId)) {
      setError("The draft collection is no longer available.");
      return;
    }
    navigateNow("collection", saved.collectionId);
    const request = ++selectedRequest.current;
    try {
      if (saved.mode === "edit") {
        const item = await api<Item>(`/api/items/${saved.itemId}`);
        if (request !== selectedRequest.current) return;
        if (item.archivedAt || item.collectionId !== saved.collectionId)
          throw new Error("Restore the archived item before recovering this draft.");
        setSelected(item);
      }
      setDraft(saved.draft);
      setDraftBase(JSON.stringify(emptyDraft()));
      setNewItemCollectionId(saved.collectionId);
      setEditor(saved.mode);
      setRecoveredDraft(null);
    } catch (failure) {
      if (request === selectedRequest.current)
        setError(failure instanceof Error ? failure.message : "Could not recover draft");
    }
  }
  async function importArchive(event: FormEvent) {
    event.preventDefault();
    if (!archiveFile) return;
    if (
      !window.confirm(
        "Import this archive? Its collections and items will be added as copies. Importing the same archive twice will add them twice.",
      )
    )
      return;
    await act(async () => {
      const body = new FormData();
      body.append("archive", archiveFile);
      const result = await api<ImportResult>("/api/archive/import", { method: "POST", body });
      await refreshCollections();
      setArchiveFile(null);
      const input = document.getElementById("archive-file") as HTMLInputElement | null;
      if (input) input.value = "";
      setNotice(
        `Imported ${result.collections} collections, ${result.items} items, ${result.photos} photos, ${result.listings} listings, and ${result.sales} sales.`,
      );
    });
  }

  if (!session)
    return (
      <div className="loading-screen">
        <BrandMark size={52} />
        <p>Loading catalog…</p>
        {error && <p className="error">{error}</p>}
      </div>
    );
  if (!session.authenticated)
    return (
      <main className="auth-shell">
        <div className="auth-card">
          <div className="brand auth-brand">
            <BrandMark />
            <span className="brand-wordmark">
              Shoal Catalog<small>Personal collections</small>
            </span>
          </div>
          <h1>{session.configured ? "Sign in" : "Set up your catalog"}</h1>
          <p className="muted">
            {session.configured
              ? "Sign in to access your catalog."
              : offlineEdition
                ? "Create an account for the catalog stored in this browser."
                : "Create the owner account for this installation."}
          </p>
          <form onSubmit={signIn} className="stack">
            <Field label="Username">
              <input
                autoComplete="username"
                value={authName}
                onChange={(e) => setAuthName(e.target.value)}
                required
                minLength={3}
                maxLength={40}
              />
            </Field>
            <Field label="Password">
              <input
                type="password"
                autoComplete={session.configured ? "current-password" : "new-password"}
                value={authPassword}
                onChange={(e) => setAuthPassword(e.target.value)}
                required
                aria-describedby={session.configured ? undefined : "setup-password-length"}
                minLength={session.configured ? undefined : passwordMinLength}
                maxLength={256}
              />
            </Field>
            {!session.configured && (
              <p id="setup-password-length" className="hint">
                Use at least {passwordMinLength} characters.
              </p>
            )}
            {!session.configured && !offlineEdition && (
              <Field label="Setup token">
                <input
                  type="password"
                  value={setupToken}
                  onChange={(e) => setSetupToken(e.target.value)}
                  required
                />
              </Field>
            )}
            <button className="button primary" disabled={busy}>
              {session.configured ? "Sign in" : "Create account"}
            </button>
          </form>
          {offlineEdition && offlineStatus && <output className="hint">{offlineStatus}</output>}
          {error && (
            <p className="error" role="alert">
              {error}
            </p>
          )}
        </div>
      </main>
    );

  const totalItems = collections.reduce((sum, collection) => sum + collection.count, 0);

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <button className="brand brand-button" onClick={() => navigate("overview")}>
          <BrandMark />
          <span className="brand-wordmark">
            Shoal Catalog<small>Personal collections</small>
          </span>
        </button>
        <div className="nav-label">Workspace</div>
        <nav aria-label="Main navigation">
          <button
            className={`nav-link nav-overview${view === "overview" ? " current" : ""}`}
            onClick={() => navigate("overview")}
          >
            <Icon name="overview" />
            Overview
          </button>
          <button
            className={`nav-link nav-inventory${view === "inventory" ? " current" : ""}`}
            onClick={() => navigate("inventory")}
            aria-label="Inventory & listings"
          >
            <Icon name="inventory" />
            <span className="nav-full">Inventory & listings</span>
            <span className="nav-compact">Inventory</span>
          </button>
          <div className="nav-heading">
            Collections <span>{collections.length}</span>
          </div>
          <div className="collection-nav">
            {collections.map((c) => (
              <button
                key={c.id}
                className={`nav-link collection-link${view === "collection" && activeId === c.id ? " current" : ""}`}
                onClick={() => navigate("collection", c.id)}
                title={c.name}
              >
                <Icon name="collection" size={16} />
                <span>{c.name}</span>
                <small>{c.count}</small>
              </button>
            ))}
          </div>
          <button
            className={`nav-link nav-inventory${view === "acquisitions" ? " current" : ""}`}
            onClick={() => {
              if (!busy)
                guard.request(() => {
                  setPurchaseIDs([]);
                  navigateNow("acquisitions");
                });
            }}
          >
            <Icon name="package" />
            <span>Purchases</span>
          </button>
          <button
            className={`nav-link nav-inventory${view === "duplicates" ? " current" : ""}`}
            onClick={() => navigate("duplicates")}
          >
            <Icon name="copy" />
            <span>Duplicate review</span>
          </button>
          <button
            className={`nav-link nav-inventory${view === "trades" ? " current" : ""}`}
            onClick={() => navigate("trades")}
          >
            <Icon name="sale" />
            <span>Trades</span>
          </button>
          <button
            className={`nav-link nav-inventory${view === "ledger" ? " current" : ""}`}
            onClick={() => navigate("ledger")}
          >
            <Icon name="sale" />
            <span>Sales ledger</span>
          </button>
          <button
            className={`nav-link nav-inventory${view === "transfer" ? " current" : ""}`}
            onClick={() => navigate("transfer")}
          >
            <Icon name="upload" />
            <span>Import & export</span>
          </button>
          <button
            className={`nav-link nav-account${view === "account" ? " current" : ""}`}
            onClick={() => navigate("account")}
            aria-label="Account & preferences"
          >
            <Icon name="account" />
            <span className="nav-full">Account & preferences</span>
            <span className="nav-compact">Account</span>
          </button>
        </nav>
        <div className="sidebar-bottom">
          <div className="signed-in">
            Signed in as <strong>{account?.username ?? session.username}</strong>
          </div>
          <button className="button signout" onClick={signOut} disabled={busy}>
            <Icon name="signOut" />
            Sign out
          </button>
        </div>
      </aside>
      <main className="main-area">
        {error && (
          <div className="banner error" role="alert">
            <Icon name="alert" />
            {error}
            <button onClick={() => setError("")} aria-label="Dismiss error">
              <Icon name="close" size={16} />
            </button>
          </div>
        )}
        {notice && (
          <output className="banner notice">
            <Icon name="check" />
            {notice}
            <button onClick={() => setNotice("")} aria-label="Dismiss message">
              <Icon name="close" size={16} />
            </button>
          </output>
        )}
        {recoveredDraft && !editor && (
          <div className="banner notice">
            <span>An interrupted item draft is available.</span>
            <button
              className="button secondary"
              onClick={() => guard.request(() => void resumeDraft())}
            >
              Resume draft
            </button>
            <button
              className="button quiet"
              onClick={() => {
                if (owner) clearItemRecovery(owner);
                setRecoveredDraft(null);
              }}
            >
              Discard saved draft
            </button>
          </div>
        )}
        {view === "transfer" && (
          <TransferPanel
            key={owner}
            owner={owner}
            collections={collections}
            onImported={refreshCollections}
          />
        )}
        {view === "overview" && (
          <div className="page" data-view="overview">
            <div className="page-head">
              <div>
                <p className="eyebrow">Catalog</p>
                <h1>Overview</h1>
                <p className="muted">
                  {collections.length} {collections.length === 1 ? "collection" : "collections"} ·{" "}
                  {totalItems} {totalItems === 1 ? "item" : "items"}
                </p>
              </div>
              <button className="button primary" onClick={() => setShowCollectionForm(true)}>
                <Icon name="plus" />
                New collection
              </button>
            </div>
            {showCollectionForm && (
              <form className="panel compact-form" onSubmit={createCollection}>
                <h2>New collection</h2>
                <div className="form-grid">
                  <Field label="Name">
                    <input
                      value={newCollectionName}
                      onChange={(e) => setNewCollectionName(e.target.value)}
                      required
                      maxLength={100}
                    />
                  </Field>
                  <Field label="Description">
                    <input
                      value={newCollectionDescription}
                      onChange={(e) => setNewCollectionDescription(e.target.value)}
                      maxLength={1000}
                    />
                  </Field>
                </div>
                <div className="actions">
                  <button className="button primary" disabled={busy}>
                    <Icon name="plus" />
                    Create collection
                  </button>
                  <button
                    type="button"
                    className="button quiet"
                    onClick={() => guard.request(() => setShowCollectionForm(false))}
                  >
                    Cancel
                  </button>
                </div>
              </form>
            )}
            <div className="section-head">
              <h2 className="section-title">
                <Icon name="collection" size={20} />
                Collections
              </h2>
            </div>
            {collections.length === 0 ? (
              <div className="empty panel">
                <Icon name="collection" size={45} />
                <h2>No collections yet</h2>
                <p>Create a collection to start recording items.</p>
              </div>
            ) : (
              <div className="collection-grid">
                {collections.map((c) => (
                  <button
                    className="collection-card"
                    key={c.id}
                    onClick={() => navigate("collection", c.id)}
                  >
                    <span className="collection-glyph">
                      <Icon name="collection" size={25} />
                    </span>
                    <strong>{c.name}</strong>
                    <span className="muted">{c.description || "No description"}</span>
                    <span className="card-foot">
                      {c.count} {c.count === 1 ? "item" : "items"}
                      <Icon name="arrowRight" size={18} />
                    </span>
                  </button>
                ))}
              </div>
            )}
          </div>
        )}
        {view === "acquisitions" && (
          <div className="page">
            <div className="page-head">
              <div>
                <p className="eyebrow">Collection records</p>
                <h1>Acquisitions & receipts</h1>
                <p className="muted">
                  Keep purchase provenance and original receipts with your inventory.
                </p>
              </div>
            </div>
            <Acquisitions
              key={`purchases-${formRevision}`}
              onBusyChange={setBusy}
              refresh={dataRevision}
              itemIds={purchaseIDs}
              onOpen={openGuardedItem}
              onChanged={async () => {
                await refreshItems();
              }}
              onDirtyChange={setPurchaseDirty}
            />
          </div>
        )}
        {view === "duplicates" && (
          <DuplicateReview
            refresh={dataRevision}
            onOpen={openGuardedItem}
            collections={collections}
            locations={allLocations}
          />
        )}
        {view === "ledger" && <SalesLedger refresh={dataRevision} onOpen={openGuardedItem} />}
        {view === "trades" && (
          <Trades
            key={`trades-${owner}-${formRevision}`}
            owner={owner}
            collections={collections}
            onDirtyChange={setTradeDirty}
            onOpen={openGuardedItem}
            onChanged={async () => {
              await refreshItems();
              await refreshCollections();
            }}
          />
        )}
        {view === "inventory" && (
          <div className="page inventory-page" data-view="inventory">
            <div className="page-head">
              <div>
                <p className="eyebrow">Workspace</p>
                <h1>Inventory & listings</h1>
                <p className="muted">
                  Browse stock, prices, and listing progress across collections.
                </p>
              </div>
            </div>
            <SavedViews
              filters={inventoryFilters}
              onApply={(filters) => {
                setInventoryFilters(filters);
                setInventoryOffset(0);
                setSelectedIDs([]);
                setInventoryPage(null);
                setInventoryLoading(true);
              }}
            />
            <div className="panel inventory-filters">
              <div className="form-grid">
                <Field label="Search">
                  <span className="input-with-icon">
                    <Icon name="search" size={18} />
                    <input
                      placeholder="Title, SKU, or detail"
                      value={inventoryFilters.q}
                      maxLength={100}
                      onChange={(e) => updateInventoryFilter("q", e.target.value)}
                    />
                  </span>
                </Field>
                <Field label="Search mode">
                  <select
                    value={inventoryFilters.search}
                    onChange={(e) => updateInventoryFilter("search", e.target.value)}
                  >
                    <option value="">Contains</option>
                    <option value="fulltext">Full text (word prefixes)</option>
                  </select>
                </Field>
                <Field label="Tag">
                  <input
                    maxLength={80}
                    value={inventoryFilters.tag}
                    onChange={(e) => updateInventoryFilter("tag", e.target.value)}
                  />
                </Field>
                <Field label="Collection">
                  <select
                    value={inventoryFilters.collection}
                    onChange={(e) => updateInventoryFilter("collection", e.target.value)}
                  >
                    <option value="">All collections</option>
                    {inventoryFilters.collection &&
                      !collections.some((c) => c.id === inventoryFilters.collection) && (
                        <option value={inventoryFilters.collection}>Unavailable collection</option>
                      )}
                    {collections.map((collection) => (
                      <option key={collection.id} value={collection.id}>
                        {collection.name}
                      </option>
                    ))}
                  </select>
                </Field>
                <Field label="Storage location">
                  <select
                    value={inventoryFilters.location}
                    onChange={(e) => updateInventoryFilter("location", e.target.value)}
                  >
                    <option value="">All locations</option>
                    <option value="none">No location</option>
                    {inventoryFilters.location &&
                      inventoryFilters.location !== "none" &&
                      !allLocations.some(
                        (location) =>
                          location.id === inventoryFilters.location &&
                          (!inventoryFilters.collection ||
                            location.collectionId === inventoryFilters.collection),
                      ) && <option value={inventoryFilters.location}>Unavailable location</option>}
                    {allLocations
                      .filter(
                        (location) =>
                          !inventoryFilters.collection ||
                          location.collectionId === inventoryFilters.collection,
                      )
                      .map((location) => (
                        <option key={location.id} value={location.id}>
                          {
                            collections.find(
                              (collection) => collection.id === location.collectionId,
                            )?.name
                          }{" "}
                          / {locationLabel(location, allLocations)}
                        </option>
                      ))}
                  </select>
                </Field>
                <Field label="Sort inventory">
                  <select
                    value={inventoryFilters.sort}
                    onChange={(e) => updateInventoryFilter("sort", e.target.value)}
                  >
                    {sortOptions.map(([value, label]) => (
                      <option key={value} value={value}>
                        {label}
                      </option>
                    ))}
                  </select>
                </Field>
                <Field label="Item status">
                  <select
                    value={inventoryFilters.status}
                    onChange={(e) => updateInventoryFilter("status", e.target.value)}
                  >
                    <option value="">All statuses</option>
                    {statuses.map((status) => (
                      <option key={status} value={status}>
                        {status[0].toUpperCase() + status.slice(1)}
                      </option>
                    ))}
                  </select>
                </Field>
                <Field label="Listing state">
                  <select
                    value={inventoryFilters.listing}
                    onChange={(e) => updateInventoryFilter("listing", e.target.value)}
                  >
                    <option value="">All listings</option>
                    <option value="none">No listing</option>
                    <option value="draft">Draft</option>
                    <option value="ready">Ready</option>
                    <option value="posted">Posted</option>
                    <option value="ended">Ended</option>
                  </select>
                </Field>
                <Field label="Type">
                  <select
                    value={inventoryFilters.kind}
                    onChange={(e) => updateInventoryFilter("kind", e.target.value)}
                  >
                    <option value="">All types</option>
                    {kinds.map((kind) => (
                      <option key={kind}>{kind}</option>
                    ))}
                  </select>
                </Field>
                <Field label="Records">
                  <select
                    value={inventoryFilters.archived}
                    onChange={(e) => updateInventoryFilter("archived", e.target.value)}
                  >
                    <option value="false">Current items</option>
                    <option value="true">Archived items</option>
                  </select>
                </Field>
              </div>
            </div>
            <div className="inventory-summary">
              <h2 className="section-title">
                <Icon name="inventory" size={20} />
                {inventoryLoading
                  ? "Loading inventory…"
                  : `${inventoryPage?.total ?? 0} matching ${inventoryPage?.total === 1 ? "item" : "items"}`}
              </h2>
              <span className="muted">
                {inventoryPage && !inventoryLoading && inventoryPage.total > 0
                  ? `Showing ${inventoryPage.offset + 1}–${inventoryPage.offset + inventoryPage.items.length}`
                  : ""}
              </span>
            </div>
            <div className="inventory-actions">
              <CatalogDownload
                className="button quiet"
                download
                href={`/api/inventory/export?${new URLSearchParams({ ...inventoryFilters, format: "csv" })}`}
              >
                Export filtered CSV
              </CatalogDownload>
              <CatalogDownload
                className="button quiet"
                download
                href={`/api/inventory/export?${new URLSearchParams({ ...inventoryFilters, format: "json" })}`}
              >
                Export filtered JSON
              </CatalogDownload>
              {inventoryFilters.archived === "false" && inventoryPage && (
                <label>
                  <input
                    type="checkbox"
                    checked={
                      inventoryPage.items.length > 0 &&
                      inventoryPage.items.every((item) => selectedIDs.includes(item.id))
                    }
                    onChange={(event) =>
                      setSelectedIDs((old) =>
                        event.target.checked
                          ? [...new Set([...old, ...inventoryPage.items.map((item) => item.id)])]
                          : old.filter((id) => !inventoryPage.items.some((item) => item.id === id)),
                      )
                    }
                  />{" "}
                  Select this page
                </label>
              )}
            </div>
            <div className="inventory-selection-actions">
              {selectedIDs.length > 0 && (
                <button
                  className="button secondary"
                  disabled={selectedIDs.length > 200}
                  onClick={() => {
                    const ids = [...selectedIDs];
                    navigate("acquisitions");
                    setPurchaseIDs(ids);
                  }}
                >
                  Link selection to a purchase
                </button>
              )}
              <PrintTools ids={selectedIDs} locations={allLocations} collections={collections} />
            </div>
            {selectedIDs.length > 0 && (
              <BulkTools
                ids={selectedIDs}
                collections={collections}
                locations={allLocations}
                onSaved={async () => {
                  setSelectedIDs([]);
                  await refreshItems();
                }}
              />
            )}
            {inventoryLoading ? (
              <output className="empty panel">Loading inventory…</output>
            ) : !inventoryPage || inventoryPage.items.length === 0 ? (
              <div className="empty panel">
                <Icon name="inventory" size={45} />
                <h2>No matching items</h2>
                <p>
                  {inventoryFilters.archived === "true"
                    ? "Archived items appear here and can be restored to their collection."
                    : "Change the filters or add items to a collection."}
                </p>
              </div>
            ) : (
              <div className="inventory-table">
                <div className="inventory-table-head">
                  <span>Item</span>
                  <span>SKU</span>
                  <span>Collection</span>
                  <span>Qty</span>
                  <span>Asking</span>
                  <span>Status</span>
                  <span>Listing</span>
                </div>
                {inventoryPage.items.map((item) => (
                  <div key={item.id} className="inventory-select-row">
                    {!item.archivedAt && (
                      <input
                        type="checkbox"
                        aria-label={`Select ${item.title}`}
                        checked={selectedIDs.includes(item.id)}
                        onChange={(event) =>
                          setSelectedIDs((old) =>
                            event.target.checked
                              ? [...old, item.id]
                              : old.filter((id) => id !== item.id),
                          )
                        }
                      />
                    )}
                    <button
                      className="inventory-row"
                      data-kind={item.kind}
                      key={item.id}
                      onClick={() => openGuardedItem(item.id)}
                    >
                      <span className="inventory-item">
                        <span className="inventory-thumb">
                          {item.photos[0] ? (
                            <CatalogImage
                              src={item.photos[0].thumbnailUrl ?? item.photos[0].url}
                              alt=""
                            />
                          ) : (
                            <Icon name={itemIcon(item.kind)} size={22} />
                          )}
                        </span>
                        <span>
                          <strong>
                            {item.title}{" "}
                            {item.archivedAt && <span className="archived-label">Archived</span>}
                          </strong>
                          <small>
                            {[item.kind, variantLabel(item), item.condition]
                              .filter(Boolean)
                              .join(" · ")}
                          </small>
                        </span>
                      </span>
                      <span>
                        <small className="inventory-mobile-label">SKU</small>
                        {item.sku || "—"}
                      </span>
                      <span>
                        <small className="inventory-mobile-label">Collection</small>
                        {collections.find((collection) => collection.id === item.collectionId)
                          ?.name ?? "Collection"}
                      </span>
                      <span>
                        <small className="inventory-mobile-label">Quantity</small>
                        {item.remainingQuantity} / {item.quantity}
                      </span>
                      <span>
                        <small className="inventory-mobile-label">Asking</small>
                        {moneyLabel(item.askingPriceMinor, item.currency)}
                      </span>
                      <span>
                        <small className="inventory-mobile-label">Item status</small>
                        <b className={`status status-${item.status}`}>{item.status}</b>
                      </span>
                      <span>
                        <small className="inventory-mobile-label">Listing</small>
                        <b
                          className={`status listing-status status-${item.listingState || "none"}`}
                        >
                          {item.listingState || "none"}
                        </b>
                      </span>
                    </button>
                  </div>
                ))}
              </div>
            )}
            <Pagination
              page={inventoryPage}
              loading={inventoryLoading}
              onPage={(offset) => {
                setInventoryOffset(offset);
                setInventoryLoading(true);
              }}
            />
          </div>
        )}
        {view === "collection" && (
          <div className="page" data-view="collection">
            <div className="page-head">
              <div>
                <button className="breadcrumb" onClick={() => navigate("overview")}>
                  <Icon name="arrowLeft" size={15} />
                  Collections
                </button>
                <h1>{active?.name ?? "Collection"}</h1>
                {active?.description && <p className="muted">{active.description}</p>}
              </div>
              <button
                className="button primary"
                onClick={() =>
                  requestItemEditor(() => {
                    const value = emptyDraft();
                    setDraft(value);
                    setDraftBase(JSON.stringify(value));
                    setSelected(null);
                    setNewItemCollectionId(activeId);
                    setEditor("new");
                  })
                }
              >
                <Icon name="plus" />
                Add item
              </button>
            </div>
            {active && (
              <OrganizationPanel
                key={`${active.id}:${formRevision}`}
                onDirtyChange={setOrganizationDirty}
                request={guard.request}
                collection={active}
                locations={activeLocations}
                onSaved={refreshItems}
              />
            )}
            {active && (
              <FieldDefinitions
                key={`definitions-${active.id}-${formRevision}`}
                collectionId={active.id}
                onDirtyChange={setFieldDefsDirty}
              />
            )}
            <div className="toolbar">
              <label className="search">
                <span className="sr-only">Search items</span>
                <Icon name="search" size={18} />
                <input
                  placeholder="Search title, notes, or details"
                  value={query}
                  maxLength={100}
                  onChange={(e) => {
                    setQuery(e.target.value);
                    setCollectionOffset(0);
                    setCollectionPage(null);
                    setLoading(true);
                    setItems([]);
                  }}
                />
              </label>
              <Field label="Location">
                <select
                  value={collectionLocation}
                  onChange={(event) => {
                    setCollectionLocation(event.target.value);
                    setCollectionOffset(0);
                    setLoading(true);
                  }}
                >
                  <option value="">All locations</option>
                  <option value="none">No location</option>
                  {activeLocations.map((location) => (
                    <option key={location.id} value={location.id}>
                      {locationLabel(location, activeLocations)}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="Sort items">
                <select
                  value={collectionSort}
                  onChange={(event) => {
                    setCollectionSort(event.target.value);
                    setCollectionOffset(0);
                    setLoading(true);
                  }}
                >
                  {sortOptions.map(([value, label]) => (
                    <option key={value} value={value}>
                      {label}
                    </option>
                  ))}
                </select>
              </Field>
              <span className="toolbar-count">
                {loading
                  ? "Loading…"
                  : `${collectionPage?.total ?? 0} ${collectionPage?.total === 1 ? "item" : "items"}`}
              </span>
            </div>
            {loading ? (
              <output className="empty panel">Loading items…</output>
            ) : items.length === 0 ? (
              <div className="empty panel">
                <Icon name="card" size={45} />
                <h2>{query ? "No matching items" : "No items yet"}</h2>
                <p>{query ? "Try a different search." : "Add an item to this collection."}</p>
              </div>
            ) : (
              <div className="item-grid">
                {items.map((item) => (
                  <button
                    className="item-card"
                    data-kind={item.kind}
                    key={item.id}
                    onClick={() => openGuardedItem(item.id)}
                  >
                    <div className="item-image">
                      {item.photos[0] ? (
                        <CatalogImage
                          src={item.photos[0].thumbnailUrl ?? item.photos[0].url}
                          alt=""
                        />
                      ) : (
                        <Icon name={itemIcon(item.kind)} size={48} />
                      )}
                    </div>
                    <div className="item-card-body">
                      <span className="item-kind">{item.kind}</span>
                      <strong>{item.title}</strong>
                      {variantLabel(item) && (
                        <small className="item-variant">{variantLabel(item)}</small>
                      )}
                      <div className="item-meta">
                        <span>{item.condition || "Condition unrecorded"}</span>
                        <span className={`status status-${item.status}`}>{item.status}</span>
                      </div>
                    </div>
                  </button>
                ))}
              </div>
            )}
            <Pagination
              page={collectionPage}
              loading={loading}
              onPage={(offset) => {
                setCollectionOffset(offset);
                setLoading(true);
              }}
            />
          </div>
        )}
        {view === "account" && (
          <div className="page account-page" data-view="account">
            <div className="page-head">
              <div>
                <p className="eyebrow">Settings</p>
                <h1>Account & preferences</h1>
              </div>
            </div>
            <section className="panel account-section account-appearance">
              <h2 className="panel-title">
                <Icon name="screen" size={20} />
                Appearance
              </h2>
              <p className="muted">Choose how Shoal Catalog looks when you sign in.</p>
              <fieldset className="theme-options">
                <legend className="sr-only">Theme preference</legend>
                {(["auto", "light", "dark"] as Theme[]).map((theme) => (
                  <button
                    key={theme}
                    className={`theme-option${account?.theme === theme ? " selected" : ""}`}
                    data-theme-option={theme}
                    onClick={() => void saveTheme(theme)}
                    disabled={busy}
                    aria-pressed={account?.theme === theme}
                  >
                    <Icon
                      name={theme === "auto" ? "screen" : theme === "light" ? "sun" : "moon"}
                      size={21}
                    />
                    <strong>
                      {theme === "auto" ? "Auto" : theme === "light" ? "Light" : "Dark"}
                    </strong>
                    <small>
                      {theme === "auto"
                        ? "Use device setting"
                        : theme === "light"
                          ? "Light colors"
                          : "Dark colors"}
                    </small>
                  </button>
                ))}
              </fieldset>
              <p className="hint">Auto follows your device's appearance setting.</p>
            </section>
            <section className="panel account-section account-identity">
              <h2 className="panel-title">
                <Icon name="account" size={20} />
                Account
              </h2>
              <p className="muted">
                Update your username or password. Enter your current password to save.
              </p>
              <form onSubmit={saveAccount} className="form-grid">
                <Field label="Username">
                  <input
                    autoComplete="username"
                    value={nextUsername}
                    onChange={(e) => setNextUsername(e.target.value)}
                    required
                    minLength={3}
                    maxLength={40}
                  />
                </Field>
                <Field label="Current password">
                  <input
                    type="password"
                    autoComplete="current-password"
                    value={accountPassword}
                    onChange={(e) => setAccountPassword(e.target.value)}
                    required
                  />
                </Field>
                <Field label="New password (optional)">
                  <input
                    type="password"
                    autoComplete="new-password"
                    value={nextPassword}
                    onChange={(e) => setNextPassword(e.target.value)}
                    minLength={passwordMinLength}
                  />
                </Field>
                <div className="form-submit">
                  <button className="button primary" disabled={busy}>
                    Save account
                  </button>
                </div>
              </form>
            </section>
            <section className="panel account-section account-archive">
              <h2 className="panel-title">
                <Icon name="archive" size={20} />
                Archive
              </h2>
              <p className="muted">
                Download a full backup or import a Shoal Catalog archive into this account.
              </p>
              <div className="archive-actions">
                <CatalogDownload
                  className="button secondary tone-warm"
                  href="/api/archive"
                  download
                >
                  <Icon name="download" />
                  Download archive
                </CatalogDownload>
                <form onSubmit={importArchive} className="archive-import">
                  <Field label="Import archive (.zip)">
                    <input
                      id="archive-file"
                      type="file"
                      accept=".zip,application/zip"
                      onChange={(e) => setArchiveFile(e.target.files?.[0] ?? null)}
                      required
                    />
                  </Field>
                  <button className="button primary" disabled={busy || !archiveFile}>
                    <Icon name="upload" />
                    Import archive
                  </button>
                </form>
              </div>
              {offlineEdition && (
                <p className="hint">
                  This catalog is stored in this browser. Keep a downloaded archive in case you
                  clear site data. {offlineStatus}
                </p>
              )}
              <p className="hint">
                Import adds copies of the archived collections and items. Reimporting the same file
                adds another copy.
              </p>
            </section>
          </div>
        )}
      </main>
      {(selected || editor) && (
        <>
          <dialog
            ref={drawer}
            onCancel={(event) => {
              event.preventDefault();
              closeDrawer();
            }}
            className="drawer"
            data-kind={selected?.kind ?? draft.kind}
            aria-modal="true"
            aria-label={editor ? (editor === "new" ? "Add item" : "Edit item") : selected?.title}
          >
            <div className="drawer-head">
              <div>
                <p className="eyebrow">
                  {editor === "new" ? "New item" : editor === "edit" ? "Edit item" : selected?.kind}
                </p>
                <h2>
                  {editor === "new"
                    ? "Add item"
                    : editor === "edit"
                      ? "Edit item"
                      : selected?.title}
                </h2>
              </div>
              <button
                className="icon-button"
                onClick={closeDrawer}
                disabled={busy}
                aria-label="Close"
              >
                <Icon name="close" size={19} />
              </button>
            </div>
            {error && (
              <p className="error drawer-error" role="alert">
                {error}
              </p>
            )}
            {editor ? (
              <form onSubmit={saveItem} className="drawer-body">
                <fieldset className="panel-controls" disabled={busy}>
                  {drawerCollectionId && (
                    <TemplateControls
                      collectionId={drawerCollectionId}
                      draft={draft}
                      onApply={(value) => guard.request(() => setDraft(value))}
                    />
                  )}
                  <div className="form-grid">
                    <Field label="Title" wide>
                      <input
                        name="item-title"
                        value={draft.title}
                        onChange={(e) => setDraft({ ...draft, title: e.target.value })}
                        required
                        maxLength={160}
                      />
                    </Field>
                    <Field label="Type">
                      <select
                        value={draft.kind}
                        onChange={(e) => setDraft({ ...draft, kind: e.target.value })}
                      >
                        {kinds.map((kind) => (
                          <option key={kind}>{kind}</option>
                        ))}
                      </select>
                    </Field>
                    <Field label="Quantity">
                      <input
                        type="number"
                        min={1}
                        max={1000000}
                        value={draft.quantity}
                        onChange={(e) => setDraft({ ...draft, quantity: Number(e.target.value) })}
                        required
                      />
                    </Field>
                    <Field label="Condition">
                      <input
                        value={draft.condition}
                        onChange={(e) => setDraft({ ...draft, condition: e.target.value })}
                        maxLength={100}
                        placeholder="e.g. Near Mint, CIB"
                      />
                    </Field>
                    <Field label="Status">
                      <select
                        value={draft.status}
                        onChange={(e) => setDraft({ ...draft, status: e.target.value })}
                      >
                        {statuses.map((status) => (
                          <option key={status} value={status}>
                            {status[0].toUpperCase() + status.slice(1)}
                          </option>
                        ))}
                      </select>
                    </Field>
                    <Field label="Location">
                      <select
                        value={draft.locationId}
                        onChange={(e) => setDraft({ ...draft, locationId: e.target.value })}
                      >
                        <option value="">No location</option>
                        {drawerLocations.map((location) => (
                          <option key={location.id} value={location.id}>
                            {locationLabel(location, drawerLocations)}
                          </option>
                        ))}
                      </select>
                    </Field>
                    <div className="field location-add">
                      <button
                        type="button"
                        className="text-button"
                        onClick={() => setShowLocationForm(!showLocationForm)}
                      >
                        <Icon name="plus" size={15} />
                        Add location
                      </button>
                    </div>
                  </div>
                  {showLocationForm && (
                    <div className="inline-form">
                      <Field label="Location name">
                        <input
                          value={newLocationName}
                          onKeyDown={(event) => {
                            if (event.key === "Enter") {
                              event.preventDefault();
                              void createLocation();
                            }
                          }}
                          onChange={(e) => setNewLocationName(e.target.value)}
                          maxLength={100}
                        />
                      </Field>
                      <Field label="Inside location">
                        <select
                          value={newLocationParent}
                          onChange={(e) => setNewLocationParent(e.target.value)}
                        >
                          <option value="">Top level</option>
                          {drawerLocations.map((place) => (
                            <option key={place.id} value={place.id}>
                              {locationLabel(place, drawerLocations)}
                            </option>
                          ))}
                        </select>
                      </Field>
                      <button
                        type="button"
                        className="button secondary"
                        onClick={() => void createLocation()}
                        disabled={busy || !newLocationName.trim()}
                      >
                        <Icon name="plus" />
                        Create
                      </button>
                    </div>
                  )}
                  <h3>Inventory</h3>
                  <div className="form-grid">
                    <Field label="SKU">
                      <input
                        value={draft.sku}
                        onChange={(e) => setDraft({ ...draft, sku: e.target.value })}
                        maxLength={80}
                        placeholder="Optional stock code"
                      />
                    </Field>
                    <Field label="Currency">
                      <select
                        value={draft.currency}
                        onChange={(e) => setDraft({ ...draft, currency: e.target.value })}
                      >
                        {currencies.map((currency) => (
                          <option key={currency}>{currency}</option>
                        ))}
                      </select>
                    </Field>
                    <Field label="Asking price">
                      <input
                        inputMode="decimal"
                        value={draft.askingPriceText}
                        onChange={(e) => setDraft({ ...draft, askingPriceText: e.target.value })}
                        placeholder="0.00"
                      />
                    </Field>
                    <Field label="Acquisition cost">
                      <input
                        inputMode="decimal"
                        value={draft.costText}
                        onChange={(e) => setDraft({ ...draft, costText: e.target.value })}
                        placeholder="0.00"
                      />
                    </Field>
                  </div>
                  <h3>Collectible details</h3>
                  <div className="form-grid">
                    {[...(detailFields[draft.kind] ?? detailFields.Other), ...commonFields]
                      .filter(
                        ([key], index, all) =>
                          all.findIndex(([candidate]) => candidate === key) === index,
                      )
                      .map(([key, label]) => (
                        <Field key={key} label={label}>
                          <input
                            value={draft.details[key] ?? ""}
                            onChange={(e) =>
                              setDraft({
                                ...draft,
                                details: { ...draft.details, [key]: e.target.value },
                              })
                            }
                            maxLength={200}
                          />
                        </Field>
                      ))}
                    {Object.keys(draft.details)
                      .filter(
                        (key) =>
                          ![
                            ...(detailFields[draft.kind] ?? detailFields.Other),
                            ...commonFields,
                          ].some(([known]) => known === key),
                      )
                      .map((key) => (
                        <Field key={key} label={key}>
                          <input
                            value={draft.details[key]}
                            onChange={(e) =>
                              setDraft({
                                ...draft,
                                details: { ...draft.details, [key]: e.target.value },
                              })
                            }
                            maxLength={200}
                          />
                        </Field>
                      ))}
                  </div>
                  <Field label="Notes" wide>
                    <textarea
                      value={draft.notes}
                      onChange={(e) => setDraft({ ...draft, notes: e.target.value })}
                      rows={4}
                      maxLength={10000}
                    />
                  </Field>
                  <div className="drawer-actions">
                    <button className="button primary" disabled={busy}>
                      <Icon name={editor === "new" ? "plus" : "check"} />
                      {editor === "new" ? "Add item" : "Save changes"}
                    </button>
                    {editor === "new" && (
                      <button className="button secondary" value="another" disabled={busy}>
                        Save and add another
                      </button>
                    )}
                    <button
                      type="button"
                      className="button quiet"
                      onClick={() =>
                        guard.request(() =>
                          editor === "edit" ? setEditor(null) : closeDrawerNow(),
                        )
                      }
                    >
                      Cancel
                    </button>
                  </div>
                </fieldset>
              </form>
            ) : (
              selected && (
                <div className="drawer-body" key={selected.id}>
                  {selected.archivedAt && (
                    <div className="archived-banner">
                      <strong>Archived item</strong>
                      <p>
                        Archived {new Date(selected.archivedAt).toLocaleString()}. Restore it to
                        make changes. Photos and history are preserved.
                      </p>
                      <button className="button primary" onClick={restoreItem} disabled={busy}>
                        <Icon name="restore" />
                        Restore item
                      </button>
                      <p className="hint">
                        Restoring keeps its stock and sales records. Ended listings stay ended.
                      </p>
                    </div>
                  )}
                  <div className="detail-photo">
                    {selected.photos[0] ? (
                      <CatalogImage src={selected.photos[0].url} alt={selected.title} />
                    ) : (
                      <Icon name={itemIcon(selected.kind)} size={60} />
                    )}
                  </div>
                  <div className="detail-top">
                    <span className="item-kind">{selected.kind}</span>
                    <span className={`status status-${selected.status}`}>{selected.status}</span>
                  </div>
                  <dl className="detail-list">
                    <div>
                      <dt>In stock / original quantity</dt>
                      <dd>
                        {selected.remainingQuantity} / {selected.quantity}
                      </dd>
                    </div>
                    <div>
                      <dt>Condition</dt>
                      <dd>{selected.condition || "—"}</dd>
                    </div>
                    <div>
                      <dt>Location</dt>
                      <dd>
                        {selected.locationId
                          ? locationLabel(
                              drawerLocations.find((l) => l.id === selected.locationId),
                              drawerLocations,
                            )
                          : "—"}
                      </dd>
                    </div>
                    <div>
                      <dt>SKU</dt>
                      <dd>{selected.sku || "—"}</dd>
                    </div>
                    <div>
                      <dt>Asking price</dt>
                      <dd>{moneyLabel(selected.askingPriceMinor, selected.currency)}</dd>
                    </div>
                    <div>
                      <dt>Acquisition cost</dt>
                      <dd>{moneyLabel(selected.costMinor, selected.currency)}</dd>
                    </div>
                    <div>
                      <dt>Listing</dt>
                      <dd>{selected.listingState || "none"}</dd>
                    </div>
                    {Object.entries(selected.details ?? {})
                      .filter(([, value]) => value)
                      .map(([key, value]) => (
                        <div key={key}>
                          <dt>
                            {[...Object.values(detailFields).flat(), ...commonFields].find(
                              ([known]) => known === key,
                            )?.[1] ?? key}
                          </dt>
                          <dd>{value}</dd>
                        </div>
                      ))}
                  </dl>
                  <FieldValues
                    key={`fields-${selected.id}-${formRevision}`}
                    collectionId={selected.collectionId}
                    itemId={selected.id}
                    archived={Boolean(selected.archivedAt)}
                    disabled={
                      busy ||
                      listingDirty ||
                      salesDirty ||
                      photoDirty ||
                      drawerPurchaseDirty ||
                      tagsDirty
                    }
                    onDirtyChange={setFieldValuesDirty}
                    onBusyChange={setBusy}
                    onChanged={async () => {
                      setHistoryRevision((old) => old + 1);
                      await refreshItems();
                    }}
                  />
                  <TagsPanel
                    key={`tags-${selected.id}-${formRevision}`}
                    itemId={selected.id}
                    archived={Boolean(selected.archivedAt)}
                    disabled={
                      busy ||
                      listingDirty ||
                      salesDirty ||
                      photoDirty ||
                      drawerPurchaseDirty ||
                      fieldValuesDirty
                    }
                    onDirtyChange={setTagsDirty}
                    onBusyChange={setBusy}
                    onChanged={async () => {
                      setHistoryRevision((old) => old + 1);
                      await refreshItems();
                    }}
                  />
                  <SplitLot
                    onBusyChange={setBusy}
                    item={selected}
                    disabled={
                      busy ||
                      listingDirty ||
                      salesDirty ||
                      photoDirty ||
                      drawerPurchaseDirty ||
                      tagsDirty ||
                      fieldValuesDirty
                    }
                    onOpen={openGuardedItem}
                    onChanged={async () => {
                      await openItem(selected.id);
                      await refreshItems();
                    }}
                  />
                  <Acquisitions
                    refresh={dataRevision}
                    disabled={
                      busy ||
                      listingDirty ||
                      salesDirty ||
                      photoDirty ||
                      tagsDirty ||
                      fieldValuesDirty
                    }
                    key={`purchase-${selected.id}-${formRevision}`}
                    onBusyChange={setBusy}
                    itemIds={selected.archivedAt ? [] : [selected.id]}
                    filterItem={selected.id}
                    onOpen={openGuardedItem}
                    onDirtyChange={setDrawerPurchaseDirty}
                    onChanged={async () => {
                      await openItem(selected.id);
                      await refreshItems();
                    }}
                  />
                  <RelatedPanel
                    item={selected}
                    disabled={busy}
                    onAdd={() => requestItemEditor(addRelatedCopy)}
                    onOpen={openGuardedItem}
                  />
                  {selected.notes && (
                    <section className="notes">
                      <h3>Notes</h3>
                      <p>{selected.notes}</p>
                    </section>
                  )}
                  <section className="photos-section">
                    <div className="section-head">
                      <h3 className="section-title">
                        <Icon name="photo" size={19} />
                        Photos
                      </h3>
                      {selected.photos.length > 0 && (
                        <CatalogDownload
                          href={`/api/items/${selected.id}/photos.zip`}
                          className="text-button"
                        >
                          <Icon name="download" size={16} />
                          Download all (.zip)
                        </CatalogDownload>
                      )}
                    </div>
                    {selected.photos.length > 0 && (
                      <PhotoManager
                        item={selected}
                        onBusyChange={setBusy}
                        unsaved={
                          listingDirty ||
                          salesDirty ||
                          photoDirty ||
                          drawerPurchaseDirty ||
                          tagsDirty ||
                          fieldValuesDirty
                        }
                        disabled={
                          busy ||
                          listingDirty ||
                          salesDirty ||
                          photoDirty ||
                          drawerPurchaseDirty ||
                          tagsDirty ||
                          fieldValuesDirty
                        }
                        onChanged={async () => {
                          await openItem(selected.id);
                          await refreshItems();
                        }}
                      />
                    )}
                    {!selected.archivedAt && (
                      <PhotoEntry
                        key={`photos-${formRevision}`}
                        itemId={selected.id}
                        disabled={
                          busy ||
                          listingDirty ||
                          salesDirty ||
                          drawerPurchaseDirty ||
                          tagsDirty ||
                          fieldValuesDirty
                        }
                        onBusyChange={setBusy}
                        onDirtyChange={setPhotoDirty}
                        onChanged={async () => {
                          await openItem(selected.id);
                          await refreshItems();
                        }}
                      />
                    )}
                  </section>
                  {!selected.archivedAt && (
                    <>
                      <ListingPanel
                        disabled={
                          salesDirty ||
                          photoDirty ||
                          drawerPurchaseDirty ||
                          tagsDirty ||
                          fieldValuesDirty ||
                          busy
                        }
                        onBusyChange={setBusy}
                        key={`form-${formRevision}`}
                        recoveryOwner={owner}
                        onDirtyChange={setListingDirty}
                        item={selected}
                        onSaved={(state, price, currency) => {
                          setSelected((old) =>
                            old && old.id === selected.id
                              ? {
                                  ...old,
                                  listingState: state,
                                  askingPriceMinor: price ?? old.askingPriceMinor,
                                  currency: price == null ? old.currency : currency,
                                  status:
                                    state === "posted" && old.status === "owned"
                                      ? "available"
                                      : old.status,
                                }
                              : old,
                          );
                          setHistoryRevision((old) => old + 1);
                          void refreshItems().catch((failure) => setError(failure.message));
                        }}
                      />
                      <div className="drawer-actions">
                        <button
                          className="button primary"
                          disabled={busy}
                          onClick={() =>
                            requestItemEditor(() => {
                              const value: ItemDraft = {
                                title: selected.title,
                                familyId: selected.familyId,
                                kind: selected.kind,
                                condition: selected.condition,
                                status: selected.status,
                                locationId: selected.locationId,
                                notes: selected.notes,
                                quantity: selected.quantity,
                                details: selected.details ?? {},
                                sku: selected.sku,
                                askingPriceText: moneyText(selected.askingPriceMinor),
                                costText: moneyText(selected.costMinor),
                                currency: selected.currency,
                              };
                              setDraft(value);
                              setDraftBase(JSON.stringify(value));
                              setEditor("edit");
                            })
                          }
                        >
                          <Icon name="edit" />
                          Edit item
                        </button>
                        <button
                          className="button danger"
                          onClick={() => guard.request(() => setConfirmArchive(true))}
                          disabled={busy || confirmArchive}
                        >
                          <Icon name="archive" />
                          Archive item
                        </button>
                      </div>
                      {confirmArchive && (
                        <div className="archive-confirm">
                          <p>
                            Archive “{selected.title}”? You can restore it from Archived items in
                            Inventory & listings.
                          </p>
                          <div className="drawer-actions">
                            <button
                              className="button danger"
                              onClick={() => guard.request(() => void archiveItem())}
                              disabled={busy}
                            >
                              Confirm archive
                            </button>
                            <button
                              className="button quiet"
                              onClick={() => setConfirmArchive(false)}
                              disabled={busy}
                            >
                              Keep item
                            </button>
                          </div>
                        </div>
                      )}
                    </>
                  )}
                  <PrintTools
                    ids={[selected.id]}
                    locations={allLocations}
                    collections={collections}
                  />
                  <SalesPanel
                    disabled={
                      listingDirty ||
                      photoDirty ||
                      drawerPurchaseDirty ||
                      tagsDirty ||
                      fieldValuesDirty ||
                      busy
                    }
                    onBusyChange={setBusy}
                    key={`sales-${formRevision}`}
                    onDirtyChange={setSalesDirty}
                    item={selected}
                    onSaved={() => {
                      void openItem(selected.id);
                      void refreshItems().catch((failure) => setError(failure.message));
                    }}
                  />
                  <HistoryPanel
                    key={`history-${historyRevision}`}
                    itemId={selected.id}
                    locations={drawerLocations}
                  />
                </div>
              )
            )}
          </dialog>
        </>
      )}
      {guard.prompt}
    </div>
  );
}

createRoot(document.getElementById("root")!).render(<App />);
