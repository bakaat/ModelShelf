import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { useModels, useSession } from "../../api/hooks";
import type { ListModelsQuery } from "../../api/types";
import { FilterRail } from "./FilterRail";
import { MissingBanner } from "./MissingBanner";
import { ModelGrid } from "./ModelGrid";
import { ModelTable } from "./ModelTable";
import { TopBar } from "./TopBar";
import { loadView, saveView } from "./savedView";
import { searchForView, useListState } from "./useListState";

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
  const session = useSession();
  const location = useLocation();
  const navigate = useNavigate();
  const resolved = session.data !== undefined;
  const userId = session.data?.user?.id;
  // View mode: the user's pick wins, then their saved mode, then the global key.
  const [globalView, setGlobalView] = useState<ViewMode>(readViewMode);
  const [pick, setPick] = useState<{ userId?: number; mode: ViewMode } | null>(null);
  const savedMode = useMemo(
    () => (userId === undefined ? undefined : loadView(userId)?.view),
    [userId]
  );
  const view = (pick?.userId === userId ? pick?.mode : undefined) ?? savedMode ?? globalView;
  // User id the restore decision was last made for; null while logged out.
  const decidedFor = useRef<number | null>(null);
  // Set once the logged-in user changes a saved field; reset per user.
  const dirty = useRef(false);

  // Restore once per user, when their id becomes known, and only onto an
  // empty query string. A URL with a query always wins.
  useEffect(() => {
    if (userId === undefined) {
      decidedFor.current = null;
      dirty.current = false;
      return;
    }
    if (decidedFor.current === userId) return;
    decidedFor.current = userId;
    dirty.current = false;
    const saved = loadView(userId);
    if (!saved) return;
    if (location.search !== "") return;
    const search = searchForView(saved);
    if (search !== "") navigate({ pathname: location.pathname, search }, { replace: true });
  }, [userId, location.search, location.pathname, navigate]);

  // A link to "printed by me" means nothing logged out: drop it, but only
  // once the session is known so a logged-in user's link survives loading.
  useEffect(() => {
    if (resolved && userId === undefined && query.printed_by) {
      set({ printed_by: undefined, page: query.page }, { replace: true });
    }
  }, [resolved, userId, query.printed_by, query.page, set]);

  useEffect(() => {
    if (userId === undefined || decidedFor.current !== userId || !dirty.current) return;
    saveView(userId, {
      sort: query.sort,
      view,
      library: query.library,
      folder: query.folder,
      tags: query.tags,
      printed: query.printed,
      printed_by: query.printed_by,
    });
  }, [userId, view, query]);

  const apiQuery = userId === undefined ? { ...query, printed_by: undefined } : query;
  const models = useModels(apiQuery, resolved || query.printed_by === undefined);

  const setFilter = useCallback(
    (patch: Partial<ListModelsQuery>) => {
      dirty.current = true;
      set(patch);
    },
    [set]
  );

  const clearFilters = useCallback(() => {
    dirty.current = true;
    clear();
  }, [clear]);

  const handleView = (next: ViewMode) => {
    setPick({ userId, mode: next });
    if (userId === undefined) {
      setGlobalView(next);
      saveViewMode(next);
    } else {
      dirty.current = true;
    }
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
          <FilterRail query={query} onChange={setFilter} loggedIn={userId !== undefined} />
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
                    onChange={(e) => setFilter({ sort: e.target.value as ListModelsQuery["sort"] })}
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
                  <button type="button" onClick={clearFilters}>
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
