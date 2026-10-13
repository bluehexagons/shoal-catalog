export type HistoryEvent = { id: string; type: string; detail: string; createdAt: string };

export function describeEvent(event: HistoryEvent, locations: { id: string; name: string }[]) {
  const titles: Record<string, string> = {
    created: "Item added",
    updated: "Item details updated",
    archived: "Item archived",
    restored: "Item restored",
    sold: "Sale recorded",
    "photo added": "Photo added",
    "listing draft": "Listing draft saved",
    "listing ready": "Listing marked ready",
    "listing posted": "Listing marked posted",
    "listing ended": "Listing ended",
  };
  if (event.type === "moved") {
    const [from, to] = event.detail.split(" -> ");
    const name = (id: string | undefined) =>
      id
        ? (locations.find((location) => location.id === id)?.name ?? "Unknown location")
        : "No location";
    return { title: "Location changed", detail: `${name(from)} → ${name(to)}` };
  }
  return {
    title: titles[event.type] ?? "Activity recorded",
    detail:
      event.type === "created" ||
      event.type === "updated" ||
      event.type === "photo added" ||
      event.type.startsWith("listing ")
        ? event.detail
        : "",
  };
}
