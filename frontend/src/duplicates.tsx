import { CatalogImage } from "./catalog-media";
import { useEffect, useState } from "react";
import { api } from "./api";
import { locationLabel } from "./location-label";
import { moneyLabel } from "./money";
import { Pagination, Field } from "./ui";
import type { Collection, Item, Location } from "./types";
type Pair = { first: Item; second: Item; reason: string };
type Page = { pairs: Pair[]; total: number; limit: number; offset: number };
export function DuplicateReview({
  refresh,
  onOpen,
  collections,
  locations,
}: {
  refresh: number;
  onOpen: (id: string) => void;
  collections: Collection[];
  locations: Location[];
}) {
  const [page, setPage] = useState<Page | null>(null),
    [offset, setOffset] = useState(0),
    [reviewed, setReviewed] = useState("false"),
    [revision, setRevision] = useState(0),
    [loading, setLoading] = useState(true),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    api<Page>(
      `/api/duplicates?${new URLSearchParams({ offset: String(offset), reviewed, refresh: `${revision}-${refresh}` })}`,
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
  }, [offset, reviewed, revision, refresh]);
  async function decide(pair: Pair) {
    setBusy(true);
    setError("");
    try {
      await api("/api/duplicates/intentional", {
        method: reviewed === "true" ? "DELETE" : "POST",
        body: JSON.stringify({ firstId: pair.first.id, secondId: pair.second.id }),
      });
      if (page)
        setOffset((old) =>
          Math.max(0, Math.min(old, Math.floor((page.total - 2) / page.limit) * page.limit)),
        );
      setPage(null);
      setLoading(true);
      setRevision((r) => r + 1);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  function card(item: Item) {
    return (
      <article className="duplicate-card">
        <div className="duplicate-photo">
          {item.photos[0] ? (
            <CatalogImage src={item.photos[0].thumbnailUrl} alt={item.title} />
          ) : (
            <span className="muted">No photo</span>
          )}
        </div>
        <h3>{item.title}</h3>
        <p>
          {collections.find((c) => c.id === item.collectionId)?.name} · {item.kind}
        </p>
        <dl className="item-details">
          <dt>SKU</dt>
          <dd>{item.sku || "—"}</dd>
          <dt>Location</dt>
          <dd>
            {locationLabel(
              locations.find((l) => l.id === item.locationId),
              locations,
            )}
          </dd>
          <dt>Condition</dt>
          <dd>{item.condition || "—"}</dd>
          <dt>Stock / original quantity</dt>
          <dd>
            {item.remainingQuantity} / {item.quantity}
          </dd>
          <dt>Status</dt>
          <dd>{item.status}</dd>
          <dt>Cost</dt>
          <dd>{moneyLabel(item.costMinor, item.currency)}</dd>
          {Object.entries(item.details).map(([key, value]) => (
            <div key={key}>
              <dt>{key}</dt>
              <dd>{value}</dd>
            </div>
          ))}
        </dl>
        {item.notes && <p className="private-notes">{item.notes}</p>}
        <button className="button secondary" onClick={() => onOpen(item.id)}>
          Open record
        </button>
      </article>
    );
  }
  return (
    <div className="page">
      <div className="page-head">
        <div>
          <p className="eyebrow">Inventory quality</p>
          <h1>Duplicate review</h1>
          <p className="muted">
            Compare likely matches before deciding whether they are separate physical copies.
          </p>
        </div>
      </div>
      <div className="panel workflow-tools review-filters">
        <div className="workflow-heading">
          <h2>Compare records</h2>
          <p className="hint">Choose which pairs to compare.</p>
        </div>
        <Field label="Review queue">
          <select
            disabled={busy}
            value={reviewed}
            onChange={(e) => {
              setReviewed(e.target.value);
              setOffset(0);
              setPage(null);
              setLoading(true);
            }}
          >
            <option value="false">Needs review</option>
            <option value="true">Intentional copies</option>
          </select>
        </Field>
        <p className="hint">
          Matches use title and type, SKU, or set/card number within a collection. Related copies
          and split children are already intentional. Records are preserved; open a record to
          inspect or archive it.
        </p>
      </div>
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
        <output>Finding matches…</output>
      ) : (
        page && (
          <>
            <p>{page.total} matching pairs</p>
            {page.pairs.length === 0 ? (
              <div className="panel empty">No pairs in this queue.</div>
            ) : (
              page.pairs.map((pair) => (
                <section className="panel workflow-tools" key={pair.first.id + pair.second.id}>
                  <div className="section-head">
                    <h2>{pair.reason}</h2>
                    <button
                      className="button secondary"
                      disabled={busy}
                      onClick={() => void decide(pair)}
                    >
                      {reviewed === "true" ? "Return to review" : "These are intentional copies"}
                    </button>
                  </div>
                  <div className="duplicate-pair">
                    {card(pair.first)}
                    {card(pair.second)}
                  </div>
                </section>
              ))
            )}
            <Pagination
              page={page}
              loading={loading || busy}
              label="Duplicate review pages"
              onPage={(next) => {
                setOffset(next);
                setLoading(true);
              }}
            />
          </>
        )
      )}
    </div>
  );
}
