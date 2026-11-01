import { useState } from "react";
import { api } from "./api";
import { locationLabel } from "./location-label";
import { Field } from "./ui";
import type { Location, Collection } from "./types";
export function BulkTools({
  ids,
  locations,
  collections,
  onSaved,
}: {
  ids: string[];
  locations: Location[];
  collections: Collection[];
  onSaved: () => Promise<void>;
}) {
  const [status, setStatus] = useState(""),
    [location, setLocation] = useState("__unchanged"),
    [confirm, setConfirm] = useState(false),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  async function save() {
    setBusy(true);
    setError("");
    try {
      await api("/api/items/bulk", {
        method: "POST",
        body: JSON.stringify({
          ids,
          ...(status ? { status } : {}),
          ...(location !== "__unchanged" ? { locationId: location } : {}),
        }),
      });
      setConfirm(false);
      await onSaved();
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : "Bulk change failed");
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="panel bulk-tools">
      <h3>
        {ids.length} selected {ids.length === 1 ? "item" : "items"}
      </h3>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      <div className="form-grid">
        <Field label="Bulk status">
          <select
            value={status}
            onChange={(event) => {
              setStatus(event.target.value);
              setConfirm(false);
            }}
          >
            <option value="">Keep current status</option>
            {["owned", "available", "reserved", "sold", "traded"].map((value) => (
              <option key={value}>{value}</option>
            ))}
          </select>
        </Field>
        <Field label="Bulk location">
          <select
            value={location}
            onChange={(event) => {
              setLocation(event.target.value);
              setConfirm(false);
            }}
          >
            <option value="__unchanged">Keep current location</option>
            <option value="">No location</option>
            {locations.map((place) => (
              <option key={place.id} value={place.id}>
                {collections.find((collection) => collection.id === place.collectionId)?.name} /{" "}
                {locationLabel(place, locations)}
              </option>
            ))}
          </select>
        </Field>
      </div>
      <p className="hint">
        Locations must belong to every selected item's collection. Marking sold or traded adjusts
        stock without creating a sale record.
      </p>
      {!confirm ? (
        <button
          className="button secondary"
          disabled={!status && location === "__unchanged"}
          onClick={() => setConfirm(true)}
        >
          Review bulk change
        </button>
      ) : (
        <div className="inline-confirm">
          <p>
            Apply {status ? `status ${status}` : ""}
            {status && location !== "__unchanged" ? " and " : ""}
            {location !== "__unchanged" ? "the selected location" : ""} to all {ids.length} selected
            items?
          </p>
          <button className="button primary" disabled={busy} onClick={() => void save()}>
            Apply to {ids.length} items
          </button>
          <button className="button quiet" onClick={() => setConfirm(false)}>
            Cancel
          </button>
        </div>
      )}
    </section>
  );
}
