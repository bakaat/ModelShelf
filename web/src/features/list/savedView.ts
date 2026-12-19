export interface SavedView {
  sort?: string;
  view?: "grid" | "table";
  library?: number;
  folder?: string;
  tags?: string[];
  printed?: boolean;
  printed_by?: "me";
}

const keyFor = (userId: number) => `modelshelf.listState.${userId}`;

export function loadView(userId: number): SavedView | null {
  try {
    const raw = window.localStorage.getItem(keyFor(userId));
    if (!raw) return null;
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) return null;
    const v = parsed as SavedView;
    if (v.tags !== undefined && !(Array.isArray(v.tags) && v.tags.every((t) => typeof t === "string"))) {
      delete v.tags;
    }
    return v;
  } catch {
    return null;
  }
}

export function saveView(userId: number, v: SavedView): void {
  try {
    window.localStorage.setItem(keyFor(userId), JSON.stringify(v));
  } catch {
    // Ignore storage errors.
  }
}
