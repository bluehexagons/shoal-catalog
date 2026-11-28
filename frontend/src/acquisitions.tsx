import { CatalogDownload } from "./catalog-media";
import { useEffect, useState, type FormEvent } from "react";
import { api, ApiError } from "./api";
import { moneyLabel, parseMoney } from "./money";
import { Field, Pagination } from "./ui";
import type { Item } from "./types";
type Purchase = {
  id: string;
  purchasedOn: string;
  source: string;
  notes: string;
  currency: string;
  totalMinor: number | null;
  itemCount: number;
};
type PurchasePage = { acquisitions: Purchase[]; total: number; limit: number; offset: number };
type PurchaseDetail = {
  acquisition: Purchase;
  items: Item[];
  receipts: { id: string; name: string }[];
  total: number;
  limit: number;
  offset: number;
};
export function Acquisitions({
  disabled = false,
  refresh,
  itemIds = [],
  filterItem = "",
  onBusyChange,
  onOpen,
  onChanged,
  onDirtyChange,
}: {
  itemIds?: string[];
  filterItem?: string;
  disabled?: boolean;
  refresh: number;
  onBusyChange: (busy: boolean) => void;
  onOpen: (id: string) => void;
  onChanged: () => Promise<void>;
  onDirtyChange: (dirty: boolean) => void;
}) {
  const [page, setPage] = useState<PurchasePage | null>(null),
    [offset, setOffset] = useState(0),
    [revision, setRevision] = useState(0),
    [error, setError] = useState(""),
    [loading, setLoading] = useState(true),
    [busy, setBusy] = useState(false),
    [detail, setDetail] = useState<PurchaseDetail | null>(null),
    [detailOffset, setDetailOffset] = useState(0),
    [selected, setSelected] = useState(""),
    [showForm, setShowForm] = useState(false);
  const [draft, setDraft] = useState({
    purchasedOn: "",
    source: "",
    notes: "",
    currency: "USD",
    total: "",
    allocate: false,
  });
  const [pending, setPending] = useState<Record<string, unknown> | null>(null);
  const dirty =
    showForm && Boolean(draft.source || draft.purchasedOn || draft.notes || draft.total);
  useEffect(() => {
    onDirtyChange(dirty);
    return () => onDirtyChange(false);
  }, [dirty, onDirtyChange]);
  useEffect(() => {
    const controller = new AbortController();
    api<PurchasePage>(
      `/api/acquisitions?${new URLSearchParams({ item: filterItem, offset: String(offset), refresh: `${revision}-${refresh}` })}`,
      { signal: controller.signal },
    )
      .then(setPage)
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [filterItem, offset, revision, refresh]);
  useEffect(() => {
    if (!selected) return;
    const controller = new AbortController();
    api<PurchaseDetail>(
      `/api/acquisitions/${selected}?offset=${detailOffset}&refresh=${revision}-${refresh}`,
      { signal: controller.signal },
    )
      .then(setDetail)
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      });
    return () => controller.abort();
  }, [selected, detailOffset, revision, refresh]);
  useEffect(() => {
    onBusyChange(busy);
    return () => onBusyChange(false);
  }, [busy, onBusyChange]);
  async function save(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const request = pending ?? {
        id: crypto.randomUUID(),
        purchasedOn: draft.purchasedOn,
        source: draft.source,
        notes: draft.notes,
        currency: draft.currency,
        totalMinor: parseMoney(draft.total),
        allocate: draft.allocate,
        itemIds,
      };
      setPending(request);
      const result = await api<Purchase>("/api/acquisitions", {
        method: "POST",
        body: JSON.stringify(request),
      });
      setPending(null);
      setDraft({
        purchasedOn: "",
        source: "",
        notes: "",
        currency: "USD",
        total: "",
        allocate: false,
      });
      setShowForm(false);
      setSelected(result.id);
      setDetailOffset(0);
      setOffset(0);
      setRevision((r) => r + 1);
      await onChanged();
    } catch (failure) {
      if (failure instanceof ApiError && [400, 409].includes(failure.status)) setPending(null);
      setError((failure as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function link() {
    setBusy(true);
    setError("");
    try {
      await api(`/api/acquisitions/${selected}/items`, {
        method: "POST",
        body: JSON.stringify({ itemIds }),
      });
      setRevision((r) => r + 1);
      await onChanged();
    } catch (failure) {
      setError((failure as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function receipt(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    setBusy(true);
    setError("");
    try {
      await api(`/api/acquisitions/${selected}/receipts`, {
        method: "POST",
        body: new FormData(form),
      });
      form.reset();
      setRevision((r) => r + 1);
    } catch (failure) {
      setError((failure as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="acquisition-tools">
      <div className="section-head">
        <h2>Purchases</h2>
        <button
          className="button secondary"
          disabled={disabled || busy || showForm}
          onClick={() => setShowForm(true)}
        >
          Record purchase
        </button>
      </div>
      <p className="hint">
        {itemIds.length
          ? `${itemIds.length} selected item records can be linked to one purchase.`
          : "Record a purchase, then select inventory records to link them later."}
      </p>
      {showForm && (
        <form onSubmit={save} className="panel workflow-tools">
          <fieldset disabled={disabled || busy || pending !== null}>
            <div className="form-grid">
              <Field label="Purchase date">
                <input
                  type="date"
                  required
                  value={draft.purchasedOn}
                  onChange={(e) => setDraft({ ...draft, purchasedOn: e.target.value })}
                />
              </Field>
              <Field label="Source / seller">
                <input
                  required
                  maxLength={200}
                  value={draft.source}
                  onChange={(e) => setDraft({ ...draft, source: e.target.value })}
                />
              </Field>
              <Field label="Total paid (optional)">
                <input
                  inputMode="decimal"
                  value={draft.total}
                  onChange={(e) => setDraft({ ...draft, total: e.target.value })}
                />
              </Field>
              <Field label="Currency">
                <select
                  value={draft.currency}
                  onChange={(e) => setDraft({ ...draft, currency: e.target.value })}
                >
                  {["USD", "CAD", "EUR", "GBP", "AUD", "NZD"].map((c) => (
                    <option key={c}>{c}</option>
                  ))}
                </select>
              </Field>
              <Field label="Private purchase notes" wide>
                <textarea
                  maxLength={10000}
                  value={draft.notes}
                  onChange={(e) => setDraft({ ...draft, notes: e.target.value })}
                />
              </Field>
            </div>
            <label className="checkbox-label">
              <input
                type="checkbox"
                checked={draft.allocate}
                disabled={!itemIds.length}
                onChange={(e) => setDraft({ ...draft, allocate: e.target.checked })}
              />{" "}
              Allocate total to selected items by original quantity
            </label>
            <p className="hint">
              Allocation requires unknown item costs and matching currencies. Existing costs stay as
              recorded when allocation is unchecked. A purchase total is separate from its items'
              recorded costs.
            </p>
          </fieldset>
          <div className="photo-actions">
            <button className="button primary" disabled={disabled || busy || itemIds.length > 200}>
              {pending ? "Retry same purchase" : "Save purchase"}
            </button>
            <button
              type="button"
              className="button quiet"
              disabled={disabled || busy}
              onClick={() => {
                setShowForm(false);
                setPending(null);
                setDraft({
                  purchasedOn: "",
                  source: "",
                  notes: "",
                  currency: "USD",
                  total: "",
                  allocate: false,
                });
              }}
            >
              Discard form
            </button>
          </div>
          {pending && (
            <p className="hint">
              The request is retained for a safe retry. Check the purchases list before discarding
              it.
            </p>
          )}
        </form>
      )}
      {error && (
        <p className="error" role="alert">
          {error}{" "}
          <button
            className="button quiet"
            onClick={() => {
              setError("");
              setLoading(true);
              setRevision((r) => r + 1);
            }}
          >
            Reload
          </button>
        </p>
      )}
      {loading ? (
        <output>Loading purchases…</output>
      ) : page?.acquisitions.length === 0 ? (
        !showForm && (
          <div className="panel empty purchase-empty">
            <h3>No purchase records yet</h3>
            <p>Record a purchase to keep its source and receipts together.</p>
          </div>
        )
      ) : (
        <div className="purchase-list">
          {page?.acquisitions.map((p) => (
            <button
              className={`button quiet purchase-row${selected === p.id ? " current" : ""}`}
              key={p.id}
              onClick={() => {
                setSelected(p.id);
                setDetail(null);
                setDetailOffset(0);
              }}
            >
              <strong>{p.source}</strong>
              <span>
                {p.purchasedOn} · {moneyLabel(p.totalMinor, p.currency)} · {p.itemCount} item
                records
              </span>
            </button>
          ))}
        </div>
      )}
      <Pagination
        page={page}
        loading={loading}
        onPage={(next) => {
          setOffset(next);
          setLoading(true);
        }}
        label="Purchase pages"
      />
      {selected && !detail && <output>Loading purchase details…</output>}
      {detail && (
        <div className="panel workflow-tools">
          <h3>
            {detail.acquisition.source} · {detail.acquisition.purchasedOn}
          </h3>
          <p>
            Total paid: {moneyLabel(detail.acquisition.totalMinor, detail.acquisition.currency)}
          </p>
          {detail.acquisition.notes && <p className="private-notes">{detail.acquisition.notes}</p>}
          {itemIds.length > 0 && (
            <button
              className="button secondary"
              disabled={disabled || busy || itemIds.length > 200}
              onClick={() => void link()}
            >
              Link selected items to this purchase
            </button>
          )}
          <h4>Items ({detail.total})</h4>
          {detail.items.map((item) => (
            <button
              className="button quiet purchase-row"
              key={item.id}
              onClick={() => onOpen(item.id)}
            >
              <strong>{item.title}</strong>
              <span>
                {item.sku || "No SKU"} · {item.remainingQuantity} in stock · recorded cost{" "}
                {moneyLabel(item.costMinor, item.currency)}
                {item.archivedAt ? " · archived" : ""}
              </span>
            </button>
          ))}
          <Pagination
            page={detail}
            loading={false}
            onPage={(next) => {
              setDetailOffset(next);
              setDetail(null);
            }}
            label="Purchase item pages"
          />
          <h4>Private receipts</h4>
          {detail.receipts.map((file) => (
            <p key={file.id}>
              <CatalogDownload href={`/api/receipts/${file.id}`} download>
                {file.name}
              </CatalogDownload>
            </p>
          ))}
          <form onSubmit={receipt}>
            <Field label="Attach receipt (PDF, JPEG or PNG, up to 10 MB)">
              <input
                type="file"
                name="receipt"
                accept="application/pdf,image/jpeg,image/png"
                required
                disabled={disabled || busy}
              />
            </Field>
            <button className="button secondary" disabled={disabled || busy}>
              Upload receipt
            </button>
          </form>
        </div>
      )}
    </section>
  );
}
