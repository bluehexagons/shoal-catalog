import { useEffect, useState } from "react";
import { api } from "./api";
import { Field } from "./ui";
import { moneyText, parseMoney } from "./money";
import type { Item, ItemDraft } from "./types";

type Template = { id: string; name: string; draft: Item };
export function templateDraft(item: Item): ItemDraft {
  return {
    title: item.title,
    kind: item.kind,
    quantity: item.quantity,
    condition: item.condition,
    status: item.status,
    locationId: item.locationId,
    details: item.details,
    notes: item.notes,
    currency: item.currency,
    sku: "",
    familyId: "",
    askingPriceText: moneyText(item.askingPriceMinor),
    costText: moneyText(item.costMinor),
  };
}
export function TemplateControls({
  collectionId,
  draft,
  onApply,
}: {
  collectionId: string;
  draft: ItemDraft;
  onApply: (draft: ItemDraft) => void;
}) {
  const [templates, setTemplates] = useState<Template[]>([]),
    [selected, setSelected] = useState(""),
    [name, setName] = useState(""),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    api<Template[]>(`/api/templates?collection=${collectionId}`, { signal: controller.signal })
      .then(setTemplates)
      .catch((failure) => {
        if (!controller.signal.aborted) setError(failure.message);
      });
    return () => controller.abort();
  }, [collectionId]);
  async function save() {
    setBusy(true);
    setError("");
    try {
      const { askingPriceText, costText, ...fields } = draft;
      await api("/api/templates", {
        method: "POST",
        body: JSON.stringify({
          name,
          collectionId,
          draft: {
            ...fields,
            askingPriceMinor: parseMoney(askingPriceText),
            costMinor: parseMoney(costText),
          },
        }),
      });
      setTemplates(await api<Template[]>(`/api/templates?collection=${collectionId}`));
      setName("");
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : "Could not save template");
    } finally {
      setBusy(false);
    }
  }
  async function remove() {
    setBusy(true);
    try {
      await api(`/api/templates/${selected}`, { method: "DELETE" });
      setTemplates((old) => old.filter((template) => template.id !== selected));
      setSelected("");
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : "Could not remove template");
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="template-controls">
      <h3>Entry templates</h3>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      <div className="inline-form">
        <Field label="Saved template">
          <select value={selected} onChange={(event) => setSelected(event.target.value)}>
            <option value="">Choose a template</option>
            {templates.map((template) => (
              <option key={template.id} value={template.id}>
                {template.name}
              </option>
            ))}
          </select>
        </Field>
        <button
          type="button"
          className="button secondary"
          disabled={!selected || busy}
          onClick={() => {
            const template = templates.find((value) => value.id === selected);
            if (template) onApply(templateDraft(template.draft));
          }}
        >
          Apply template
        </button>
        <button
          type="button"
          className="button quiet"
          disabled={!selected || busy}
          onClick={() => void remove()}
        >
          Remove template
        </button>
      </div>
      <div className="inline-form">
        <Field label="Template name">
          <input
            value={name}
            onKeyDown={(event) => {
              if (event.key === "Enter") {
                event.preventDefault();
                if (name.trim() && !busy) void save();
              }
            }}
            onChange={(event) => setName(event.target.value)}
            maxLength={100}
          />
        </Field>
        <button
          type="button"
          className="button quiet"
          disabled={!name.trim() || busy}
          onClick={() => void save()}
        >
          Save form as template
        </button>
      </div>
      <p className="hint">
        Templates reuse form fields in this collection. SKU and copy links start fresh. Saving an
        existing template name replaces that template.
      </p>
    </section>
  );
}
