import { useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { Icon, type IconName } from "./icons";
import { moneyLabel, moneyText, parseMoney } from "./money";
import { describeEvent, type HistoryEvent } from "./history";
import "./style.css";

type Theme = "auto" | "light" | "dark";
type Session = { configured: boolean; authenticated: boolean; username?: string };
type Account = { username: string; theme: Theme };
type Collection = { id: string; name: string; description: string; count: number };
type Location = { id: string; name: string };
type Photo = { id: string; name: string; url: string };
type Item = {
  id: string;
  collectionId: string;
  familyId: string;
  title: string;
  kind: string;
  condition: string;
  status: string;
  locationId: string;
  notes: string;
  quantity: number;
  remainingQuantity: number;
  createdAt: string;
  details: Record<string, string>;
  photos: Photo[];
  sku: string;
  askingPriceMinor: number | null;
  costMinor: number | null;
  currency: string;
  listingState: string;
  archivedAt: string | null;
};
type ItemDraft = Pick<
  Item,
  | "title"
  | "familyId"
  | "kind"
  | "condition"
  | "status"
  | "locationId"
  | "notes"
  | "quantity"
  | "details"
  | "sku"
  | "currency"
> & { askingPriceText: string; costText: string };
type Listing = {
  id: string;
  itemId: string;
  title: string;
  description: string;
  priceMinor: number | null;
  currency: string;
  channel: string;
  state: "draft" | "ready" | "posted" | "ended";
  photoIds: string[];
};
type InventoryPage = { items: Item[]; total: number; limit: number; offset: number };
type HistoryPage = { events: HistoryEvent[]; total: number; limit: number; offset: number };
type Sale = {
  id: string;
  quantity: number;
  grossMinor: number;
  feesMinor: number;
  shippingMinor: number;
  costBasisMinor: number | null;
  netMinor: number;
  resultMinor: number | null;
  currency: string;
  channel: string;
  soldAt: string;
  notes: string;
};
type View = "overview" | "inventory" | "collection" | "account";
type ImportResult = {
  collections: number;
  items: number;
  photos: number;
  listings: number;
  sales: number;
};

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

async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers);
  if (options.body && !(options.body instanceof FormData))
    headers.set("Content-Type", "application/json");
  const response = await fetch(path, { ...options, headers, credentials: "same-origin" });
  if (!response.ok) {
    const body = await response.json().catch(() => ({}));
    throw new Error(
      typeof body.error === "string" ? body.error : `Request failed (${response.status})`,
    );
  }
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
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

function Field({
  label,
  children,
  wide = false,
}: {
  label: string;
  children: ReactNode;
  wide?: boolean;
}) {
  return (
    <label className={`field${wide ? " wide" : ""}`}>
      <span>{label}</span>
      {children}
    </label>
  );
}

function Pagination({
  page,
  loading,
  onPage,
  label = "Item pages",
}: {
  page: Pick<InventoryPage, "total" | "limit" | "offset"> | null;
  loading: boolean;
  onPage: (offset: number) => void;
  label?: string;
}) {
  if (!page || page.total <= page.limit) return null;
  return (
    <nav className="inventory-pagination" aria-label={label}>
      <button
        className="button quiet"
        disabled={loading || page.offset === 0}
        onClick={() => onPage(Math.max(0, page.offset - page.limit))}
      >
        Previous
      </button>
      <span className="muted">
        Page {Math.floor(page.offset / page.limit) + 1} of {Math.ceil(page.total / page.limit)}
      </span>
      <button
        className="button quiet"
        disabled={loading || page.offset + page.limit >= page.total}
        onClick={() => onPage(page.offset + page.limit)}
      >
        Next
      </button>
    </nav>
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
}: {
  item: Item;
  onSaved: (state: string, price: number | null, currency: string) => void;
}) {
  const [listing, setListing] = useState<Listing | null>(null);
  const [priceText, setPriceText] = useState("");
  const [dirty, setDirty] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    api<Listing>(`/api/items/${item.id}/listing`, { signal: controller.signal })
      .then((value) => {
        if (!controller.signal.aborted) {
          setListing(value);
          setPriceText(moneyText(value.priceMinor));
        }
      })
      .catch((failure) => {
        if (!controller.signal.aborted) setError(failure.message);
      });
    return () => controller.abort();
  }, [item.id]);
  function change(changes: Partial<Listing>) {
    setListing((old) => (old ? { ...old, ...changes } : old));
    setDirty(true);
    setNotice("");
  }
  async function save(event: FormEvent) {
    event.preventDefault();
    if (!listing) return;
    setBusy(true);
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
    }
  }
  return (
    <section className="listing-section">
      <h3 className="section-title">
        <Icon name="tag" size={19} />
        Listing draft
      </h3>
      <p className="muted small-copy">
        Prepare listing text and select the photos to share. Marking a listing as posted records its
        status here; it does not publish it.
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
                  <img src={photo.url} alt="" />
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
              <a className="button secondary" href={`/api/items/${item.id}/listing.zip`} download>
                <Icon name="download" />
                Download listing packet
              </a>
            )}
          </div>
          <p className="hint">
            The packet includes listing text and selected photos re-encoded without camera metadata.
            Private item notes and cost stay out of it.
          </p>
        </form>
      )}
    </section>
  );
}

