import { useEffect, useLayoutEffect, useRef } from "react";
import { useLocation, useNavigationType } from "react-router-dom";

// Window scroll position per history entry (location.key), for Back/Forward.
export const SCROLL_STORAGE_KEY = "modelshelf.scroll";
const MAX_ENTRIES = 50;
const RESTORE_TIMEOUT_MS = 2000;
const USER_INPUT = ["wheel", "touchstart", "keydown", "pointerdown"] as const;

type Positions = Record<string, number>;

function readPositions(): Positions {
  try {
    const parsed: unknown = JSON.parse(window.sessionStorage.getItem(SCROLL_STORAGE_KEY) ?? "{}");
    if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) return {};
    const positions: Positions = {};
    for (const [key, y] of Object.entries(parsed)) {
      if (typeof y === "number" && Number.isFinite(y)) positions[key] = y;
    }
    return positions;
  } catch {
    return {};
  }
}

// Re-saving a key moves it to the end; only the newest MAX_ENTRIES are kept.
function savePosition(key: string, y: number): void {
  try {
    const positions = readPositions();
    delete positions[key];
    positions[key] = y;
    const keys = Object.keys(positions);
    for (const old of keys.slice(0, Math.max(0, keys.length - MAX_ENTRIES))) {
      delete positions[old];
    }
    window.sessionStorage.setItem(SCROLL_STORAGE_KEY, JSON.stringify(positions));
  } catch {
    // Ignore storage errors.
  }
}

function forgetPosition(key: string): void {
  try {
    const positions = readPositions();
    delete positions[key];
    window.sessionStorage.setItem(SCROLL_STORAGE_KEY, JSON.stringify(positions));
  } catch {
    // Ignore storage errors.
  }
}

// True when this document was reloaded or reached with Back/Forward.
function isReturnToDocument(): boolean {
  try {
    const nav = performance.getEntriesByType("navigation")[0] as
      | PerformanceNavigationTiming
      | undefined;
    return nav?.type === "reload" || nav?.type === "back_forward";
  } catch {
    return false;
  }
}

// Saves the window scroll per history entry and restores it on Back/Forward.
// The page may still be loading when an entry comes back, so the restore waits
// until the page is tall enough, and gives up on user input or after a timeout.
// A new pathname starts at the top; same-path changes leave scroll alone.
export function ScrollKeeper(): null {
  const location = useLocation();
  const navigationType = useNavigationType();
  const keyRef = useRef(location.key);
  const pathRef = useRef<string | null>(null);
  // While a restore is pending, scroll events (e.g. the browser clamping a
  // still-short page) must not overwrite the saved position.
  const restoring = useRef(false);

  useEffect(() => {
    window.history.scrollRestoration = "manual";
  }, []);

  useEffect(() => {
    let frame = 0;
    const onScroll = () => {
      if (frame) return;
      frame = requestAnimationFrame(() => {
        frame = 0;
        if (!restoring.current) savePosition(keyRef.current, window.scrollY);
      });
    };
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => {
      window.removeEventListener("scroll", onScroll);
      cancelAnimationFrame(frame);
    };
  }, []);

  useLayoutEffect(() => {
    keyRef.current = location.key;
    const previousPath = pathRef.current;
    pathRef.current = location.pathname;

    // Every fresh document load gets the key "default" (typed URL, bookmark),
    // so its saved position may belong to another document in this tab.
    if (previousPath === null && location.key === "default" && !isReturnToDocument()) {
      forgetPosition(location.key);
    }

    const target = navigationType === "POP" ? readPositions()[location.key] : undefined;
    if (target === undefined) {
      if (previousPath !== null && previousPath !== location.pathname) window.scrollTo(0, 0);
      else savePosition(location.key, window.scrollY);
      return;
    }

    restoring.current = true;
    let frame = 0;
    const finish = () => {
      restoring.current = false;
      cancelAnimationFrame(frame);
      clearTimeout(timer);
      for (const type of USER_INPUT) window.removeEventListener(type, finish);
    };
    const attempt = () => {
      // scrollY can be fractional (HiDPI) while scrollHeight is whole.
      if (document.documentElement.scrollHeight - window.innerHeight >= Math.floor(target)) {
        window.scrollTo(0, target);
        finish();
      } else {
        frame = requestAnimationFrame(attempt);
      }
    };
    const timer = setTimeout(finish, RESTORE_TIMEOUT_MS);
    for (const type of USER_INPUT) window.addEventListener(type, finish, { passive: true });
    attempt();
    return finish;
  }, [location.key, location.pathname, navigationType]);

  return null;
}
