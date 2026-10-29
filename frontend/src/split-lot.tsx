import { useEffect, useState } from "react";
import { api, ApiError } from "./api";
import { moneyLabel } from "./money";
import { Field } from "./ui";
import type { Item } from "./types";
export function SplitLot({
  item,
  disabled,
  onChanged,
  onBusyChange,
  onOpen,
}: {
  item: Item;
  disabled: boolean;
  onChanged: () => Promise<void>;
  onBusyChange: (busy: boolean) => void;
  onOpen: (id: string) => void;
}) {
  const [count, setCount] = useState(1),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    [result, setResult] = useState<string[]>([]);
  const [pending, setPending] = useState<{
    id: string;
    count: number;
    expectedRemaining: number;
    expectedCostMinor: number | null;
  } | null>(null);
  useEffect(() => {
    onBusyChange(busy);
    return () => onBusyChange(false);
  }, [busy, onBusyChange]);
  async function split() {
    setBusy(true);
    setError("");
    try {
      const request = pending ?? {
        id: crypto.randomUUID(),
        count,
        expectedRemaining: item.remainingQuantity,
        expectedCostMinor: item.costMinor,
      };
      setPending(request);
      const r = await api<{ itemIds: string[] }>(`/api/items/${item.id}/split`, {
        method: "POST",
        body: JSON.stringify(request),
      });
      setPending(null);
      setResult(r.itemIds);
      await onChanged();
    } catch (failure) {
      if (failure instanceof ApiError && [400, 409].includes(failure.status)) setPending(null);
      setError((failure as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="workflow-tools panel">
      <h3>Split interchangeable lot</h3>
      {item.sourceItemId && (
        <p>
          Source lot:{" "}
          <button className="text-button" onClick={() => onOpen(item.sourceItemId)}>
            Open original record
          </button>
        </p>
      )}
      {item.transferredQuantity > 0 && (
        <p>{item.transferredQuantity} units have been transferred into individual records.</p>
      )}
      {!item.archivedAt && item.remainingQuantity > 0 && item.quantity > 1 && (
        <>
          <Field label="Individual copies to create">
            <input
              type="number"
              min={1}
              max={Math.min(200, item.remainingQuantity)}
              value={count}
              disabled={disabled || busy || pending !== null}
              onChange={(e) => setCount(Number(e.target.value))}
            />
          </Field>
          <p className="hint">
            Split available units into separate copies. Original quantity and history stay on this
            record; stock transfers to the copies. Cost ({moneyLabel(item.costMinor, item.currency)}
            ) is allocated by quantity, preserving every cent. New copies start without SKUs, asking
            prices, or photos. Ready/posted listings end. Splitting all remaining units archives
            this source.
          </p>
          <button
            className="button secondary"
            disabled={
              disabled ||
              busy ||
              count < 1 ||
              count > Math.min(200, item.remainingQuantity) ||
              !Number.isInteger(count)
            }
            onClick={() => void split()}
          >
            {busy ? "Splitting…" : pending ? "Retry same split" : `Split ${count} copies`}
          </button>
        </>
      )}
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      {result.length > 0 && (
        <p>
          Created {result.length} copies.{" "}
          <button className="text-button" onClick={() => onOpen(result[0])}>
            Open first copy
          </button>
        </p>
      )}
    </section>
  );
}
