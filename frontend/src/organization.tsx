import { useEffect, useState } from "react";
import { api } from "./api";
import { locationLabel } from "./location-label";
import { Field } from "./ui";
import type { Collection, Location } from "./types";

export function OrganizationPanel({
  collection,
  locations,
  onSaved,
  onDirtyChange,
  request,
}: {
  collection: Collection;
  locations: Location[];
  onSaved: () => Promise<void>;
  onDirtyChange: (dirty: boolean) => void;
  request: (action: () => void) => void;
}) {
  const [open, setOpen] = useState(false),
    [name, setName] = useState(collection.name),
    [description, setDescription] = useState(collection.description),
    [names, setNames] = useState<Record<string, string>>({}),
    [parents, setParents] = useState<Record<string, string>>({}),
    [remove, setRemove] = useState(""),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const dirty =
    name !== collection.name ||
    description !== collection.description ||
    locations.some(
      (location) =>
        (names[location.id] !== undefined && names[location.id] !== location.name) ||
        (parents[location.id] !== undefined && parents[location.id] !== (location.parentId || "")),
    );
  useEffect(() => onDirtyChange(dirty), [dirty, onDirtyChange]);
  async function change(task: () => Promise<unknown>) {
    setBusy(true);
    setError("");
    try {
      await task();
      setRemove("");
      await onSaved();
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : "Could not save changes");
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="organization-section">
      <button
        className="button quiet"
        aria-expanded={open}
        onClick={() => (open ? request(() => setOpen(false)) : setOpen(true))}
      >
        Manage collection & locations
      </button>
      {open && (
        <div className="panel compact-form">
          {error && (
            <p className="error" role="alert">
              {error}
            </p>
          )}
          <form
            onSubmit={(event) => {
              event.preventDefault();
              void change(() =>
                api(`/api/collections/${collection.id}`, {
                  method: "PATCH",
                  body: JSON.stringify({ name, description }),
                }),
              );
            }}
          >
            <h2>Collection details</h2>
            <div className="form-grid">
              <Field label="Collection name">
                <input
                  value={name}
                  onChange={(event) => setName(event.target.value)}
                  required
                  maxLength={100}
                />
              </Field>
              <Field label="Collection description">
                <textarea
                  value={description}
                  onChange={(event) => setDescription(event.target.value)}
                  maxLength={1000}
                />
              </Field>
            </div>
            <button className="button primary" disabled={busy}>
              Save collection
            </button>
          </form>
          <h3>Storage locations</h3>
          <p className="hint">
            Nest locations to describe a binder, page, and pocket. Renaming keeps item assignments.
          </p>
          {locations.length === 0 && (
            <p className="muted">Add a location from an item's edit form.</p>
          )}
          {locations.map((location) => (
            <form
              key={location.id}
              className="location-editor"
              onSubmit={(event) => {
                event.preventDefault();
                void change(() =>
                  api(`/api/locations/${location.id}`, {
                    method: "PATCH",
                    body: JSON.stringify({
                      name: names[location.id] ?? location.name,
                      parentId: parents[location.id] ?? location.parentId ?? "",
                    }),
                  }),
                );
              }}
            >
              <Field label={`Location ${locationLabel(location, locations)}`}>
                <input
                  value={names[location.id] ?? location.name}
                  onChange={(event) => setNames({ ...names, [location.id]: event.target.value })}
                  required
                  maxLength={100}
                />
              </Field>
              <Field label={`Inside location for ${locationLabel(location, locations)}`}>
                <select
                  value={parents[location.id] ?? location.parentId ?? ""}
                  onChange={(event) =>
                    setParents({ ...parents, [location.id]: event.target.value })
                  }
                >
                  <option value="">Top level</option>
                  {locations
                    .filter((place) => place.id !== location.id)
                    .map((place) => (
                      <option key={place.id} value={place.id}>
                        {locationLabel(place, locations)}
                      </option>
                    ))}
                </select>
              </Field>
              <button className="button secondary" disabled={busy}>
                Rename
              </button>
              <button
                type="button"
                className="button quiet"
                onClick={() => setRemove(location.id)}
                disabled={busy}
              >
                Remove empty location
              </button>
              {remove === location.id && (
                <div className="inline-confirm">
                  <p>
                    Remove this location? Locations used by current or archived items must be
                    emptied first.
                  </p>
                  <button
                    type="button"
                    className="button danger"
                    disabled={busy}
                    onClick={() =>
                      void change(() => api(`/api/locations/${location.id}`, { method: "DELETE" }))
                    }
                  >
                    Confirm removal
                  </button>
                  <button type="button" className="button quiet" onClick={() => setRemove("")}>
                    Keep location
                  </button>
                </div>
              )}
            </form>
          ))}
        </div>
      )}
    </section>
  );
}
