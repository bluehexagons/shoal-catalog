import type { ReactNode } from "react";
import type { InventoryPage } from "./types";
export function Field({
  label,
  children,
  wide = false,
}: {
  label: string;
  children: ReactNode;
  wide?: boolean;
}) {
  return (
    <label className={`field${wide ? " wide" : ""}`}>
      <span>{label}</span>
      {children}
    </label>
  );
}

export function Pagination({
  page,
  loading,
  onPage,
  label = "Item pages",
}: {
  page: Pick<InventoryPage, "total" | "limit" | "offset"> | null;
  loading: boolean;
  onPage: (offset: number) => void;
  label?: string;
}) {
  if (!page || page.total <= page.limit) return null;
  return (
    <nav className="inventory-pagination" aria-label={label}>
      <button
        className="button quiet"
        disabled={loading || page.offset === 0}
        onClick={() => onPage(Math.max(0, page.offset - page.limit))}
      >
        Previous
      </button>
      <span className="muted">
        Page {Math.floor(page.offset / page.limit) + 1} of {Math.ceil(page.total / page.limit)}
      </span>
      <button
        className="button quiet"
        disabled={loading || page.offset + page.limit >= page.total}
        onClick={() => onPage(page.offset + page.limit)}
      >
        Next
      </button>
    </nav>
  );
}
