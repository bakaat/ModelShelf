import { useCallback, useState } from "react";
import { useModels } from "../../api/hooks";
import type { ListModelsQuery } from "../../api/types";
import { FilterRail } from "./FilterRail";
import { MissingBanner } from "./MissingBanner";
import { ModelGrid } from "./ModelGrid";
import { ModelTable } from "./ModelTable";
import { TopBar } from "./TopBar";
import { useListState } from "./useListState";

const VIEW_KEY = "modelshelf.view";
type ViewMode = "grid" | "table";

function readViewMode(): ViewMode {
  try {
    return window.localStorage.getItem(VIEW_KEY) === "table" ? "table" : "grid";
  } catch {
    return "grid";
  }
}

function saveViewMode(mode: ViewMode): void {
  try {
    window.localStorage.setItem(VIEW_KEY, mode);
  } catch {
    // Ignore storage errors.
  }
}

export function ListPage() {
  const { query, set, clear } = useListState();
  const [view, setView] = useState<ViewMode>(readViewMode);
  const models = useModels(query);

  const handleView = (next: ViewMode) => {
    setView(next);
    saveViewMode(next);
  };

  const handleSearchChange = useCallback(
    (q: string) => set({ q: q || undefined }, { replace: true }),
    [set]
  );

  const total = models.data?.total ?? 0;
  const page = models.data?.page ?? query.page ?? 1;
  const perPage = models.data?.per_page ?? query.per_page ?? 48;
  const totalPages = Math.max(1, Math.ceil(total / perPage));
  const items = models.data?.items ?? [];

  return (
    <div className="app-shell">
      <div className="app-frame">
        <TopBar search={query.q ?? ""} onSearchChange={handleSearchChange} />
        <MissingBanner />
        <div className="body-layout">
          <FilterRail query={query} onChange={set} />
          <main className="main-pane">
            <div className="toolbar">
              <span className="mono">
                {models.isPending
                  ? "Loading models…"
                  : `${total} ${total === 1 ? "model" : "models"}`}
              </span>
              <div className="row">
                <label className="row" style={{ gap: 6 }}>
                  <span className="muted">Sort</span>
                  <select
                    className="input"
                    aria-label="Sort models"
                    value={query.sort ?? "-added"}
                    onChange={(e) => set({ sort: e.target.value as ListModelsQuery["sort"] })}
                  >
                    <option value="-added">Newest first</option>
                    <option value="added">Oldest first</option>
                    <option value="name">Name A–Z</option>
                    <option value="-name">Name Z–A</option>
                    <option value="-size">Largest first</option>
                    <option value="size">Smallest first</option>
                  </select>
                </label>
                <div className="seg" role="group" aria-label="View mode">
                  <button
                    type="button"
                    className={view === "grid" ? "on" : ""}
                    aria-pressed={view === "grid"}
                    onClick={() => handleView("grid")}
                  >
                    Grid
                  </button>
                  <button
                    type="button"
                    className={view === "table" ? "on" : ""}
                    aria-pressed={view === "table"}
                    onClick={() => handleView("table")}
                  >
                    Table
                  </button>
                </div>
              </div>
            </div>

            {models.isError && (
              <div className="alert-error" role="alert">
                {models.error instanceof Error ? models.error.message : "Could not load models"}
              </div>
            )}

            {!models.isPending && !models.isError && items.length === 0 && (
              <div className="empty-state stack">
                <p style={{ margin: 0 }}>No models match these filters</p>
                <div>
                  <button type="button" onClick={clear}>
                    Clear filters
                  </button>
                </div>
              </div>
            )}

            {items.length > 0 &&
              (view === "grid" ? <ModelGrid items={items} /> : <ModelTable items={items} />)}

            {totalPages > 1 && (
              <nav className="pager" aria-label="Pagination">
                <button
                  type="button"
                  disabled={page <= 1}
                  onClick={() => set({ page: page - 1 })}
                >
                  Previous
                </button>
                <span className="mono muted">
                  Page {page} of {totalPages}
                </span>
                <button
                  type="button"
                  disabled={page >= totalPages}
                  onClick={() => set({ page: page + 1 })}
                >
                  Next
                </button>
              </nav>
            )}
          </main>
        </div>
      </div>
    </div>
  );
}
