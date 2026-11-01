import assert from "node:assert/strict";
import { test } from "node:test";
import { photoSelectionError } from "../src/photo-selection.ts";
import { locationLabel } from "../src/location-label.ts";
import { printGroups } from "../src/print-groups.ts";

test("photo batches validate combined size and accept the exact byte limit", () => {
  const photo = { size: 10 * 1024 * 1024 };
  assert.equal(photoSelectionError(Array.from({ length: 10 }, () => ({ ...photo }))), "");
  assert.match(
    photoSelectionError(Array.from({ length: 11 }, () => ({ ...photo }))),
    /100 MB in total/,
  );
  assert.match(photoSelectionError(Array.from({ length: 21 }, () => ({ size: 1 }))), /up to 20/);
  assert.match(photoSelectionError([{ size: photo.size + 1 }]), /10 MB/);
  assert.equal(photoSelectionError([{ size: 1 }, photo]), "");
});

test("pick lists retain separate physical locations with identical display names", () => {
  const collections = [
    { id: "a", name: "Cards" },
    { id: "b", name: "Cards" },
  ];
  const locations = [
    { id: "one", collectionId: "a", name: "Binder" },
    { id: "two", collectionId: "a", name: "Binder" },
    { id: "three", collectionId: "b", name: "Binder" },
  ];
  const items = [
    { id: "i1", collectionId: "a", locationId: "one" },
    { id: "i2", collectionId: "a", locationId: "two" },
    { id: "i3", collectionId: "b", locationId: "three" },
    { id: "i4", collectionId: "a", locationId: "one" },
    { id: "i5", collectionId: "a", locationId: "" },
    { id: "i6", collectionId: "b", locationId: "" },
  ];
  const groups = printGroups(items, collections, locations);
  assert.equal(groups.length, 5);
  assert.equal(new Set(groups.map((group) => group.id)).size, 5);
  assert.equal(new Set(groups.map((group) => group.label)).size, 5);
  assert.deepEqual(
    groups.find((group) => group.items.some((item) => item.id === "i1")).items.map((i) => i.id),
    ["i1", "i4"],
  );
  assert.equal(groups.flatMap((group) => group.items).length, items.length);
});

test("location choices distinguish identical paths without changing unique labels", () => {
  const locations = [
    { id: "one", collectionId: "a", name: "Pocket", path: "Binder / Pocket" },
    { id: "two", collectionId: "a", name: "Pocket", path: "Binder / Pocket" },
    { id: "three", collectionId: "a", name: "Pocket", path: "Box / Pocket" },
  ];
  assert.equal(locationLabel(locations[0], locations), "Binder / Pocket · one");
  assert.equal(locationLabel(locations[1], locations), "Binder / Pocket · two");
  assert.equal(locationLabel(locations[2], locations), "Box / Pocket");
});
