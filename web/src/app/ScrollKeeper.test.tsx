import { act, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation, useNavigate } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SCROLL_STORAGE_KEY, ScrollKeeper } from "./ScrollKeeper";

let height = 3000;
const scrollTo = vi.fn((_x: number, y: number) => setScrollY(y));

function setScrollY(y: number) {
  Object.defineProperty(window, "scrollY", { value: y, configurable: true, writable: true });
}

function Probe() {
  const navigate = useNavigate();
  const location = useLocation();
  return (
    <>
      <output aria-label="key">{location.key}</output>
      <button type="button" onClick={() => navigate("/models/3")}>
        push model
      </button>
      <button type="button" onClick={() => navigate("/?page=2")}>
        push page
      </button>
      <button type="button" onClick={() => navigate(-1)}>
        back
      </button>
    </>
  );
}

function renderKeeper(entries: string[] = ["/"], index = entries.length - 1) {
  return render(
    <MemoryRouter initialEntries={entries} initialIndex={index}>
      <ScrollKeeper />
      <Routes>
        <Route path="/" element={null} />
        <Route path="/models/:id" element={null} />
      </Routes>
      <Probe />
    </MemoryRouter>
  );
}

const frame = (ms = 16) => act(() => vi.advanceTimersByTime(ms));
const key = () => screen.getByLabelText("key").textContent ?? "";
const stored = (): Record<string, number> =>
  JSON.parse(window.sessionStorage.getItem(SCROLL_STORAGE_KEY) ?? "{}") as Record<string, number>;
const click = (name: string) => act(() => fireEvent.click(screen.getByRole("button", { name })));

function scrollWindow(y: number) {
  setScrollY(y);
  act(() => {
    window.dispatchEvent(new Event("scroll"));
  });
  frame();
}

// List at 1200, open a model, list re-renders short, then back.
function goBackToShortList() {
  scrollWindow(1200);
  click("push model");
  height = 500;
  click("back");
}

describe("ScrollKeeper", () => {
  beforeEach(() => {
    vi.useFakeTimers({
      toFake: ["setTimeout", "clearTimeout", "requestAnimationFrame", "cancelAnimationFrame"],
    });
    height = 3000;
    setScrollY(0);
    scrollTo.mockClear();
    Object.defineProperty(window, "scrollTo", { value: scrollTo, configurable: true, writable: true });
    Object.defineProperty(window, "innerHeight", { value: 800, configurable: true, writable: true });
    Object.defineProperty(document.documentElement, "scrollHeight", {
      configurable: true,
      get: () => height,
    });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("sets manual scroll restoration", () => {
    renderKeeper();
    expect(window.history.scrollRestoration).toBe("manual");
  });

  it("saves scroll position per entry", () => {
    renderKeeper();
    scrollWindow(1200);
    expect(stored()[key()]).toBe(1200);
  });

  it("scrolls to top when pushing a new path", () => {
    renderKeeper();
    scrollWindow(1200);
    click("push model");
    expect(scrollTo).toHaveBeenLastCalledWith(0, 0);
  });

  it("keeps scroll on same-path push", () => {
    renderKeeper();
    scrollWindow(1200);
    click("push page");
    expect(scrollTo).not.toHaveBeenCalled();
    expect(stored()[key()]).toBe(1200);
  });

  it("restores position on back once the page is tall enough", () => {
    renderKeeper();
    goBackToShortList();
    frame();
    frame();
    frame();
    expect(scrollTo).not.toHaveBeenCalledWith(0, 1200);
    height = 3000;
    frame();
    expect(scrollTo).toHaveBeenCalledWith(0, 1200);
  });

  it("restores a fractional position at the bottom of the page", () => {
    // HiDPI: scrollY can be fractional while scrollHeight is a whole number.
    height = 2163;
    Object.defineProperty(window, "innerHeight", { value: 758, configurable: true, writable: true });
    renderKeeper();
    scrollWindow(1405.5);
    click("push model");
    click("back");
    expect(scrollTo).toHaveBeenCalledWith(0, 1405.5);
  });

  it("does not save while a restore is pending", () => {
    renderKeeper();
    goBackToShortList();
    scrollWindow(0);
    expect(stored()[key()]).toBe(1200);
  });

  it("cancels restore on user input", () => {
    renderKeeper();
    goBackToShortList();
    act(() => {
      window.dispatchEvent(new Event("wheel"));
    });
    height = 3000;
    frame(100);
    expect(scrollTo).not.toHaveBeenCalledWith(0, 1200);
  });

  it("gives up after 2000 ms", () => {
    renderKeeper();
    goBackToShortList();
    frame(2100);
    height = 3000;
    frame(100);
    expect(scrollTo).not.toHaveBeenCalledWith(0, 1200);
  });

  it("POP without a saved position to a new path scrolls to top", () => {
    renderKeeper(["/", "/models/3"], 1);
    setScrollY(700);
    scrollTo.mockClear();
    click("back");
    expect(scrollTo).toHaveBeenCalledWith(0, 0);
  });

  describe("first entry of a document", () => {
    function stubNavigationType(type: string) {
      vi.spyOn(performance, "getEntriesByType").mockReturnValue([
        { type } as unknown as PerformanceEntry,
      ]);
    }

    afterEach(() => {
      vi.restoreAllMocks();
    });

    it("does not restore another document's position on a fresh load", () => {
      // Every fresh document load gets the key "default", typed URLs included.
      stubNavigationType("navigate");
      window.sessionStorage.setItem(SCROLL_STORAGE_KEY, JSON.stringify({ default: 1200 }));
      renderKeeper(["/models/3"]);
      frame();
      expect(scrollTo).not.toHaveBeenCalledWith(0, 1200);
      expect(stored().default).toBe(0);
    });

    it("restores on reload of the first entry", () => {
      stubNavigationType("reload");
      window.sessionStorage.setItem(SCROLL_STORAGE_KEY, JSON.stringify({ default: 1200 }));
      renderKeeper(["/"]);
      expect(scrollTo).toHaveBeenCalledWith(0, 1200);
    });
  });

  it("ignores corrupt storage", () => {
    window.sessionStorage.setItem(SCROLL_STORAGE_KEY, "[1,2");
    renderKeeper();
    scrollWindow(300);
    expect(stored()[key()]).toBe(300);
  });

  it("keeps only the newest 50 entries", () => {
    const seed: Record<string, number> = {};
    for (let i = 0; i < 50; i++) seed[`k${i}`] = i;
    window.sessionStorage.setItem(SCROLL_STORAGE_KEY, JSON.stringify(seed));
    renderKeeper();
    scrollWindow(1200);
    const saved = stored();
    expect(Object.keys(saved)).toHaveLength(50);
    expect(saved.k0).toBeUndefined();
    expect(saved[key()]).toBe(1200);
  });
});
