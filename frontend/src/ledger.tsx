import { CatalogDownload } from "./catalog-media";
import { useEffect, useState } from "react";
import { api } from "./api";
import { moneyLabel } from "./money";
import { Field, Pagination } from "./ui";
import type { Sale, SalesPage } from "./types";
type Total = {
  currency: string;
  sales: number;
  reversed: number;
  unknownCosts: number;
  grossMinor: number;
  feesMinor: number;
  shippingMinor: number;
  netMinor: number;
  knownCostMinor: number;
  knownResultMinor: number;
};
type LedgerPage = SalesPage & { totals: Total[] };
export function SalesLedger({
  onOpen,
  refresh,
}: {
  onOpen: (id: string) => void;
  refresh: number;
}) {
  const [filters, setFilters] = useState({ from: "", to: "", channel: "", state: "all" }),
    [offset, setOffset] = useState(0),
    [page, setPage] = useState<LedgerPage | null>(null),
    [error, setError] = useState(""),
    [loading, setLoading] = useState(true),
    [revision, setRevision] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    api<LedgerPage>(
      `/api/sales?${new URLSearchParams({ ...filters, offset: String(offset), refresh: `${revision}-${refresh}` })}`,
      {
        signal: controller.signal,
      },
    )
      .then(setPage)
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [filters, offset, revision, refresh]);
  function change(key: keyof typeof filters, value: string) {
    setFilters((old) => ({ ...old, [key]: value }));
    setOffset(0);
    setLoading(true);
    setPage(null);
    setError("");
  }
  return (
    <div className="page">
      <div className="page-head">
        <div>
          <p className="eyebrow">Collection records</p>
          <h1>Sales ledger</h1>
          <p className="muted">Sales across every collection, including archived items.</p>
        </div>
        <CatalogDownload
          className="button secondary"
          href={`/api/sales?${new URLSearchParams({ ...filters, format: "csv" })}`}
        >
          Export filtered CSV
        </CatalogDownload>
      </div>
      <section className="panel workflow-tools ledger-filters">
        <div className="workflow-heading">
          <h2>Filter the ledger</h2>
          <p className="hint">Narrow the records and export the same selection.</p>
        </div>
        <div className="form-grid">
          <Field label="From (inclusive)">
            <input
              type="date"
              value={filters.from}
              onChange={(e) => change("from", e.target.value)}
            />
          </Field>
          <Field label="Through (inclusive)">
            <input type="date" value={filters.to} onChange={(e) => change("to", e.target.value)} />
          </Field>
          <Field label="Channel (exact match)">
            <input
              value={filters.channel}
              maxLength={100}
              onChange={(e) => change("channel", e.target.value)}
            />
          </Field>
          <Field label="Sale state">
            <select value={filters.state} onChange={(e) => change("state", e.target.value)}>
              <option value="all">All sales</option>
              <option value="active">Unreversed</option>
              <option value="reversed">Reversed</option>
            </select>
          </Field>
        </div>
      </section>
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
            Retry
          </button>
        </p>
      )}
      {loading ? (
        <output>Loading ledger…</output>
      ) : (
        page && (
          <>
            <div className="ledger-totals">
              {page.totals.map((total) => (
                <section className="panel workflow-tools" key={total.currency}>
                  <h2>{total.currency}</h2>
                  <p>
                    {total.sales} unreversed · {total.reversed} reversed
                  </p>
                  <dl className="item-details">
                    <dt>Gross</dt>
                    <dd>{moneyLabel(total.grossMinor, total.currency)}</dd>
                    <dt>Fees</dt>
                    <dd>{moneyLabel(total.feesMinor, total.currency)}</dd>
                    <dt>Shipping paid</dt>
                    <dd>{moneyLabel(total.shippingMinor, total.currency)}</dd>
                    <dt>Net proceeds</dt>
                    <dd>{moneyLabel(total.netMinor, total.currency)}</dd>
                    <dt>Recorded cost basis</dt>
                    <dd>{moneyLabel(total.knownCostMinor, total.currency)}</dd>
                    <dt>Result for known costs</dt>
                    <dd>{moneyLabel(total.knownResultMinor, total.currency)}</dd>
                  </dl>
                  <p className="hint">
                    {total.unknownCosts} sales have unknown cost. Result includes only sales with
                    recorded cost. Reversed amounts are excluded.
                  </p>
                </section>
              ))}
            </div>
            <p className="muted">
              {page.total} matching sales · Dates use UTC · Amounts retain their recorded currency.
            </p>
            {page.sales.length === 0 ? (
              <div className="empty panel">No sales match these filters.</div>
            ) : (
              <div className="sales-history ledger-history">
                {page.sales.map((sale: Sale) => (
                  <div
                    className={`sale-row ${sale.reversedAt ? "reversed-sale" : ""}`}
                    key={sale.id}
                  >
                    <div>
                      <button className="text-button" onClick={() => onOpen(sale.itemId)}>
                        {sale.itemTitle}
                      </button>
                      <small>
                        {sale.sku || "No SKU"} · {new Date(sale.soldAt).toLocaleString()} ·{" "}
                        {sale.channel || "No channel"} · {sale.quantity} units
                      </small>
                    </div>
                    <div>
                      <strong>{moneyLabel(sale.grossMinor, sale.currency)} gross</strong>
                      <small>
                        Fees {moneyLabel(sale.feesMinor, sale.currency)} · Shipping{" "}
                        {moneyLabel(sale.shippingMinor, sale.currency)}
                      </small>
                      <small>
                        Net {moneyLabel(sale.netMinor, sale.currency)} · Cost{" "}
                        {sale.costBasisMinor == null
                          ? "Unknown"
                          : moneyLabel(sale.costBasisMinor, sale.currency)}{" "}
                        · Result{" "}
                        {sale.resultMinor == null
                          ? "Unknown"
                          : moneyLabel(sale.resultMinor, sale.currency)}
                      </small>
                    </div>
                    {sale.reversedAt && (
                      <p className="hint">
                        Reversed {new Date(sale.reversedAt).toLocaleString()}: {sale.reversalReason}
                      </p>
                    )}
                  </div>
                ))}
              </div>
            )}
            <Pagination
              page={page}
              loading={loading}
              onPage={(next) => {
                setOffset(next);
                setLoading(true);
                setError("");
              }}
              label="Sales ledger pages"
            />
          </>
        )
      )}
    </div>
  );
}
