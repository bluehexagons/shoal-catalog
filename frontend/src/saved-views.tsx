import { useEffect, useState } from "react";
import { api } from "./api";
import { Field } from "./ui";
export type InventoryFilters = {
  q: string;
  tag: string;
  search: string;
  status: string;
  kind: string;
  collection: string;
  listing: string;
  archived: string;
  location: string;
  sort: string;
  missing: string;
};
export const defaultFilters: InventoryFilters = {
  q: "",
  tag: "",
  search: "",
  status: "",
  kind: "",
  collection: "",
  listing: "",
  archived: "false",
  location: "",
  sort: "newest",
  missing: "",
};
type SavedView = { id: string; name: string; filters: Partial<InventoryFilters> };
export function SavedViews({
  filters,
  onApply,
}: {
  filters: InventoryFilters;
  onApply: (filters: InventoryFilters) => void;
}) {
  const [views, setViews] = useState<SavedView[]>([]),
    [name, setName] = useState(""),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    [chosen, setChosen] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    api<SavedView[]>("/api/views", { signal: controller.signal })
      .then(setViews)
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      });
    return () => controller.abort();
  }, []);
  async function save() {
    setBusy(true);
    setError("");
    try {
      const v = await api<SavedView>("/api/views", {
        method: "POST",
        body: JSON.stringify({ name, filters }),
      });
      setViews((old) => [...old, v]);
      setName("");
      setChosen(v.id);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function remove() {
    setBusy(true);
    setError("");
    try {
      await api(`/api/views/${chosen}`, { method: "DELETE" });
      setViews((old) => old.filter((v) => v.id !== chosen));
      setChosen("");
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="panel workflow-tools view-tools">
      <div className="workflow-heading">
        <h2>Views & queues</h2>
        <p className="hint">Return to a saved search or pick up unfinished records.</p>
      </div>
      <div className="form-grid">
        <Field label="Saved view">
          <select
            value={chosen}
            onChange={(e) => {
              setChosen(e.target.value);
              const v = views.find((entry) => entry.id === e.target.value);
              if (v) onApply({ ...defaultFilters, ...v.filters });
            }}
          >
            <option value="">Choose a saved view</option>
            {views.map((v) => (
              <option key={v.id} value={v.id}>
                {v.name}
              </option>
            ))}
          </select>
        </Field>
        <Field label="Work queue">
          <select
            value={filters.missing}
            onChange={(e) => onApply({ ...filters, missing: e.target.value, archived: "false" })}
          >
            <option value="">All records</option>
            <option value="photos">Missing photos</option>
            <option value="price">Missing asking price</option>
            <option value="location">Missing location</option>
          </select>
        </Field>
        <Field label="Save current filters as">
          <input
            value={name}
            maxLength={100}
            onChange={(e) => setName(e.target.value)}
            placeholder="Available cards in Binder A"
          />
        </Field>
      </div>
      <div className="photo-actions">
        <button
          className="button secondary"
          disabled={busy || !name.trim()}
          onClick={() => void save()}
        >
          Save view
        </button>
        <button className="button quiet" disabled={busy || !chosen} onClick={() => void remove()}>
          Delete saved view
        </button>
        <button
          className="button quiet"
          onClick={() => {
            setChosen("");
            onApply({ ...defaultFilters });
          }}
        >
          Reset filters
        </button>
      </div>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
    </section>
  );
}
