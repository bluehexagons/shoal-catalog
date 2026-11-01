import { useEffect, useRef, useState } from "react";
import { api, ApiError } from "./api";
import { moneyLabel, parseMoney } from "./money";
import { Field, Pagination } from "./ui";
import type { Collection, InventoryPage, Item } from "./types";

type Line = { itemId: string; title: string; sku?: string; quantity: number };
type Trade = {
  id: string;
  tradeDate: string;
  counterparty: string;
  notes: string;
  currency: string;
  cashPaidMinor: number;
  cashReceivedMinor: number;
  reversedAt: string;
  reversalReason: string;
  outgoing?: Line[];
  incoming?: Line[];
};
type TradePage = { trades: Trade[]; total: number; limit: number; offset: number };
type Outgoing = { item: Item; quantity: number };
type Incoming = {
  collectionId: string;
  title: string;
  kind: string;
  condition: string;
  quantity: number;
  notes: string;
  costText: string;
};
const kinds = [
  "Trading card",
  "Graded card",
  "Sealed product",
  "Video game",
  "Merchandise",
  "Other",
];
const currencies = ["USD", "CAD", "EUR", "GBP", "AUD", "NZD"];
function today() {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}
function emptyIncoming(collectionId: string): Incoming {
  return {
    collectionId,
    title: "",
    kind: "Trading card",
    condition: "",
    quantity: 1,
    notes: "",
    costText: "",
  };
}

