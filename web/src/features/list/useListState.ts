import { useCallback, useMemo } from "react";
import { useSearchParams } from "react-router-dom";
import type { ListModelsQuery } from "../../api/types";
import type { SavedView } from "./savedView";

const VALID_SORTS = new Set(["name", "-name", "added", "-added", "size", "-size"]);
const DIGITS_RE = /^\d+$/;

function parsePositiveInt(raw: string | null): number | undefined {
  if (!raw || !DIGITS_RE.test(raw)) return undefined;
  const n = Number.parseInt(raw, 10);
  return Number.isSafeInteger(n) && n >= 1 ? n : undefined;
}

function parseSearchParams(sp: URLSearchParams): ListModelsQuery {
  const q = sp.get("q") || undefined;
  const folder = sp.get("folder") || undefined;
  const library = parsePositiveInt(sp.get("library"));

  const rawTags = sp.get("tags");
  const tags = rawTags
    ? rawTags
        .split(",")
        .map((t) => t.trim())
        .filter(Boolean)
    : undefined;

  const rawPrinted = sp.get("printed");
  const printed =
    rawPrinted === "true" ? true : rawPrinted === "false" ? false : undefined;

  // printed_by only means something next to a printed filter.
  const printed_by =
    printed !== undefined && sp.get("printed_by") === "me" ? ("me" as const) : undefined;

  const rawStatus = sp.get("status");
  const status: "present" | "missing" = rawStatus === "missing" ? "missing" : "present";

  const rawSort = sp.get("sort");
  const sort =
    rawSort && VALID_SORTS.has(rawSort)
      ? (rawSort as ListModelsQuery["sort"])
      : "-added";

  const page = parsePositiveInt(sp.get("page")) ?? 1;

  return {
    q,
    library,
    folder,
    tags: tags && tags.length > 0 ? tags : undefined,
    printed,
    printed_by,
    status,
    sort,
    page,
    per_page: 48,
  };
}

export function toSearchParams(next: ListModelsQuery): URLSearchParams {
  const params = new URLSearchParams();
  if (next.q) params.set("q", next.q);
  if (next.library) params.set("library", String(next.library));
  if (next.folder) params.set("folder", next.folder);
  if (next.tags && next.tags.length > 0) params.set("tags", next.tags.join(","));
  if (next.printed !== undefined) {
    params.set("printed", String(next.printed));
    if (next.printed_by === "me") params.set("printed_by", "me");
  }
  if (next.status === "missing") params.set("status", "missing");
  if (next.sort && next.sort !== "-added") params.set("sort", next.sort);
  if (next.page && next.page > 1) params.set("page", String(next.page));
  return params;
}

// Query string for a saved view; values are validated like any URL.
export function searchForView(v: SavedView): string {
  const raw = new URLSearchParams();
  if (v.sort) raw.set("sort", v.sort);
  if (v.library) raw.set("library", String(v.library));
  if (v.folder) raw.set("folder", v.folder);
  if (v.tags?.length) raw.set("tags", v.tags.join(","));
  if (v.printed !== undefined) raw.set("printed", String(v.printed));
  if (v.printed_by) raw.set("printed_by", v.printed_by);
  const qs = toSearchParams(parseSearchParams(raw)).toString();
  return qs ? `?${qs}` : "";
}

// History options for a list-state change: replace the entry and/or carry router state.
export type ListNavOptions = { replace?: boolean; state?: unknown };

export function useListState() {
  const [searchParams, setSearchParams] = useSearchParams();

  const query = useMemo(() => parseSearchParams(searchParams), [searchParams]);

  const set = useCallback(
    (patch: Partial<ListModelsQuery>, options?: ListNavOptions) => {
      setSearchParams(
        (prev) => {
          const cur = parseSearchParams(prev);
          const next: ListModelsQuery = { ...cur, ...patch };
          const resetPage =
            !("page" in patch) &&
            ("q" in patch ||
              "library" in patch ||
              "folder" in patch ||
              "tags" in patch ||
              "printed" in patch ||
              "printed_by" in patch ||
              "status" in patch ||
              "sort" in patch);
          if (resetPage) {
            next.page = 1;
          }

          return toSearchParams(next);
        },
        { replace: options?.replace, state: options?.state }
      );
    },
    [setSearchParams]
  );

  const clear = useCallback(
    (options?: ListNavOptions) => {
      setSearchParams(new URLSearchParams(), {
        replace: options?.replace,
        state: options?.state,
      });
    },
    [setSearchParams]
  );

  return { query, set, clear };
}
