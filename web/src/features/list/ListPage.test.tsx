import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, useLocation } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import type { ModelSummary } from "../../api/types";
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
  return <div data-testid="location">{loc.search}</div>;
}

function renderList(initialEntry = "/") {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <ApiClientProvider initialBase="">
        <MemoryRouter initialEntries={[initialEntry]}>
          <LocationProbe />
          <ListPage />
        </MemoryRouter>
      </ApiClientProvider>
    </QueryClientProvider>
  );
}

function stubListApis(itemsByStatus: { present: ModelSummary[]; missing: ModelSummary[] }) {
  const fetchMock = vi.fn().mockImplementation((url: string) => {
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
});