export function Trades({
  collections,
  owner,
  onDirtyChange,
  onOpen,
  onChanged,
}: {
  collections: Collection[];
  owner: string;
  onDirtyChange: (dirty: boolean) => void;
  onOpen: (id: string) => void;
  onChanged: () => Promise<void>;
}) {
  const retryKey = `shoal:trade:${owner}`;
  const operationInFlight = useRef(false);
  const [pending, setPending] = useState<string | null>(() => {
    try {
      return sessionStorage.getItem(retryKey);
    } catch {
      return null;
    }
  });
  const [tradeDate, setTradeDate] = useState(today),
    [counterparty, setCounterparty] = useState(""),
    [notes, setNotes] = useState(""),
    [currency, setCurrency] = useState("USD"),
    [cashPaid, setCashPaid] = useState(""),
    [cashReceived, setCashReceived] = useState("");
  const [outgoing, setOutgoing] = useState<Outgoing[]>([]),
    [incoming, setIncoming] = useState<Incoming[]>([]);
  const [query, setQuery] = useState(""),
    [itemOffset, setItemOffset] = useState(0),
    [items, setItems] = useState<InventoryPage | null>(null);
  const [page, setPage] = useState<TradePage | null>(null),
    [offset, setOffset] = useState(0),
    [revision, setRevision] = useState(0),
    [detail, setDetail] = useState<Trade | null>(null);
  const [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [reason, setReason] = useState("");
  const dirty =
    outgoing.length > 0 ||
    incoming.length > 0 ||
    !!counterparty ||
    !!notes ||
    !!cashPaid ||
    !!cashReceived ||
    !!reason ||
    tradeDate !== today() ||
    currency !== "USD";
  useEffect(() => {
    onDirtyChange(dirty);
    return () => onDirtyChange(false);
  }, [dirty, onDirtyChange]);
  useEffect(() => {
    const controller = new AbortController();
    void api<InventoryPage>(
      `/api/inventory?${new URLSearchParams({ q: query, sort: "title", offset: String(itemOffset), refresh: String(revision) })}`,
      { signal: controller.signal },
    )
      .then(setItems)
      .catch((failure) => {
        if (!controller.signal.aborted) setError(failure.message);
      });
    return () => controller.abort();
  }, [query, itemOffset, revision]);
  useEffect(() => {
    const controller = new AbortController();
    void api<TradePage>(`/api/trades?offset=${offset}&refresh=${revision}`, {
      signal: controller.signal,
    })
      .then(setPage)
      .catch((failure) => {
        if (!controller.signal.aborted) setError(failure.message);
      });
    return () => controller.abort();
  }, [offset, revision]);
  function add(item: Item) {
    if (!outgoing.some((entry) => entry.item.id === item.id))
      setOutgoing([...outgoing, { item, quantity: 1 }]);
  }
  function changeIncoming(index: number, patch: Partial<Incoming>) {
    setIncoming(incoming.map((value, i) => (i === index ? { ...value, ...patch } : value)));
  }
  async function openTrade(id: string) {
    setError("");
    try {
      setDetail(await api<Trade>(`/api/trades/${id}`));
      setReason("");
    } catch (failure) {
      setError((failure as Error).message);
    }
  }
  async function submit() {
    if (operationInFlight.current) return;
    let body = pending;
    if (!body) {
      try {
        body = JSON.stringify({
          id: crypto.randomUUID(),
          tradeDate,
          counterparty,
          notes,
          currency,
          cashPaidMinor: parseMoney(cashPaid) ?? 0,
          cashReceivedMinor: parseMoney(cashReceived) ?? 0,
          outgoing: outgoing.map(({ item, quantity }) => ({
            itemId: item.id,
            quantity,
            expectedRemaining: item.remainingQuantity,
          })),
          incoming: incoming.map(({ costText, ...line }) => ({
            ...line,
            costMinor: parseMoney(costText),
          })),
        });
      } catch (failure) {
        setError((failure as Error).message);
        return;
      }
      try {
        sessionStorage.setItem(retryKey, body);
      } catch {
        setError(
          "This browser cannot save the retry record; enable session storage to record a trade.",
        );
        return;
      }
      setPending(body);
    }
    operationInFlight.current = true;
    setBusy(true);
    setError("");
    try {
      const result = await api<{ id: string }>("/api/trades", { method: "POST", body });
      sessionStorage.removeItem(retryKey);
      setPending(null);
      setOutgoing([]);
      setIncoming([]);
      setCounterparty("");
      setNotes("");
      setCashPaid("");
      setCashReceived("");
      setTradeDate(today());
      setCurrency("USD");
      setRevision((old) => old + 1);
      await onChanged();
      await openTrade(result.id);
    } catch (failure) {
      if (failure instanceof ApiError && [400, 404, 409].includes(failure.status)) {
        try {
          sessionStorage.removeItem(retryKey);
        } catch {
          /* optional storage */
        }
        setPending(null);
      }
      setError((failure as Error).message);
    } finally {
      operationInFlight.current = false;
      setBusy(false);
    }
  }
  async function reverse() {
    if (!detail || operationInFlight.current) return;
    operationInFlight.current = true;
    setBusy(true);
    setError("");
    try {
      await api(`/api/trades/${detail.id}/reverse`, {
        method: "POST",
        body: JSON.stringify({ reason }),
      });
      setRevision((old) => old + 1);
      await onChanged();
      await openTrade(detail.id);
    } catch (failure) {
      setError((failure as Error).message);
    } finally {
      operationInFlight.current = false;
      setBusy(false);
    }
  }
  return (
    <div className="page trades-page">
      <div className="page-head">
        <div>
          <p className="eyebrow">Collection records</p>
          <h1>Trades</h1>
          <p className="muted">
            Record what you gave and received together, including any cash adjustment.
          </p>
        </div>
      </div>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      <section className="panel workflow-tools">
        <h2>Record a trade</h2>
        {pending && (
          <p className="hint">
            A trade response was interrupted. Retry the same trade before starting another; it will
            not consume stock twice.
          </p>
        )}
        <fieldset className="trade-form" disabled={busy || !!pending}>
          <div className="form-grid">
            <Field label="Trade date">
              <input type="date" value={tradeDate} onChange={(e) => setTradeDate(e.target.value)} />
            </Field>
            <Field label="Counterparty">
              <input
                maxLength={100}
                value={counterparty}
                onChange={(e) => setCounterparty(e.target.value)}
              />
            </Field>
            <Field label="Currency">
              <select value={currency} onChange={(e) => setCurrency(e.target.value)}>
                {currencies.map((c) => (
                  <option key={c}>{c}</option>
                ))}
              </select>
            </Field>
            <Field label="Cash paid">
              <input
                inputMode="decimal"
                placeholder="0.00"
                value={cashPaid}
                onChange={(e) => setCashPaid(e.target.value)}
              />
            </Field>
            <Field label="Cash received">
              <input
                inputMode="decimal"
                placeholder="0.00"
                value={cashReceived}
                onChange={(e) => setCashReceived(e.target.value)}
              />
            </Field>
            <Field label="Trade notes">
              <textarea
                maxLength={10000}
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
              />
            </Field>
          </div>
          <h3>Items given</h3>
          <Field label="Find outgoing items">
            <input
              maxLength={100}
              value={query}
              onChange={(e) => {
                setQuery(e.target.value);
                setItemOffset(0);
                setItems(null);
              }}
            />
          </Field>
          {items && (
            <>
              <ul className="trade-item-list">
                {items.items
                  .filter(
                    (item) =>
                      item.remainingQuantity > 0 && !["sold", "traded"].includes(item.status),
                  )
                  .map((item) => (
                    <li key={item.id}>
                      <span>
                        {item.title} {item.sku && `(${item.sku})`} · {item.remainingQuantity}{" "}
                        available
                      </span>
                      <button
                        type="button"
                        className="text-button"
                        onClick={() => add(item)}
                        disabled={outgoing.some((line) => line.item.id === item.id)}
                      >
                        Add
                      </button>
                    </li>
                  ))}
              </ul>
              <Pagination
                page={items}
                loading={false}
                onPage={setItemOffset}
                label="Outgoing item pages"
              />
            </>
          )}
          {outgoing.map(({ item, quantity }) => (
            <div className="location-editor" key={item.id}>
              <Field label={`Units of ${item.title}`}>
                <input
                  type="number"
                  min={1}
                  max={item.remainingQuantity}
                  value={quantity}
                  onChange={(e) =>
                    setOutgoing(
                      outgoing.map((line) =>
                        line.item.id === item.id
                          ? { ...line, quantity: Number(e.target.value) }
                          : line,
                      ),
                    )
                  }
                />
              </Field>
              <span>{item.remainingQuantity} available</span>
              <button
                type="button"
                className="button quiet"
                onClick={() => setOutgoing(outgoing.filter((line) => line.item.id !== item.id))}
              >
                Remove {item.title}
              </button>
            </div>
          ))}
          <h3>Items received</h3>
          <p className="hint">
            Received records start in the chosen collection. Enter a cost only if you know it; cash
            is not allocated automatically.
          </p>
          {incoming.map((line, index) => (
            <div className="panel workflow-tools" key={index}>
              <h4>Received item {index + 1}</h4>
              <div className="form-grid">
                <Field label={`Collection ${index + 1}`}>
                  <select
                    value={line.collectionId}
                    onChange={(e) => changeIncoming(index, { collectionId: e.target.value })}
                  >
                    {collections.map((c) => (
                      <option key={c.id} value={c.id}>
                        {c.name}
                      </option>
                    ))}
                  </select>
                </Field>
                <Field label={`Title ${index + 1}`}>
                  <input
                    maxLength={160}
                    value={line.title}
                    onChange={(e) => changeIncoming(index, { title: e.target.value })}
                  />
                </Field>
                <Field label={`Type ${index + 1}`}>
                  <select
                    value={line.kind}
                    onChange={(e) => changeIncoming(index, { kind: e.target.value })}
                  >
                    {kinds.map((k) => (
                      <option key={k}>{k}</option>
                    ))}
                  </select>
                </Field>
                <Field label={`Quantity ${index + 1}`}>
                  <input
                    type="number"
                    min={1}
                    max={1000000}
                    value={line.quantity}
                    onChange={(e) => changeIncoming(index, { quantity: Number(e.target.value) })}
                  />
                </Field>
                <Field label={`Condition ${index + 1}`}>
                  <input
                    maxLength={100}
                    value={line.condition}
                    onChange={(e) => changeIncoming(index, { condition: e.target.value })}
                  />
                </Field>
                <Field label={`Recorded cost ${index + 1}`}>
                  <input
                    inputMode="decimal"
                    placeholder="Unknown"
                    value={line.costText}
                    onChange={(e) => changeIncoming(index, { costText: e.target.value })}
                  />
                </Field>
                <Field label={`Item notes ${index + 1}`}>
                  <textarea
                    maxLength={10000}
                    value={line.notes}
                    onChange={(e) => changeIncoming(index, { notes: e.target.value })}
                  />
                </Field>
              </div>
              <button
                type="button"
                className="button quiet"
                onClick={() => setIncoming(incoming.filter((_, i) => i !== index))}
              >
                Remove received item {index + 1}
              </button>
            </div>
          ))}
          <button
            type="button"
            className="button secondary"
            disabled={!collections.length || incoming.length >= 100}
            onClick={() => setIncoming([...incoming, emptyIncoming(collections[0].id)])}
          >
            Add received item
          </button>
        </fieldset>
        <p className="hint">
          The trade saves atomically. Reversal restores given stock and archives received records
          only while all received units are still available. Ended listings stay ended.
        </p>
        <button
          className="button primary"
          disabled={
            busy ||
            (!pending &&
              (!tradeDate ||
                (!outgoing.length && !cashPaid) ||
                (!incoming.length && !cashReceived)))
          }
          onClick={() => void submit()}
        >
          {busy ? "Saving…" : pending ? "Retry pending trade" : "Record trade"}
        </button>
      </section>
      <section className="panel workflow-tools">
        <h2>Trade history</h2>
        {!page ? (
          <p>Loading trades…</p>
        ) : page.trades.length === 0 ? (
          <p>No trades yet.</p>
        ) : (
          <>
            <ul className="trade-history-list">
              {page.trades.map((trade) => (
                <li key={trade.id}>
                  <button className="text-button" onClick={() => void openTrade(trade.id)}>
                    {trade.tradeDate} · {trade.counterparty || "No counterparty"}
                    {trade.reversedAt ? " · Reversed" : ""}
                  </button>
                </li>
              ))}
            </ul>
            <Pagination page={page} loading={false} onPage={setOffset} label="Trade pages" />
          </>
        )}
        {detail && (
          <div className="panel workflow-tools">
            <h3>
              {detail.tradeDate} · {detail.counterparty || "No counterparty"}
            </h3>
            <p>
              Cash paid: {moneyLabel(detail.cashPaidMinor, detail.currency)} · Cash received:{" "}
              {moneyLabel(detail.cashReceivedMinor, detail.currency)}
            </p>
            {detail.notes && <p>{detail.notes}</p>}
            <h4>Given</h4>
            <ul>
              {detail.outgoing?.map((line) => (
                <li key={line.itemId}>
                  <button className="text-button" onClick={() => onOpen(line.itemId)}>
                    {line.title}
                  </button>{" "}
                  · {line.quantity}
                  {line.sku && ` · ${line.sku}`}
                </li>
              ))}
            </ul>
            <h4>Received</h4>
            <ul>
              {detail.incoming?.map((line) => (
                <li key={line.itemId}>
                  <button className="text-button" onClick={() => onOpen(line.itemId)}>
                    {line.title}
                  </button>{" "}
                  · {line.quantity}
                </li>
              ))}
            </ul>
            {detail.reversedAt ? (
              <p>Reversed: {detail.reversalReason}</p>
            ) : (
              <>
                <Field label="Reversal reason">
                  <input
                    maxLength={1000}
                    value={reason}
                    onChange={(e) => setReason(e.target.value)}
                  />
                </Field>
                <button
                  className="button danger"
                  disabled={busy || !reason.trim()}
                  onClick={() => void reverse()}
                >
                  Reverse trade
                </button>
              </>
            )}
          </div>
        )}
      </section>
    </div>
  );
}
