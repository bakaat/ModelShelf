import { useCallback, useMemo } from "react";
import { useSearchParams } from "react-router-dom";
import type { ListModelsQuery } from "../../api/types";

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
    status,
    sort,
    page,
    per_page: 48,
  };
}

export function useListState() {
  const [searchParams, setSearchParams] = useSearchParams();

  const query = useMemo(() => parseSearchParams(searchParams), [searchParams]);

  const set = useCallback(
    (patch: Partial<ListModelsQuery>, options?: { replace?: boolean }) => {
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
              "status" in patch ||
              "sort" in patch);
          if (resetPage) {
            next.page = 1;
          }

          const params = new URLSearchParams();
          if (next.q) params.set("q", next.q);
          if (next.library) params.set("library", String(next.library));
          if (next.folder) params.set("folder", next.folder);
          if (next.tags && next.tags.length > 0) params.set("tags", next.tags.join(","));
          if (next.printed !== undefined) params.set("printed", String(next.printed));
          if (next.status === "missing") params.set("status", "missing");
          if (next.sort && next.sort !== "-added") params.set("sort", next.sort);
          if (next.page && next.page > 1) params.set("page", String(next.page));
          return params;
        },
        { replace: options?.replace }
      );
    },
    [setSearchParams]
  );

  const clear = useCallback(() => {
    setSearchParams(new URLSearchParams());
  }, [setSearchParams]);

  return { query, set, clear };
}
