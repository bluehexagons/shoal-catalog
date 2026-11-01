import { useEffect, useState } from "react";
import { api } from "./api";
import { Field } from "./ui";

type FieldKind = "text" | "number" | "date" | "boolean" | "url" | "select";
type CustomField = {
  id: string;
  name: string;
  kind: FieldKind;
  options: string[];
  retired: boolean;
};

export function FieldDefinitions({
  collectionId,
  onDirtyChange,
}: {
  collectionId: string;
  onDirtyChange: (dirty: boolean) => void;
}) {
  const [fields, setFields] = useState<CustomField[]>([]);
  const [names, setNames] = useState<Record<string, string>>({});
  const [name, setName] = useState("");
  const [kind, setKind] = useState<FieldKind>("text");
  const [choices, setChoices] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [open, setOpen] = useState(false);
  const dirty =
    !!name.trim() ||
    !!choices.trim() ||
    fields.some((field) => names[field.id] !== undefined && names[field.id] !== field.name);
  useEffect(() => {
    onDirtyChange(dirty);
    return () => onDirtyChange(false);
  }, [dirty, onDirtyChange]);
  async function load(signal?: AbortSignal) {
    const result = await api<CustomField[]>(`/api/collections/${collectionId}/fields`, { signal });
    setFields(result);
  }
  useEffect(() => {
    const controller = new AbortController();
    void load(controller.signal).catch((failure) => {
      if (!controller.signal.aborted) setError(failure.message);
    });
    return () => controller.abort();
    // The component remounts when the collection changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [collectionId]);
  async function create() {
    setBusy(true);
    setError("");
    try {
      await api(`/api/collections/${collectionId}/fields`, {
        method: "POST",
        body: JSON.stringify({
          name,
          kind,
          options:
            kind === "select"
              ? choices
                  .split("\n")
                  .map((value) => value.trim())
                  .filter(Boolean)
              : [],
        }),
      });
      setName("");
      setChoices("");
      await load();
    } catch (failure) {
      setError((failure as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function update(field: CustomField, retired: boolean) {
    setBusy(true);
    setError("");
    try {
      await api(`/api/fields/${field.id}`, {
        method: "PATCH",
        body: JSON.stringify({ name: names[field.id] ?? field.name, retired }),
      });
      setNames((old) => {
        const next = { ...old };
        delete next[field.id];
        return next;
      });
      await load();
    } catch (failure) {
      setError((failure as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="organization-section">
      <button className="button quiet" aria-expanded={open} onClick={() => setOpen(!open)}>
        Custom collection fields
      </button>
      {open && (
        <div className="panel compact-form">
          <h2>Custom collection fields</h2>
          <p className="hint">
            Field types and choices stay fixed so existing values keep their meaning. Retiring a
            field preserves its values.
          </p>
          {fields.map((field) => (
            <div className="location-editor" key={field.id}>
              <Field label={`Name for ${field.name}`}>
                <input
                  maxLength={80}
                  value={names[field.id] ?? field.name}
                  disabled={busy}
                  onChange={(event) => setNames({ ...names, [field.id]: event.target.value })}
                />
              </Field>
              <span>
                {field.kind}
                {field.retired ? " · Retired" : ""}
                {field.kind === "select" ? ` · ${field.options.join(", ")}` : ""}
              </span>
              <button
                className="button secondary"
                disabled={busy || !names[field.id]?.trim() || names[field.id] === field.name}
                onClick={() => void update(field, field.retired)}
              >
                Rename
              </button>
              <button
                className="button quiet"
                disabled={busy || !!(names[field.id] && names[field.id] !== field.name)}
                onClick={() => void update(field, !field.retired)}
              >
                {field.retired ? "Restore field" : "Retire field"}
              </button>
            </div>
          ))}
          <h3>Add a field</h3>
          <div className="form-grid">
            <Field label="Field name">
              <input
                maxLength={80}
                value={name}
                disabled={busy}
                onChange={(event) => setName(event.target.value)}
              />
            </Field>
            <Field label="Field type">
              <select
                value={kind}
                disabled={busy}
                onChange={(event) => {
                  setKind(event.target.value as FieldKind);
                  setChoices("");
                }}
              >
                <option value="text">Text</option>
                <option value="number">Number</option>
                <option value="date">Date</option>
                <option value="boolean">Yes / no</option>
                <option value="url">URL</option>
                <option value="select">Choice</option>
              </select>
            </Field>
            {kind === "select" && (
              <Field label="Choices, one per line">
                <textarea
                  value={choices}
                  disabled={busy}
                  onChange={(event) => setChoices(event.target.value)}
                />
              </Field>
            )}
          </div>
          <button
            className="button primary"
            disabled={busy || !name.trim() || (kind === "select" && !choices.trim())}
            onClick={() => void create()}
          >
            Add field
          </button>
          {error && (
            <p className="error" role="alert">
              {error}
            </p>
          )}
        </div>
      )}
    </section>
  );
}

export function FieldValues({
  collectionId,
  itemId,
  archived,
  disabled,
  onDirtyChange,
  onBusyChange,
  onChanged,
}: {
  collectionId: string;
  itemId: string;
  archived: boolean;
  disabled: boolean;
  onDirtyChange: (dirty: boolean) => void;
  onBusyChange: (busy: boolean) => void;
  onChanged: () => Promise<void>;
}) {
  const [fields, setFields] = useState<CustomField[]>([]);
  const [values, setValues] = useState<Record<string, string>>({});
  const [original, setOriginal] = useState("{}");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const dirty = JSON.stringify(values) !== original;
  useEffect(() => {
    onDirtyChange(dirty);
    return () => onDirtyChange(false);
  }, [dirty, onDirtyChange]);
  useEffect(() => {
    onBusyChange(busy);
    return () => onBusyChange(false);
  }, [busy, onBusyChange]);
  useEffect(() => {
    const controller = new AbortController();
    void Promise.all([
      api<CustomField[]>(`/api/collections/${collectionId}/fields`, { signal: controller.signal }),
      api<Record<string, string | number | boolean>>(`/api/items/${itemId}/fields`, {
        signal: controller.signal,
      }),
    ])
      .then(([defs, raw]) => {
        const initial: Record<string, string> = {};
        for (const field of defs)
          initial[field.id] = raw[field.id] === undefined ? "" : String(raw[field.id]);
        setFields(defs);
        setValues(initial);
        setOriginal(JSON.stringify(initial));
      })
      .catch((failure) => {
        if (!controller.signal.aborted) setError(failure.message);
      });
    return () => controller.abort();
  }, [collectionId, itemId]);
  async function save() {
    const output: Record<string, string | number | boolean | null> = {};
    for (const field of fields.filter((entry) => !entry.retired)) {
      const value = values[field.id] ?? "";
      if (!value) output[field.id] = null;
      else if (field.kind === "number") {
        const number = Number(value);
        if (
          !Number.isFinite(number) ||
          (Number.isInteger(number) && !Number.isSafeInteger(number))
        ) {
          setError(`${field.name}: enter a safely representable number.`);
          return;
        }
        output[field.id] = number;
      } else if (field.kind === "boolean") output[field.id] = value === "true";
      else output[field.id] = value;
    }
    setBusy(true);
    setError("");
    try {
      await api(`/api/items/${itemId}/fields`, {
        method: "PUT",
        body: JSON.stringify({ values: output }),
      });
      setOriginal(JSON.stringify(values));
      await onChanged();
    } catch (failure) {
      setError((failure as Error).message);
    } finally {
      setBusy(false);
    }
  }
  if (!fields.length && !error) return null;
  return (
    <section className="workflow-tools panel">
      <h3>Custom fields</h3>
      <div className="form-grid">
        {fields
          .filter((field) => !field.retired || values[field.id])
          .map((field) => (
            <Field key={field.id} label={`${field.name}${field.retired ? " (retired)" : ""}`}>
              {field.kind === "boolean" || field.kind === "select" ? (
                <select
                  value={values[field.id] ?? ""}
                  disabled={disabled || busy || archived || field.retired}
                  onChange={(event) => setValues({ ...values, [field.id]: event.target.value })}
                >
                  <option value="">Not set</option>
                  {field.kind === "boolean" ? (
                    <>
                      <option value="true">Yes</option>
                      <option value="false">No</option>
                    </>
                  ) : (
                    field.options.map((option) => (
                      <option key={option} value={option}>
                        {option}
                      </option>
                    ))
                  )}
                </select>
              ) : (
                <input
                  type={
                    field.kind === "number"
                      ? "number"
                      : field.kind === "date"
                        ? "date"
                        : field.kind === "url"
                          ? "url"
                          : "text"
                  }
                  step={field.kind === "number" ? "any" : undefined}
                  maxLength={field.kind === "text" || field.kind === "url" ? 2000 : undefined}
                  value={values[field.id] ?? ""}
                  disabled={disabled || busy || archived || field.retired}
                  onChange={(event) => setValues({ ...values, [field.id]: event.target.value })}
                />
              )}
            </Field>
          ))}
      </div>
      {!archived && (
        <button
          className="button secondary"
          disabled={disabled || busy || !dirty}
          onClick={() => void save()}
        >
          {busy ? "Saving…" : "Save custom fields"}
        </button>
      )}
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
    </section>
  );
}
