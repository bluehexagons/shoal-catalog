import type { Item, Collection, Location } from "./types";
export function printGroups(items: Item[], collections: Collection[], locations: Location[]) {
  const groups = new Map<string, { id: string; label: string; items: Item[] }>();
  for (const item of items) {
    const id = JSON.stringify([item.collectionId, item.locationId]);
    const place = locations.find((l) => l.id === item.locationId);
    const label = `${collections.find((c) => c.id === item.collectionId)?.name ?? "Collection"} / ${place?.path || place?.name || "Unassigned"}`;
    let group = groups.get(id);
    if (!group) {
      group = { id, label, items: [] };
      groups.set(id, group);
    }
    group.items.push(item);
  }
  const result = Array.from(groups.values());
  const labels = new Map<string, number>();
  for (const group of result) labels.set(group.label, (labels.get(group.label) ?? 0) + 1);
  for (const group of result) {
    if ((labels.get(group.label) ?? 0) > 1) {
      const item = group.items[0]!;
      group.label += ` · ${item.locationId || item.collectionId}`;
    }
  }
  return result.toSorted((a, b) => a.label.localeCompare(b.label) || a.id.localeCompare(b.id));
}
