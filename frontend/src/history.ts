export type HistoryEvent = { id: string; type: string; detail: string; createdAt: string };

export function describeEvent(
  event: HistoryEvent,
  locations: { id: string; name: string; path?: string }[],
) {
  const titles: Record<string, string> = {
    created: "Item added",
    updated: "Item details updated",
    "tags updated": "Tags updated",
    "custom fields updated": "Custom fields updated",
    "trade given": "Items given in trade",
    "trade received": "Items received in trade",
    "trade reversed": "Trade reversed",
    archived: "Item archived",
    "lot split": "Lot split into copies",
    "split from lot": "Created from a lot",
    "purchase linked": "Linked to a purchase",
    restored: "Item restored",
    sold: "Sale recorded",
    "photo added": "Photo added",
    "photo removed": "Photo removed",
    "photos arranged": "Photo order / orientation updated",
    "location renamed": "Location renamed",
    "sale reversed": "Sale reversed",
    "bulk updated": "Item updated in bulk",
    imported: "Item imported",
    "listing draft": "Listing draft saved",
    "listing ready": "Listing marked ready",
    "listing posted": "Listing marked posted",
    "listing ended": "Listing ended",
  };
  if (event.type === "location changed") {
    try {
      const { from, to } = JSON.parse(event.detail);
      if (typeof from === "string" && typeof to === "string")
        return { title: "Location changed", detail: `${from} → ${to}` };
    } catch {
      /* Fall back gracefully if an old event is malformed. */
    }
    return { title: "Location changed", detail: "Location details unavailable" };
  }
  if (event.type === "moved") {
    const [from, to] = event.detail.split(" -> ");
    const name = (id: string | undefined) =>
      id
        ? locations.find((location) => location.id === id)?.path ||
          locations.find((location) => location.id === id)?.name ||
          "Unknown location"
        : "No location";
    return { title: "Location changed", detail: `${name(from)} → ${name(to)}` };
  }
  return {
    title: titles[event.type] ?? "Activity recorded",
    detail:
      event.type === "created" ||
      event.type === "updated" ||
      [
        "lot split",
        "photo added",
        "photo removed",
        "photos arranged",
        "location renamed",
        "sale reversed",
        "bulk updated",
        "imported",
      ].includes(event.type) ||
      event.type.startsWith("listing ")
        ? event.detail
        : "",
  };
}