function SalesPanel({ item, onSaved }: { item: Item; onSaved: () => void }) {
  const [sales, setSales] = useState<Sale[]>([]);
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
    api<Sale[]>(`/api/items/${item.id}/sales`, { signal: controller.signal })
      .then((found) => !controller.signal.aborted && setSales(found))
      .catch((failure) => !controller.signal.aborted && setError(failure.message));
    return () => controller.abort();
  }, [item.id]);

  async function recordSale(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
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
      onSaved();
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : "Could not record sale");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="sales-section">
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
                  setBasis(moneyText(Math.round((item.costMinor! * quantity) / item.quantity)))
                }
              >
                Use proportional item cost (
                {moneyLabel(Math.round((item.costMinor * quantity) / item.quantity), item.currency)}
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
                  {new Date(sale.soldAt).toLocaleDateString()} {sale.channel && `· ${sale.channel}`}
                </small>
              </div>
              <div>
                <span>Net {moneyLabel(sale.netMinor, sale.currency)}</span>
                <small>Result {moneyLabel(sale.resultMinor, sale.currency)}</small>
              </div>
              {sale.notes && <p>{sale.notes}</p>}
            </div>
          ))}
        </div>
      )}
    </section>
  );
}

function App() {
  const [session, setSession] = useState<Session | null>(null);
  const [account, setAccount] = useState<Account | null>(null);
  const [collections, setCollections] = useState<Collection[]>([]);
  const [view, setView] = useState<View>("overview");
  const [activeId, setActiveId] = useState<string | null>(null);
  const [items, setItems] = useState<Item[]>([]);
  const [collectionPage, setCollectionPage] = useState<InventoryPage | null>(null);
  const [collectionOffset, setCollectionOffset] = useState(0);
  const [locations, setLocations] = useState<Location[]>([]);
  const [query, setQuery] = useState("");
  const [loading, setLoading] = useState(false);
  const [inventoryFilters, setInventoryFilters] = useState({
    q: "",
    status: "",
    kind: "",
    collection: "",
    listing: "",
    archived: "false",
  });
  const [inventoryOffset, setInventoryOffset] = useState(0);
  const [inventoryPage, setInventoryPage] = useState<InventoryPage | null>(null);
  const [inventoryLoading, setInventoryLoading] = useState(false);
  const [selected, setSelected] = useState<Item | null>(null);
  const [related, setRelated] = useState<Item[]>([]);
  const [historyRevision, setHistoryRevision] = useState(0);
  const [confirmArchive, setConfirmArchive] = useState(false);
  const [editor, setEditor] = useState<"new" | "edit" | null>(null);
  const [draft, setDraft] = useState<ItemDraft>(emptyDraft);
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
  const [showLocationForm, setShowLocationForm] = useState(false);
  const [nextUsername, setNextUsername] = useState("");
  const [accountPassword, setAccountPassword] = useState("");
  const [nextPassword, setNextPassword] = useState("");
  const [archiveFile, setArchiveFile] = useState<File | null>(null);
  const selectedRequest = useRef(0);
  const collectionRequest = useRef(0);
  const drawer = useRef<HTMLDialogElement>(null);
  const drawerOpen = Boolean(selected || editor);

  const active = collections.find((c) => c.id === activeId) ?? null;
  const selectedId = selected?.id;

  useEffect(() => {
    api<Session>("/api/session")
      .then(setSession)
      .catch((e) => setError(e.message));
  }, []);
  useEffect(() => {
    if (!session?.authenticated) return;
    api<Collection[]>("/api/collections")
      .then(setCollections)
      .catch((e) => setError(e.message));
    api<Account>("/api/account")
      .then((value) => {
        setAccount(value);
        setNextUsername(value.username);
      })
      .catch((e) => setError(e.message));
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
        closeDrawer();
    }
    dialog.addEventListener("click", closeOnBackdrop);
    dialog.showModal();
    if (editor) dialog.querySelector<HTMLInputElement>("input")?.focus();
    return () => {
      dialog.removeEventListener("click", closeOnBackdrop);
      dialog.close();
    };
  }, [drawerOpen, editor]);
  useEffect(() => {
    if (!selectedId || editor) return;
    const controller = new AbortController();
    api<Item[]>(`/api/items/${selectedId}/related`, { signal: controller.signal })
      .then((found) => !controller.signal.aborted && setRelated(found))
      .catch((failure) => !controller.signal.aborted && setError(failure.message));
    return () => controller.abort();
  }, [selectedId, editor]);
  useEffect(() => {
    if (view !== "collection" || !activeId || !session?.authenticated) return;
    const controller = new AbortController();
    const timer = window.setTimeout(
      () => {
        Promise.all([
          api<InventoryPage>(
            `/api/inventory?${new URLSearchParams({ collection: activeId, q: query, limit: "50", offset: String(collectionOffset) })}`,
            {
              signal: controller.signal,
            },
          ),
          api<Location[]>(`/api/collections/${activeId}/locations`, { signal: controller.signal }),
        ])
          .then(([found, places]) => {
            if (!controller.signal.aborted) {
              setItems(found.items);
              setCollectionPage(found);
              setLocations(places);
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
  }, [activeId, query, collectionOffset, view, session?.authenticated]);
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
  }, [view, session?.authenticated, inventoryFilters, inventoryOffset]);

  async function act(task: () => Promise<void>) {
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
    setCollections(await api<Collection[]>("/api/collections"));
  }
  async function refreshItems(id = activeId) {
    if (view === "inventory") {
      setInventoryLoading(true);
      setInventoryFilters((old) => ({ ...old }));
      await refreshCollections();
      return;
    }
    if (!id) {
      await refreshCollections();
      return;
    }
    const request = collectionRequest.current;
    const [found, places] = await Promise.all([
      api<InventoryPage>(
        `/api/inventory?${new URLSearchParams({ collection: id, q: query, limit: "50", offset: String(collectionOffset) })}`,
      ),
      api<Location[]>(`/api/collections/${id}/locations`),
    ]);
    if (collectionRequest.current === request) {
      if (found.offset > 0 && found.offset >= found.total) {
        setCollectionOffset(
          found.total ? Math.floor((found.total - 1) / found.limit) * found.limit : 0,
        );
        setLoading(true);
      } else {
        setItems(found.items);
        setCollectionPage(found);
      }
      setLocations(places);
    }
    await refreshCollections();
  }
  function navigate(next: View, id: string | null = null) {
    setConfirmArchive(false);
    selectedRequest.current++;
    collectionRequest.current++;
    setSelected(null);
    setEditor(null);
    setQuery("");
    setCollectionOffset(0);
    setCollectionPage(null);
    setError("");
    setNotice("");
    setShowCollectionForm(false);
    setShowLocationForm(false);
    setActiveId(id);
    setView(next);
    if (next === "collection") {
      setLoading(true);
      setItems([]);
      setLocations([]);
    }
    if (next === "inventory") {
      setInventoryLoading(true);
      setInventoryPage(null);
    }
  }
  function updateInventoryFilter(key: keyof typeof inventoryFilters, value: string) {
    setInventoryFilters((old) => ({ ...old, [key]: value }));
    setInventoryOffset(0);
    setInventoryLoading(true);
    setInventoryPage(null);
  }
  async function openItem(id: string) {
    setConfirmArchive(false);
    const request = ++selectedRequest.current;
    setSelected(null);
    setEditor(null);
    setError("");
    try {
      const item = await api<Item>(`/api/items/${id}`);
      if (selectedRequest.current === request) {
        setSelected(item);
        setRelated([]);
        if (activeId !== item.collectionId) {
          const places = await api<Location[]>(`/api/collections/${item.collectionId}/locations`);
          if (selectedRequest.current === request) setLocations(places);
        }
      }
    } catch (e) {
      if (selectedRequest.current === request)
        setError(e instanceof Error ? e.message : "Could not load item");
    }
  }
  function closeDrawer() {
    setConfirmArchive(false);
    selectedRequest.current++;
    drawer.current?.close();
    setSelected(null);
    setEditor(null);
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
  async function signOut() {
    await act(async () => {
      await api("/api/logout", { method: "POST" });
      selectedRequest.current++;
      setSession({ configured: true, authenticated: false });
      setAccount(null);
      setCollections([]);
      setItems([]);
      setLocations([]);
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
      navigate("collection", collection.id);
    });
  }
  async function createLocation() {
    const collectionId = selected?.collectionId ?? activeId;
    if (!collectionId) return;
    await act(async () => {
      const location = await api<Location>(`/api/collections/${collectionId}/locations`, {
        method: "POST",
        body: JSON.stringify({ name: newLocationName }),
      });
      setLocations((old) => [...old, location].toSorted((a, b) => a.name.localeCompare(b.name)));
      setNewLocationName("");
      setShowLocationForm(false);
      setDraft((old) => ({ ...old, locationId: location.id }));
    });
  }
  async function saveItem(event: FormEvent) {
    event.preventDefault();
    const targetCollection = activeId ?? selected?.collectionId;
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
        await openItem(created.id);
      }
      setEditor(null);
      await refreshItems(targetCollection);
    });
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
    setDraft({
      ...emptyDraft(),
      title: selected.title,
      familyId: selected.familyId,
      kind: selected.kind,
      details,
      currency: selected.currency,
    });
    setEditor("new");
  }
  async function archiveItem() {
    if (!selected) return;
    await act(async () => {
      await api(`/api/items/${selected.id}`, { method: "DELETE" });
      closeDrawer();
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

  async function uploadPhoto(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!selected) return;
    const input = event.currentTarget.elements.namedItem("photo") as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    const itemId = selected.id;
    await act(async () => {
      const body = new FormData();
      body.append("photo", file);
      await api(`/api/items/${itemId}/photos`, { method: "POST", body });
      input.value = "";
      await openItem(itemId);
      await refreshItems();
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
            <span>Shoal Catalog</span>
          </div>
          <h1>{session.configured ? "Sign in" : "Set up your catalog"}</h1>
          <p className="muted">
            {session.configured
              ? "Sign in to access your catalog."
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
                minLength={12}
                maxLength={256}
              />
            </Field>
            {!session.configured && (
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
          {error && (
            <p className="error" role="alert">
              {error}
            </p>
          )}
        </div>
      </main>
    );

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <button className="brand brand-button" onClick={() => navigate("overview")}>
          <BrandMark />
          <span>Shoal Catalog</span>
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
        {view === "overview" && (
          <div className="page" data-view="overview">
            <div className="page-head">
              <div>
                <p className="eyebrow">Catalog</p>
                <h1>Overview</h1>
                <p className="muted">
                  {collections.length} collections ·{" "}
                  {collections.reduce((sum, c) => sum + c.count, 0)} items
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
                    onClick={() => setShowCollectionForm(false)}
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
                <Field label="Collection">
                  <select
                    value={inventoryFilters.collection}
                    onChange={(e) => updateInventoryFilter("collection", e.target.value)}
                  >
                    <option value="">All collections</option>
                    {collections.map((collection) => (
                      <option key={collection.id} value={collection.id}>
                        {collection.name}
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
                  <button
                    className="inventory-row"
                    data-kind={item.kind}
                    key={item.id}
                    onClick={() => void openItem(item.id)}
                  >
                    <span className="inventory-item">
                      <span className="inventory-thumb">
                        {item.photos[0] ? (
                          <img src={item.photos[0].url} alt="" />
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
                      <b className={`status listing-status status-${item.listingState || "none"}`}>
                        {item.listingState || "none"}
                      </b>
                    </span>
                  </button>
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
                onClick={() => {
                  setDraft(emptyDraft());
                  setSelected(null);
                  setEditor("new");
                }}
              >
                <Icon name="plus" />
                Add item
              </button>
            </div>
            <div className="toolbar">
              <label className="search">
                <span className="sr-only">Search items</span>
                <Icon name="search" size={18} />
                <input
                  placeholder="Search title, notes, or details"
                  value={query}
                  maxLength={100}
                  onChange={(e) => {
                    collectionRequest.current++;
                    setQuery(e.target.value);
                    setCollectionOffset(0);
                    setCollectionPage(null);
                    setLoading(true);
                    setItems([]);
                  }}
                />
              </label>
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
                    onClick={() => void openItem(item.id)}
                  >
                    <div className="item-image">
                      {item.photos[0] ? (
                        <img src={item.photos[0].url} alt="" />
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
                collectionRequest.current++;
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
                    minLength={12}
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
                <a className="button secondary tone-warm" href="/api/archive" download>
                  <Icon name="download" />
                  Download archive
                </a>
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
            onCancel={closeDrawer}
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
              <button className="icon-button" onClick={closeDrawer} aria-label="Close">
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
                <div className="form-grid">
                  <Field label="Title" wide>
                    <input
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
                      {locations.map((location) => (
                        <option key={location.id} value={location.id}>
                          {location.name}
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
                        onChange={(e) => setNewLocationName(e.target.value)}
                        maxLength={100}
                      />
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
                  <button
                    type="button"
                    className="button quiet"
                    onClick={() => (editor === "edit" ? setEditor(null) : closeDrawer())}
                  >
                    Cancel
                  </button>
                </div>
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
                      <img src={selected.photos[0].url} alt={selected.title} />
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
                      <dt>In stock / total</dt>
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
                      <dd>{locations.find((l) => l.id === selected.locationId)?.name || "—"}</dd>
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
                  <section className="related-section">
                    <div className="section-head">
                      <h3 className="section-title">
                        <Icon name="copy" size={19} />
                        Copies and variants
                      </h3>
                      <button
                        className="text-button"
                        onClick={addRelatedCopy}
                        disabled={Boolean(selected.archivedAt)}
                      >
                        <Icon name="copy" size={16} />
                        Add copy or variant
                      </button>
                    </div>
                    <p className="hint">
                      Shared item details are prefilled. Condition, photos, notes, grade, and
                      inventory fields start fresh.
                    </p>
                    {related
                      .filter((copy) => copy.id !== selected.id)
                      .map((copy) => (
                        <button
                          className="related-row"
                          key={copy.id}
                          onClick={() => void openItem(copy.id)}
                        >
                          <span className="inventory-thumb">
                            {copy.photos[0] ? (
                              <img src={copy.photos[0].url} alt="" />
                            ) : (
                              <Icon name={itemIcon(copy.kind)} size={22} />
                            )}
                          </span>
                          <span>
                            <strong>{copy.title}</strong>
                            <small>
                              {[
                                copy.details.printRun,
                                copy.details.edition,
                                copy.details.variant,
                                copy.condition,
                              ]
                                .filter(Boolean)
                                .join(" · ") || "No variant or condition entered"}
                            </small>
                          </span>
                          <span>{copy.remainingQuantity} in stock</span>
                        </button>
                      ))}
                  </section>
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
                        <a href={`/api/items/${selected.id}/photos.zip`} className="text-button">
                          <Icon name="download" size={16} />
                          Download all (.zip)
                        </a>
                      )}
                    </div>
                    {selected.photos.length > 0 && (
                      <div className="photo-list">
                        {selected.photos.map((photo) => (
                          <div className="photo-row" key={photo.id}>
                            <img src={photo.url} alt="" />
                            <span title={photo.name}>{photo.name}</span>
                            <a href={`${photo.url}?download=1`} download={photo.name}>
                              <Icon name="download" size={14} />
                              Download
                            </a>
                          </div>
                        ))}
                      </div>
                    )}
                    {!selected.archivedAt && (
                      <form onSubmit={uploadPhoto} className="photo-upload">
                        <Field label="Add photo (JPEG or PNG, up to 10 MB)">
                          <input name="photo" type="file" accept="image/jpeg,image/png" required />
                        </Field>
                        <button className="button secondary" disabled={busy}>
                          <Icon name="upload" />
                          Upload photo
                        </button>
                      </form>
                    )}
                  </section>
                  {!selected.archivedAt && (
                    <>
                      <ListingPanel
                        item={selected}
                        onSaved={(state, price, currency) => {
                          setSelected((old) =>
                            old && old.id === selected.id
                              ? {
                                  ...old,
                                  listingState: state,
                                  askingPriceMinor: price ?? old.askingPriceMinor,
                                  currency,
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
                          onClick={() => {
                            setDraft({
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
                            });
                            setEditor("edit");
                          }}
                        >
                          <Icon name="edit" />
                          Edit item
                        </button>
                        <button
                          className="button danger"
                          onClick={() => setConfirmArchive(true)}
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
                            <button className="button danger" onClick={archiveItem} disabled={busy}>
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
                  <SalesPanel
                    item={selected}
                    onSaved={() => {
                      void openItem(selected.id);
                      void refreshItems().catch((failure) => setError(failure.message));
                    }}
                  />
                  <HistoryPanel key={historyRevision} itemId={selected.id} locations={locations} />
                </div>
              )
            )}
          </dialog>
        </>
      )}
    </div>
  );
}

createRoot(document.getElementById("root")!).render(<App />);
