import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, useLocation, useNavigate } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import type { ModelSummary } from "../../api/types";
import { adminUser, sessionJson, standardUser } from "../../test/session";
import { stubViewport } from "../../test/viewport";
import { saveView } from "./savedView";
import { ListPage } from "./ListPage";

const presentModel: ModelSummary = {
  id: 1,
  name: "Articulated Dragon",
  dir_name: "Articulated Dragon",
  folder: "Creatures",
  library_id: 1,
  library_label: "Prints",
  status: "present",
  tags: ["articulated", "gift"],
  printed_by: [{ user: "Local", printed_at: "2025-11-20T10:00:00Z" }],
  cover_file_id: 10,
  file_count: 5,
  total_size: 2048000,
  has_zip: false,
  created_at: "2026-12-13T10:00:00Z",
};

const missingModel: ModelSummary = {
  ...presentModel,
  id: 2,
  name: "Lost Benchy",
  dir_name: "Lost Benchy",
  status: "missing",
  tags: [],
  printed_by: [],
  cover_file_id: null,
};

function LocationProbe() {
  const loc = useLocation();
  return (
    <>
      <div data-testid="location">{loc.search}</div>
      <div data-testid="location-state">{JSON.stringify(loc.state)}</div>
    </>
  );
}

function BackButton() {
  const navigate = useNavigate();
  return (
    <button type="button" onClick={() => navigate(-1)}>
      Test back
    </button>
  );
}

type Entry = string | { pathname: string; search: string; state?: unknown };

function renderList(initialEntry: Entry = "/") {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const utils = render(
    <QueryClientProvider client={qc}>
      <ApiClientProvider initialBase="">
        <MemoryRouter initialEntries={[initialEntry]}>
          <LocationProbe />
          <BackButton />
          <ListPage />
        </MemoryRouter>
      </ApiClientProvider>
    </QueryClientProvider>
  );
  return { ...utils, qc };
}

