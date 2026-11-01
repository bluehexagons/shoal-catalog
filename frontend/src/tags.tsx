import { useEffect, useState } from "react";
import { api } from "./api";
import { Field } from "./ui";

export function TagsPanel({
  itemId,
  archived,
  disabled,
  onDirtyChange,
  onBusyChange,
  onChanged,
}: {
  itemId: string;
  archived: boolean;
  disabled: boolean;
  onDirtyChange: (dirty: boolean) => void;
  onBusyChange: (busy: boolean) => void;
  onChanged: () => Promise<void>;
}) {
  const [tags, setTags] = useState<string[]>([]);
  const [original, setOriginal] = useState("[]");
  const [input, setInput] = useState("");
  const [error, setError] = useState("");
  const [loaded, setLoaded] = useState(false);
  const [busy, setBusy] = useState(false);
  const dirty = JSON.stringify(tags) !== original || input.trim() !== "";
  useEffect(() => {
    const controller = new AbortController();
    api<string[]>(`/api/items/${itemId}/tags`, { signal: controller.signal })
      .then((values) => {
        setTags(values);
        setOriginal(JSON.stringify(values));
        setLoaded(true);
      })
      .catch((failure) => {
        if (!controller.signal.aborted) setError(failure.message);
      });
    return () => controller.abort();
  }, [itemId]);
  useEffect(() => {
    onDirtyChange(dirty);
    return () => onDirtyChange(false);
  }, [dirty, onDirtyChange]);
  useEffect(() => {
    onBusyChange(busy);
    return () => onBusyChange(false);
  }, [busy, onBusyChange]);
  function add() {
    const value = input.trim();
    if (!value) return;
    if (tags.some((tag) => tag.toLowerCase() === value.toLowerCase())) {
      setError("That tag is already present.");
      return;
    }
    setTags([...tags, value]);
    setInput("");
    setError("");
  }
  async function save() {
    setBusy(true);
    setError("");
    try {
      const values = await api<string[]>(`/api/items/${itemId}/tags`, {
        method: "PUT",
        body: JSON.stringify({ tags }),
      });
      setTags(values);
      setOriginal(JSON.stringify(values));
      await onChanged();
    } catch (failure) {
      setError((failure as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="workflow-tools panel">
      <h3>Tags</h3>
      {loaded &&
        (tags.length ? (
          <ul>
            {tags.map((tag) => (
              <li key={tag}>
                {tag}
                {!archived && (
                  <>
                    {" "}
                    <button
                      type="button"
                      className="text-button"
                      disabled={disabled || busy}
                      onClick={() => setTags(tags.filter((entry) => entry !== tag))}
                      aria-label={`Remove tag ${tag}`}
                    >
                      Remove
                    </button>
                  </>
                )}
              </li>
            ))}
          </ul>
        ) : (
          <p className="muted">No tags yet.</p>
        ))}
      {loaded && !archived && (
        <>
          <Field label="Add tag">
            <input
              maxLength={80}
              value={input}
              disabled={disabled || busy || tags.length >= 30}
              onChange={(event) => setInput(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === "Enter") {
                  event.preventDefault();
                  add();
                }
              }}
            />
          </Field>
          <div className="actions">
            <button
              type="button"
              className="button quiet"
              disabled={disabled || busy || !input.trim() || tags.length >= 30}
              onClick={add}
            >
              Add tag
            </button>{" "}
            <button
              type="button"
              className="button secondary"
              disabled={disabled || busy || !dirty || !!input.trim()}
              onClick={() => void save()}
            >
              {busy ? "Saving…" : "Save tags"}
            </button>
          </div>
        </>
      )}
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
    </section>
  );
}
