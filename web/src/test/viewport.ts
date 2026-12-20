import { act } from "@testing-library/react";

const MOBILE_QUERY = "(max-width: 760px)";

// Replace window.matchMedia so MOBILE_QUERY matches `mobile`. setMobile fires
// "change" to every listener. setup.ts restores the desktop default after each test.
export function stubViewport(mobile: boolean): { setMobile(next: boolean): void } {
  let matches = mobile;
  const listeners = new Set<(e: MediaQueryListEvent) => void>();
  Object.defineProperty(window, "matchMedia", {
    configurable: true,
    writable: true,
    value: (query: string): MediaQueryList =>
      ({
        get matches() {
          return query === MOBILE_QUERY ? matches : false;
        },
        media: query,
        onchange: null,
        addEventListener: (_type: string, fn: (e: MediaQueryListEvent) => void) => {
          listeners.add(fn);
        },
        removeEventListener: (_type: string, fn: (e: MediaQueryListEvent) => void) => {
          listeners.delete(fn);
        },
        addListener: () => {},
        removeListener: () => {},
        dispatchEvent: () => false,
      }) as unknown as MediaQueryList,
  });
  return {
    setMobile(next: boolean) {
      act(() => {
        matches = next;
        for (const fn of listeners) fn({ matches: next, media: MOBILE_QUERY } as MediaQueryListEvent);
      });
    },
  };
}
