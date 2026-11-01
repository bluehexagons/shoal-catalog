import type { HistoryEvent } from "./history";
export type Theme = "auto" | "light" | "dark";
export type Session = { configured: boolean; authenticated: boolean; username?: string };
export type Account = { username: string; theme: Theme; userId: string };
export type Collection = { id: string; name: string; description: string; count: number };
export type Location = {
  id: string;
  name: string;
  collectionId: string;
  parentId?: string;
  path?: string;
};
export type Photo = {
  id: string;
  name: string;
  url: string;
  rotation: number;
  thumbnailUrl: string;
};
export type Item = {
  id: string;
  collectionId: string;
  familyId: string;
  sourceItemId: string;
  transferredQuantity: number;
  title: string;
  kind: string;
  condition: string;
  status: string;
  locationId: string;
  notes: string;
  quantity: number;
  remainingQuantity: number;
  createdAt: string;
  details: Record<string, string>;
  photos: Photo[];
  sku: string;
  askingPriceMinor: number | null;
  costMinor: number | null;
  currency: string;
  listingState: string;
  archivedAt: string | null;
};
export type ItemDraft = Pick<
  Item,
  | "title"
  | "familyId"
  | "kind"
  | "condition"
  | "status"
  | "locationId"
  | "notes"
  | "quantity"
  | "details"
  | "sku"
  | "currency"
> & { askingPriceText: string; costText: string };
export type Listing = {
  id: string;
  itemId: string;
  title: string;
  description: string;
  priceMinor: number | null;
  currency: string;
  channel: string;
  state: "draft" | "ready" | "posted" | "ended";
  photoIds: string[];
};
export type InventoryPage = { items: Item[]; total: number; limit: number; offset: number };
export type HistoryPage = { events: HistoryEvent[]; total: number; limit: number; offset: number };
export type SalesPage = { sales: Sale[]; total: number; limit: number; offset: number };
export type Sale = {
  itemId: string;
  itemTitle: string;
  sku: string;
  id: string;
  quantity: number;
  grossMinor: number;
  feesMinor: number;
  shippingMinor: number;
  costBasisMinor: number | null;
  netMinor: number;
  resultMinor: number | null;
  currency: string;
  channel: string;
  soldAt: string;
  reversedAt: string;
  reversalReason: string;
  notes: string;
};
export type View =
  | "overview"
  | "inventory"
  | "collection"
  | "account"
  | "transfer"
  | "ledger"
  | "trades"
  | "acquisitions"
  | "duplicates";
export type ImportResult = {
  collections: number;
  items: number;
  photos: number;
  listings: number;
  sales: number;
};
