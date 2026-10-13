import type { ItemDraft } from "./types";

export function nextDraft(draft: ItemDraft): ItemDraft {
  const details = { ...draft.details };
  for (const key of ["certNumber", "serial", "identifier"]) delete details[key];
  return {
    ...draft,
    title: "",
    familyId: "",
    sku: "",
    notes: "",
    quantity: 1,
    status: "owned",
    details,
    askingPriceText: "",
    costText: "",
  };
}
