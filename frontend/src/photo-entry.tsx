import { useEffect, useMemo, useState } from "react";
import { api } from "./api";
import { Field } from "./ui";
export function PhotoEntry({
  itemId,
  disabled,
  onBusyChange,
  onDirtyChange,
  onChanged,
}: {
  itemId: string;
  disabled: boolean;
  onBusyChange: (busy: boolean) => void;
  onDirtyChange: (dirty: boolean) => void;
  onChanged: () => Promise<void>;
}) {
  const [files, setFiles] = useState<File[]>([]),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false);
  const previews = useMemo(() => files.map((file) => URL.createObjectURL(file)), [files]);
  useEffect(() => {
    onDirtyChange(files.length > 0);
    return () => onDirtyChange(false);
  }, [files, onDirtyChange]);
  useEffect(() => {
    return () => previews.forEach((url) => URL.revokeObjectURL(url));
  }, [previews]);
  function add(incoming: File[]) {
    setError("");
    if (files.length + incoming.length > 20 || incoming.some((f) => f.size > 10 * 1024 * 1024)) {
      setError("Choose up to 20 photos, each no larger than 10 MB.");
      return;
    }
    setFiles((old) => [...old, ...incoming]);
  }
  async function upload() {
    setBusy(true);
    onBusyChange(true);
    setError("");
    try {
      const body = new FormData();
      files.forEach((file) => body.append("photos", file));
      await api(`/api/items/${itemId}/photos`, { method: "POST", body });
      setFiles([]);
      await onChanged();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
      onBusyChange(false);
    }
  }
  return (
    <div className="photo-upload">
      <Field label="Add photos (JPEG / PNG)">
        <input
          type="file"
          accept="image/jpeg,image/png"
          multiple
          disabled={disabled || busy}
          onChange={(e) => {
            add(Array.from(e.target.files ?? []));
            e.target.value = "";
          }}
        />
      </Field>
      <div className="form-grid">
        {["Front", "Back"].map((side) => (
          <Field key={side} label={`Take ${side.toLowerCase()} photo`}>
            <input
              type="file"
              accept="image/jpeg,image/png"
              capture="environment"
              disabled={disabled || busy}
              onChange={(e) => {
                add(
                  Array.from(e.target.files ?? []).map(
                    (f) => new File([f], `${side}-${f.name}`, { type: f.type }),
                  ),
                );
                e.target.value = "";
              }}
            />
          </Field>
        ))}
      </div>
      {files.length > 0 && (
        <>
          <div className="photo-entry-grid">
            {files.map((file, index) => (
              <div key={index}>
                <img src={previews[index]} alt={`Pending ${file.name}`} />
                <small>{file.name}</small>
                <button
                  className="button quiet"
                  disabled={busy}
                  onClick={() => setFiles((old) => old.filter((_, i) => i !== index))}
                >
                  Remove
                </button>
              </div>
            ))}
          </div>
          <button
            className="button secondary"
            disabled={disabled || busy}
            onClick={() => void upload()}
          >
            {busy ? "Uploading…" : `Upload ${files.length} photos`}
          </button>
        </>
      )}
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      <p className="hint">
        Up to 20 photos per batch, 10 MB each, 100 MB total. Originals stay intact. Save form
        changes before uploading.
      </p>
    </div>
  );
}
