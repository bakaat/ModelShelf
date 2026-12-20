import { useMemo } from "react";
import { useLibraries } from "../../api/hooks";
import type { ListModelsQuery } from "../../api/types";

// Labels for the filters in effect, in the order the sidebar lists them.
// Search and sort are left out: both are visible elsewhere on the page.
export function activeFilterChips(
  query: ListModelsQuery,
  libraryLabels: Map<number, string>
): string[] {
  const chips: string[] = [];
  if (query.folder) {
    chips.push(query.folder);
  } else if (query.library) {
    chips.push(libraryLabels.get(query.library) ?? `Library #${query.library}`);
  }
  if (query.printed !== undefined) {
    const label = query.printed ? "Printed" : "Not yet";
    chips.push(query.printed_by === "me" ? `${label} by me` : label);
  }
  chips.push(...(query.tags ?? []));
  if (query.status === "missing") chips.push("Missing");
  return chips;
}

export interface FilterSummaryProps {
  query: ListModelsQuery;
  open: boolean;
  onOpen: () => void;
}

// Mobile one-line bar: shows the active filters and opens the filter panel.
export function FilterSummary({ query, open, onOpen }: FilterSummaryProps) {
  const libraries = useLibraries();
  const libraryLabels = useMemo(() => {
    const map = new Map<number, string>();
    for (const lib of libraries.data ?? []) {
      map.set(lib.id, lib.label || lib.rel_path || lib.path);
    }
    return map;
  }, [libraries.data]);
  const chips = activeFilterChips(query, libraryLabels);

  return (
    <button
      type="button"
      className="filter-summary"
      aria-expanded={open}
      aria-controls="filter-panel"
      onClick={onOpen}
    >
      <svg
        className="filter-summary-icon"
        width="18"
        height="18"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        aria-hidden="true"
      >
        <path d="M4 6h16M7 12h10M10 18h4" />
      </svg>
      <span className="filter-summary-title">Filters</span>
      {chips.length > 0 && <span className="filter-summary-count">{chips.length}</span>}
      <span className="filter-summary-chips">
        {chips.length === 0 ? (
          <span className="muted">None</span>
        ) : (
          chips.map((c, i) => (
            <span key={`${i}:${c}`} className="chip-static">
              {c}
            </span>
          ))
        )}
      </span>
      <svg
        className="filter-summary-icon"
        width="18"
        height="18"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        aria-hidden="true"
      >
        <path d="M6 9l6 6 6-6" />
      </svg>
    </button>
  );
}