function stubListApis(
  itemsByStatus: { present: ModelSummary[]; missing: ModelSummary[] },
  session: () => Promise<Response> = () => Promise.resolve(sessionJson(null))
) {
  const fetchMock = vi.fn().mockImplementation((url: string) => {
    if (url === "/api/session") return session();
    if (url.startsWith("/api/models")) {
      const parsed = new URL(url, "http://localhost");
      const status = parsed.searchParams.get("status") ?? "present";
      const items = status === "missing" ? itemsByStatus.missing : itemsByStatus.present;
      const tags = parsed.searchParams.get("tags");
      const filtered = tags
        ? items.filter((m) => tags.split(",").every((t) => m.tags.includes(t)))
        : items;
      return Promise.resolve(
        new Response(
          JSON.stringify({
            items: filtered,
            total: filtered.length,
            page: Number(parsed.searchParams.get("page") ?? 1),
            per_page: 48,
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        )
      );
    }
    if (url === "/api/folders") {
      return Promise.resolve(
        new Response(
          JSON.stringify({
            folders: [{ library_id: 1, path: "", count: 1, children: [] }],
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        )
      );
    }
    if (url === "/api/libraries") {
      return Promise.resolve(
        new Response(
          JSON.stringify({
            libraries: [
              {
                id: 1,
                path: "/libraries/prints",
                rel_path: "prints",
                label: "Prints",
                state: "active",
                last_status: "ok",
                last_scan_at: null,
                model_count: 1,
                created_at: "2026-12-13T10:00:00Z",
                removed_at: null,
              },
            ],
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        )
      );
    }
    if (url === "/api/tags") {
      return Promise.resolve(
        new Response(
          JSON.stringify({
            tags: [
              { name: "articulated", count: 1 },
              { name: "rare", count: 0 },
            ],
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        )
      );
    }
    if (url === "/api/scan/status") {
      return Promise.resolve(
        new Response(JSON.stringify({ running: false, status: "ok", models_found: 1 }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        })
      );
    }
    if (url === "/api/missing") {
      return Promise.resolve(
        new Response(JSON.stringify({ items: [] }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        })
      );
    }
    return Promise.resolve(new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } }));
  });
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

describe("ListPage", () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("persists grid/table view toggle across remount", async () => {
    stubListApis({ present: [presentModel], missing: [] });
    const first = renderList("/");
    const user = userEvent.setup();

    expect(await screen.findByText("Articulated Dragon")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /Table/i }));
    expect(screen.getByRole("table")).toBeInTheDocument();
    expect(window.localStorage.getItem("modelshelf.view")).toBe("table");

    first.unmount();
    renderList("/");
    expect(await screen.findByRole("table")).toBeInTheDocument();
  });

  it("updates URL and resets page to 1 when changing tag filter, and shows Missing badge only when status=missing", async () => {
    stubListApis({ present: [presentModel], missing: [missingModel] });
    renderList("/?page=3");
    const user = userEvent.setup();

    expect(await screen.findByText("Articulated Dragon")).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: /^Prints/i })).toBeInTheDocument();
    const main = screen.getByRole("main");
    expect(within(main).queryByText("Missing")).not.toBeInTheDocument();
    expect(screen.queryByText("Lost Benchy")).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /^articulated/i }));
    await waitFor(() => {
      const search = screen.getByTestId("location").textContent ?? "";
      expect(search).toContain("tags=articulated");
      expect(search).not.toContain("page=3");
    });

    await user.click(screen.getByRole("button", { name: /^articulated/i }));
    await user.click(screen.getByRole("button", { name: /^Missing/i }));
    expect(await screen.findByText("Lost Benchy")).toBeInTheDocument();
    expect(within(main).getByText("Missing")).toBeInTheDocument();
  });

  it("shows empty filter message with Clear filters button", async () => {
    stubListApis({ present: [presentModel], missing: [] });
    renderList("/?tags=rare");
    const user = userEvent.setup();

    expect(await screen.findByText(/No models match these filters/i)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /Clear filters/i }));
    expect(await screen.findByText("Articulated Dragon")).toBeInTheDocument();
  });

  describe("printed by me and saved views", () => {
    const modelCalls = (fm: ReturnType<typeof vi.fn>) =>
      fm.mock.calls.map((c) => String(c[0])).filter((u) => u.startsWith("/api/models?"));
    const loc = () => screen.getByTestId("location").textContent ?? "";

    it("logged out has no By me row", async () => {
      stubListApis({ present: [presentModel], missing: [] });
      renderList("/?printed=true");
      expect(await screen.findByText("Articulated Dragon")).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: "By me" })).not.toBeInTheDocument();
    });

    it("logged in with Printed shows By me and requests printed_by=me", async () => {
      const fm = stubListApis({ present: [presentModel], missing: [] }, () =>
        Promise.resolve(sessionJson(standardUser))
      );
      renderList("/?printed=true");
      const user = userEvent.setup();
      await user.click(await screen.findByRole("button", { name: "By me" }));
      await waitFor(() => expect(loc()).toContain("printed_by=me"));
      await waitFor(() =>
        expect(modelCalls(fm).some((u) => u.includes("printed_by=me"))).toBe(true)
      );
      // All hides the row and drops the parameter.
      await user.click(screen.getByRole("button", { name: "All" }));
      await waitFor(() => expect(loc()).not.toContain("printed"));
      expect(screen.queryByRole("button", { name: "By me" })).not.toBeInTheDocument();
    });

    it("logged in with no printed filter hides the By me row", async () => {
      stubListApis({ present: [presentModel], missing: [] }, () =>
        Promise.resolve(sessionJson(standardUser))
      );
      renderList("/");
      expect(await screen.findByText("Articulated Dragon")).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: "By me" })).not.toBeInTheDocument();
    });

    it("restores the saved view on an empty URL", async () => {
      saveView(2, { sort: "name", view: "table", tags: ["articulated"] });
      stubListApis({ present: [presentModel], missing: [] }, () =>
        Promise.resolve(sessionJson(standardUser))
      );
      renderList("/");
      await waitFor(() => {
        expect(loc()).toContain("tags=articulated");
        expect(loc()).toContain("sort=name");
      });
      await waitFor(() => expect(screen.getByRole("table")).toBeInTheDocument());
    });

    it("restores after a late session resolve", async () => {
      saveView(2, { tags: ["articulated"] });
      let resolve!: (r: Response) => void;
      stubListApis(
        { present: [presentModel], missing: [] },
        () => new Promise<Response>((r) => (resolve = r))
      );
      renderList("/");
      expect(loc()).toBe("");
      resolve(sessionJson(standardUser));
      await waitFor(() => expect(loc()).toContain("tags=articulated"));
    });

    it("saves cleared filters so the next visit does not restore them", async () => {
      saveView(2, { tags: ["rare"] });
      stubListApis({ present: [presentModel], missing: [] }, () =>
        Promise.resolve(sessionJson(standardUser))
      );
      renderList("/");
      const user = userEvent.setup();
      await user.click(await screen.findByRole("button", { name: "Clear filters" }));
      await waitFor(() => expect(loc()).toBe(""));
      await waitFor(() => {
        const saved = JSON.parse(window.localStorage.getItem("modelshelf.listState.2") ?? "{}");
        expect(saved.tags).toBeUndefined();
      });
    });

    it("does not override a URL with a query", async () => {
      saveView(2, { tags: ["rare"], sort: "name" });
      stubListApis({ present: [presentModel], missing: [] }, () =>
        Promise.resolve(sessionJson(standardUser))
      );
      renderList("/?tags=articulated");
      expect(await screen.findByText("Articulated Dragon")).toBeInTheDocument();
      await new Promise((r) => setTimeout(r, 50));
      expect(loc()).toBe("?tags=articulated");
      expect(window.localStorage.getItem("modelshelf.listState.2")).toContain("rare");
    });

    it("saves a changed filter for the logged-in user", async () => {
      stubListApis({ present: [presentModel], missing: [] }, () =>
        Promise.resolve(sessionJson(standardUser))
      );
      renderList("/?sort=size");
      const user = userEvent.setup();
      await user.click(await screen.findByRole("button", { name: /^articulated/i }));
      await waitFor(() => {
        const saved = JSON.parse(window.localStorage.getItem("modelshelf.listState.2") ?? "{}");
        expect(saved.tags).toEqual(["articulated"]);
        expect(saved.sort).toBe("size");
      });
      await user.click(screen.getByRole("button", { name: /Table/i }));
      await waitFor(() => {
        const saved = JSON.parse(window.localStorage.getItem("modelshelf.listState.2") ?? "{}");
        expect(saved.view).toBe("table");
      });
      expect(window.localStorage.getItem("modelshelf.view")).toBeNull();
    });

    it("does not overwrite the saved view with defaults before restoring", async () => {
      saveView(2, { tags: ["articulated"] });
      stubListApis({ present: [presentModel], missing: [] }, () =>
        Promise.resolve(sessionJson(standardUser))
      );
      renderList("/");
      await waitFor(() => expect(loc()).toContain("tags=articulated"));
      expect(JSON.parse(window.localStorage.getItem("modelshelf.listState.2") ?? "{}").tags).toEqual([
        "articulated",
      ]);
    });

    it("login on an empty URL restores the saved view", async () => {
      saveView(1, { tags: ["articulated"] });
      let current: () => Response = () => sessionJson(null);
      stubListApis({ present: [presentModel], missing: [] }, () => Promise.resolve(current()));
      const { qc } = renderList("/");
      await screen.findByText("Articulated Dragon");
      expect(loc()).toBe("");
      current = () => sessionJson(adminUser);
      await qc.invalidateQueries({ queryKey: ["session"] });
      await waitFor(() => expect(loc()).toContain("tags=articulated"));
    });

    it("login on a filtered URL does not replace it", async () => {
      saveView(1, { tags: ["articulated"] });
      let current: () => Response = () => sessionJson(null);
      stubListApis({ present: [presentModel], missing: [] }, () => Promise.resolve(current()));
      const { qc } = renderList("/?tags=rare");
      await screen.findByText(/No models match/);
      current = () => sessionJson(adminUser);
      await qc.invalidateQueries({ queryKey: ["session"] });
      await new Promise((r) => setTimeout(r, 50));
      expect(loc()).toBe("?tags=rare");
    });

    it("logged-out printed_by=me link drops the parameter once the session resolves", async () => {
      const fm = stubListApis({ present: [presentModel], missing: [] });
      renderList("/?printed=true&printed_by=me&page=2");
      await waitFor(() => expect(loc()).toBe("?printed=true&page=2"));
      expect(await screen.findByText("Articulated Dragon")).toBeInTheDocument();
      expect(modelCalls(fm).every((u) => !u.includes("printed_by"))).toBe(true);
    });

    it("keeps printed_by=me for a logged-in user while the session loads", async () => {
      let resolve!: (r: Response) => void;
      const fm = stubListApis(
        { present: [presentModel], missing: [] },
        () => new Promise<Response>((r) => (resolve = r))
      );
      renderList("/?printed=true&printed_by=me");
      await new Promise((r) => setTimeout(r, 30));
      expect(loc()).toBe("?printed=true&printed_by=me");
      expect(modelCalls(fm)).toHaveLength(0);
      resolve(sessionJson(standardUser));
      await waitFor(() =>
        expect(modelCalls(fm).some((u) => u.includes("printed_by=me"))).toBe(true)
      );
      expect(loc()).toContain("printed_by=me");
    });
  });

  describe("mobile filters", () => {
    const loc = () => screen.getByTestId("location").textContent ?? "";
    const locState = () => screen.getByTestId("location-state").textContent ?? "";
    const summary = () => screen.getByRole("button", { name: /^Filters/ });

    it("desktop keeps the sidebar and has no summary bar", async () => {
      stubListApis({ present: [presentModel], missing: [] });
      renderList("/");
      expect(await screen.findByText("Articulated Dragon")).toBeInTheDocument();
      expect(screen.getByRole("complementary", { name: "Filters" })).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: /^Filters/ })).not.toBeInTheDocument();
    });

    it("mobile shows the summary instead of the sidebar", async () => {
      stubViewport(true);
      stubListApis({ present: [presentModel], missing: [] });
      renderList("/?tags=articulated&printed=false");
      expect(await screen.findByText("Articulated Dragon")).toBeInTheDocument();
      expect(summary()).toHaveAttribute("aria-expanded", "false");
      expect(within(summary()).getByText("articulated")).toBeInTheDocument();
      expect(within(summary()).getByText("Not yet")).toBeInTheDocument();
      expect(screen.queryByRole("complementary")).not.toBeInTheDocument();
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });

    it("open, change, close is one back step", async () => {
      stubViewport(true);
      stubListApis({ present: [presentModel], missing: [] });
      renderList("/?tags=articulated&printed=false");
      const user = userEvent.setup();
      await screen.findByText("Articulated Dragon");

      await user.click(summary());
      const dialog = screen.getByRole("dialog", { name: "Filters" });
      expect(locState()).toBe(JSON.stringify({ filtersOpen: true }));
      await user.click(await within(dialog).findByRole("button", { name: /^rare/ }));
      expect(screen.getByRole("dialog", { name: "Filters" })).toBeInTheDocument();
      expect(loc()).toContain("rare");

      await user.click(within(dialog).getByRole("button", { name: "Close filters" }));
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      expect(locState()).toBe("null");
      expect(loc()).toContain("rare");

      await user.click(screen.getByRole("button", { name: "Test back" }));
      expect(loc()).toBe("?tags=articulated&printed=false");
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });

    it("back while open closes and restores pre-open filters", async () => {
      stubViewport(true);
      stubListApis({ present: [presentModel], missing: [] });
      renderList("/?tags=articulated");
      const user = userEvent.setup();
      await screen.findByText("Articulated Dragon");

      await user.click(summary());
      const dialog = screen.getByRole("dialog", { name: "Filters" });
      await user.click(await within(dialog).findByRole("button", { name: /^rare/ }));
      await user.click(screen.getByRole("button", { name: "Test back" }));
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      expect(loc()).toBe("?tags=articulated");
    });

    it("Show N models closes the panel", async () => {
      stubViewport(true);
      stubListApis({ present: [presentModel], missing: [] });
      renderList("/?tags=articulated");
      const user = userEvent.setup();
      await screen.findByText("Articulated Dragon");

      await user.click(summary());
      await user.click(screen.getByRole("button", { name: "Show 1 model" }));
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      expect(locState()).toBe("null");
    });

    it("Clear all keeps the panel open", async () => {
      stubViewport(true);
      stubListApis({ present: [presentModel], missing: [] });
      renderList("/?tags=articulated");
      const user = userEvent.setup();
      await screen.findByText("Articulated Dragon");

      await user.click(summary());
      await user.click(screen.getByRole("button", { name: "Clear all" }));
      expect(screen.getByRole("dialog", { name: "Filters" })).toBeInTheDocument();
      expect(loc()).toBe("");
      expect(locState()).toBe(JSON.stringify({ filtersOpen: true }));

      await user.click(screen.getByRole("button", { name: "Close filters" }));
      await user.click(screen.getByRole("button", { name: "Test back" }));
      expect(loc()).toBe("?tags=articulated");
    });

    it("opening twice pushes one entry", async () => {
      stubViewport(true);
      stubListApis({ present: [presentModel], missing: [] });
      renderList("/?tags=articulated");
      const user = userEvent.setup();
      await screen.findByText("Articulated Dragon");

      await user.click(summary());
      await user.click(summary());
      await user.click(screen.getByRole("button", { name: "Test back" }));
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      expect(loc()).toBe("?tags=articulated");
      expect(screen.getByText("Articulated Dragon")).toBeInTheDocument();
    });

    it("reload does not reopen the panel", async () => {
      stubViewport(true);
      const showModal = vi.spyOn(HTMLDialogElement.prototype, "showModal");
      stubListApis({ present: [presentModel], missing: [] });
      renderList({ pathname: "/", search: "?tags=articulated", state: { filtersOpen: true } });
      await screen.findByText("Articulated Dragon");
      await waitFor(() => expect(locState()).toBe("null"));
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      expect(loc()).toBe("?tags=articulated");
      expect(showModal).not.toHaveBeenCalled();
    });

    it("Clear all keeps search and sort", async () => {
      stubViewport(true);
      stubListApis({ present: [presentModel], missing: [] });
      renderList("/?q=dragon&tags=articulated&sort=name");
      const user = userEvent.setup();
      await screen.findByText("Articulated Dragon");

      await user.click(summary());
      await user.click(screen.getByRole("button", { name: "Clear all" }));
      expect(loc()).toContain("q=dragon");
      expect(loc()).toContain("sort=name");
      expect(loc()).not.toContain("tags=");
    });

    it("crossing to desktop closes the panel", async () => {
      const vp = stubViewport(true);
      stubListApis({ present: [presentModel], missing: [] });
      renderList("/?tags=articulated");
      const user = userEvent.setup();
      await screen.findByText("Articulated Dragon");

      await user.click(summary());
      expect(screen.getByRole("dialog", { name: "Filters" })).toBeInTheDocument();
      vp.setMobile(false);
      await waitFor(() => expect(locState()).toBe("null"));
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      expect(screen.getByRole("complementary", { name: "Filters" })).toBeInTheDocument();
    });
  });
});
