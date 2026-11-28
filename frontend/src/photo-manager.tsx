import { CatalogDownload, CatalogImage } from "./catalog-media";
import { useState } from "react";
import { api } from "./api";
import { Icon } from "./icons";
import type { Item } from "./types";

export function PhotoManager({
  item,
  onChanged,
  disabled,
  onBusyChange,
  unsaved,
}: {
  item: Item;
  onChanged: () => Promise<void>;
  disabled: boolean;
  onBusyChange: (busy: boolean) => void;
  unsaved: boolean;
}) {
  const [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [remove, setRemove] = useState("");
  async function change(task: () => Promise<unknown>) {
    if (disabled || busy || unsaved) return;
    setBusy(true);
    onBusyChange(true);
    setError("");
    try {
      await task();
      setRemove("");
      await onChanged();
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : "Could not change photos");
    } finally {
      setBusy(false);
      onBusyChange(false);
    }
  }
  function arrange(pid: string, action: "cover" | "up" | "down" | "rotate") {
    const order = item.photos.map((p) => p.id);
    const index = order.indexOf(pid);
    const rotations: Record<string, number> = {};
    if (action === "cover") {
      order.splice(index, 1);
      order.unshift(pid);
    }
    if (action === "up" || action === "down") {
      const target = index + (action === "up" ? -1 : 1);
      [order[index], order[target]] = [order[target], order[index]];
    }
    if (action === "rotate") rotations[pid] = ((item.photos[index].rotation ?? 0) + 90) % 360;
    void change(() =>
      api(`/api/items/${item.id}/photos`, {
        method: "PUT",
        body: JSON.stringify({ order, rotations }),
      }),
    );
  }
  return (
    <div className="photo-list">
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      {item.photos.map((photo, index) => (
        <div key={photo.id} className="managed-photo">
          <div className="photo-row">
            <CatalogImage src={photo.thumbnailUrl ?? photo.url} alt="" />
            <span>
              {photo.name}
              {index === 0 && <small>Cover photo</small>}
            </span>
            <CatalogDownload href={`/api/photos/${photo.id}?download=1`} download>
              Download original
            </CatalogDownload>
          </div>
          {!item.archivedAt && (
            <div className="photo-actions">
              <button
                type="button"
                className="button quiet"
                disabled={disabled || busy || index === 0}
                onClick={() => arrange(photo.id, "cover")}
              >
                Set cover
              </button>
              <button
                type="button"
                className="button quiet"
                aria-label={`Move ${photo.name} earlier`}
                disabled={disabled || busy || index === 0}
                onClick={() => arrange(photo.id, "up")}
              >
                <Icon name="arrowLeft" />
              </button>
              <button
                type="button"
                className="button quiet"
                aria-label={`Move ${photo.name} later`}
                disabled={disabled || busy || index === item.photos.length - 1}
                onClick={() => arrange(photo.id, "down")}
              >
                <Icon name="arrowRight" />
              </button>
              <button
                type="button"
                className="button quiet"
                disabled={disabled || busy}
                onClick={() => arrange(photo.id, "rotate")}
              >
                Rotate 90°
              </button>
              <button
                type="button"
                className="button quiet"
                disabled={disabled || busy}
                onClick={() => setRemove(photo.id)}
              >
                Remove
              </button>
            </div>
          )}
          {remove === photo.id && (
            <div className="inline-confirm">
              <p>Remove this photo from the item and its listing selection?</p>
              <button
                className="button danger"
                disabled={disabled || busy || unsaved}
                onClick={() =>
                  void change(() => api(`/api/photos/${photo.id}`, { method: "DELETE" }))
                }
              >
                Confirm removal
              </button>
              <button className="button quiet" onClick={() => setRemove("")}>
                Keep photo
              </button>
            </div>
          )}
        </div>
      ))}
      {unsaved && <p className="hint">Save or discard form changes before changing photos.</p>}
      <p className="hint">
        Rotation affects the display and listing packets. Original downloads keep the uploaded
        bytes.
      </p>
    </div>
  );
}
