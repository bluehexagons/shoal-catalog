import type { Location } from "./types";

// Different physical locations may intentionally share a name and parent.
export function locationLabel(location: Location | undefined, locations: Location[]): string {
  if (!location) return "Unassigned";
  const path = location.path || location.name;
  const ambiguous = locations.some(
    (other) =>
      other.id !== location.id &&
      other.collectionId === location.collectionId &&
      (other.path || other.name) === path,
  );
  return ambiguous ? `${path} · ${location.id}` : path;
}
