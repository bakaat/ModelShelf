declare global {
  interface Window {
    __CONFIG__?: {
      apiUrl?: string;
    };
  }
}

export const SERVER_KEY = "modelshelf.apiBase";

export function normalizeApiBase(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) {
    throw new Error("Server address is required");
  }
  let parsed: URL;
  try {
    parsed = new URL(trimmed);
  } catch {
    throw new Error("Enter a valid http:// or https:// URL");
  }
  if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
    throw new Error("Server address must start with http:// or https://");
  }
  if (parsed.username || parsed.password) {
    throw new Error("Server address must not include credentials");
  }
  if (parsed.search || parsed.hash) {
    throw new Error("Server address must not include a query string or fragment");
  }
  return trimmed.replace(/\/+$/, "");
}

export function resolveApiBase(win: Window): string | null {
  const configured = win.__CONFIG__?.apiUrl?.trim();
  if (configured) {
    try {
      return normalizeApiBase(configured);
    } catch {
      return null;
    }
  }
  try {
    const stored = win.localStorage.getItem(SERVER_KEY)?.trim();
    if (stored) {
      try {
        return normalizeApiBase(stored);
      } catch {
        return null;
      }
    }
  } catch {
    // localStorage unavailable (e.g. private browsing restrictions)
  }
  return "";
}

export function saveApiBase(url: string): string {
  const normalized = normalizeApiBase(url);
  try {
    window.localStorage.setItem(SERVER_KEY, normalized);
  } catch {
    // Keep in-memory state even if storage is blocked.
  }
  return normalized;
}

export function clearApiBase(): void {
  try {
    window.localStorage.removeItem(SERVER_KEY);
  } catch {
    // Ignore storage errors.
  }
}
