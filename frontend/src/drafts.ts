import type { ItemDraft } from "./types";
export type RecoveredDraft = {
  collectionId: string;
  itemId: string;
  mode: "new" | "edit";
  draft: ItemDraft;
};
export const recoveryKey = (owner: string) => `shoal:draft:${owner}`;
export function readDraft(owner: string): RecoveredDraft | null {
  try {
    const value = JSON.parse(
      sessionStorage.getItem(recoveryKey(owner)) ?? "null",
    ) as RecoveredDraft | null;
    if (
      !value ||
      typeof value.collectionId !== "string" ||
      !value.collectionId ||
      typeof value.itemId !== "string" ||
      (value.mode === "edit" && !value.itemId) ||
      !["new", "edit"].includes(value.mode) ||
      !value.draft
    )
      return null;
    const draft = value.draft;
    for (const key of [
      "title",
      "familyId",
      "kind",
      "condition",
      "status",
      "locationId",
      "notes",
      "sku",
      "currency",
      "askingPriceText",
      "costText",
    ] as const)
      if (typeof draft[key] !== "string") return null;
    if (
      !Number.isInteger(draft.quantity) ||
      !draft.details ||
      typeof draft.details !== "object" ||
      Array.isArray(draft.details) ||
      Object.values(draft.details).some((fieldValue) => typeof fieldValue !== "string")
    )
      return null;
    return value;
  } catch {
    return null;
  }
}
export function clearRecovery(owner: string, itemId?: string) {
  try {
    const prefix = `shoal:listing:${owner}:`;
    for (let index = sessionStorage.length - 1; index >= 0; index--) {
      const key = sessionStorage.key(index);
      if (
        key &&
        ((itemId === undefined &&
          (key === recoveryKey(owner) || key === `shoal:import:${owner}`)) ||
          (itemId === undefined ? key.startsWith(prefix) : key === prefix + itemId))
      )
        sessionStorage.removeItem(key);
    }
  } catch {
    /* Storage can be disabled by browser policy. */
  }
}

export function clearItemRecovery(owner: string) {
  try {
    sessionStorage.removeItem(recoveryKey(owner));
  } catch {
    /* Storage can be disabled by browser policy. */
  }
}
