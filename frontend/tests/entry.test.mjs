import assert from "node:assert/strict";
import { test } from "node:test";
import { nextDraft } from "../src/entry.ts";
import { clearRecovery, readDraft, recoveryKey } from "../src/drafts.ts";

const draft = {
  title: "Card",
  familyId: "family",
  kind: "Trading card",
  condition: "Near mint",
  status: "reserved",
  locationId: "binder",
  notes: "One-off notes",
  quantity: 5,
  sku: "COPY-1",
  currency: "USD",
  askingPriceText: "3.29",
  costText: "2.10",
  details: { set: "Base", cardNumber: "4", certNumber: "123", serial: "777", identifier: "unique" },
};
test("save-and-add clears copy identifiers while preserving common entry fields", () => {
  const fresh = nextDraft(draft);
  assert.deepEqual(fresh.details, { set: "Base", cardNumber: "4" });
  for (const field of ["title", "familyId", "sku", "notes", "askingPriceText", "costText"])
    assert.equal(fresh[field], "");
  assert.equal(fresh.quantity, 1);
  assert.equal(fresh.status, "owned");
  assert.equal(fresh.locationId, "binder");
  assert.equal(fresh.kind, "Trading card");
  assert.equal(draft.details.certNumber, "123");
});
test("draft recovery is owner-scoped and tolerates corrupt or unavailable storage", (t) => {
  const entries = new Map();
  globalThis.sessionStorage = {
    getItem: (key) => entries.get(key) ?? null,
    setItem: (key, value) => entries.set(key, value),
    removeItem: (key) => entries.delete(key),
    key: (index) => Array.from(entries.keys())[index],
    get length() {
      return entries.size;
    },
  };
  t.after(() => delete globalThis.sessionStorage);
  const saved = { collectionId: "collection", itemId: "", mode: "new", draft };
  sessionStorage.setItem(recoveryKey("owner"), JSON.stringify(saved));
  assert.deepEqual(readDraft("owner"), saved);
  assert.equal(readDraft("another-owner"), null);
  sessionStorage.setItem("shoal:listing:owner:item-a", "saved");
  sessionStorage.setItem("shoal:listing:owner:item-b", "saved");
  sessionStorage.setItem("shoal:listing:another-owner:item-a", "saved");
  clearRecovery("owner", "item-a");
  assert.equal(readDraft("owner"), null);
  assert.equal(sessionStorage.getItem("shoal:listing:owner:item-b"), "saved");
  assert.equal(sessionStorage.getItem("shoal:listing:owner:item-a"), null);
  clearRecovery("owner");
  assert.equal(sessionStorage.getItem("shoal:listing:owner:item-b"), null);
  assert.equal(sessionStorage.getItem("shoal:listing:another-owner:item-a"), "saved");
  for (const bad of [
    "{",
    JSON.stringify({ ...saved, mode: "other" }),
    JSON.stringify({ ...saved, draft: { ...draft, details: { set: 3 } } }),
    JSON.stringify({ ...saved, mode: "edit", itemId: "" }),
  ]) {
    sessionStorage.setItem(recoveryKey("owner"), bad);
    assert.equal(readDraft("owner"), null);
  }
  sessionStorage.getItem = () => {
    throw new Error("disabled");
  };
  assert.equal(readDraft("owner"), null);
});
