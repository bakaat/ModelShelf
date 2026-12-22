import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import type { Library } from "../../api/types";
import { LibraryManager } from "./LibraryManager";

const sampleLibraries: Library[] = [
  {
    id: 1,
    path: "/libraries/prints",
    rel_path: "prints",
    label: "Prints",
    state: "active",
    last_status: "ok",
    last_scan_at: "2026-12-13T10:00:00Z",
    model_count: 42,
    created_at: "2026-12-13T09:00:00Z",
    removed_at: null,
  },
  {
    id: 2,
    path: "/libraries/old",
    rel_path: "old",
    label: "Old Prints",
    state: "removed",
    last_status: "ok",
    last_scan_at: null,
    model_count: 5,
    created_at: "2026-12-13T09:00:00Z",
    removed_at: "2026-12-13T11:00:00Z",
  },
];

function renderManager() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <ApiClientProvider initialBase="">
        <LibraryManager mode="settings" />
      </ApiClientProvider>
    </QueryClientProvider>
  );
}

const GB = 1024 ** 3;

/** Answers GETs; each list hands out its next item per call, then repeats the last. */
function stubGets(libraries: Library[][], scanStatus: unknown[] = [{ running: false }]) {
  const next = <T,>(list: T[]): T => (list.length > 1 ? (list.shift() as T) : list[0]);
  vi.stubGlobal(
    "fetch",
    vi.fn().mockImplementation(async (url: string) => {
      const body =
        url === "/api/libraries"
          ? { libraries: next(libraries) }
          : url === "/api/scan/status"
            ? next(scanStatus)
            : {};
      return new Response(JSON.stringify(body), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    })
  );
}

describe("LibraryManager", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("shows each active library's size and the whole collection", async () => {
    const [active, removed] = sampleLibraries;
    stubGets([
      [
        { ...active, total_size: 10 * GB },
        { ...active, id: 3, label: "Minis", model_count: 5, total_size: 2.5 * GB },
        { ...removed, total_size: 100 * GB },
      ],
    ]);
    renderManager();
    expect(await screen.findByText("42 models · 10.0 GB")).toBeInTheDocument();
    expect(screen.getByText("5 models · 2.5 GB")).toBeInTheDocument();
    expect(screen.getByText("Whole collection: 47 models · 12.5 GB")).toBeInTheDocument();
  });

  it("hides sizes when the api does not send them", async () => {
    stubGets([sampleLibraries]);
    renderManager();
    expect(await screen.findByText("42 models")).toBeInTheDocument();
    expect(screen.queryByText(/Whole collection/)).toBeNull();
  });

  it("refreshes sizes when a scan finishes", async () => {
    const [active] = sampleLibraries;
    stubGets(
      [[{ ...active, total_size: GB }], [{ ...active, total_size: 2 * GB }]],
      [
        { id: 1, running: true },
        { id: 1, running: false },
      ]
    );
    renderManager();
    expect(await screen.findByText("42 models · 1.0 GB")).toBeInTheDocument();
    expect(
      await screen.findByText("42 models · 2.0 GB", {}, { timeout: 4000 })
    ).toBeInTheDocument();
  });

  it("handles Remove, Remove and delete data confirmation, and Re-add under Removed", async () => {
    const calls: Array<{ url: string; method: string }> = [];
    const fetchMock = vi.fn().mockImplementation((url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      calls.push({ url, method });

      if (url === "/api/libraries" && method === "GET") {
        return Promise.resolve(
          new Response(JSON.stringify({ libraries: sampleLibraries }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          })
        );
      }
      if (url.startsWith("/api/mounts")) {
        return Promise.resolve(
          new Response(JSON.stringify({ path: "", dirs: [] }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          })
        );
      }
      if (url === "/api/libraries/1/remove" && method === "POST") {
        return Promise.resolve(new Response(null, { status: 204 }));
      }
      if (url === "/api/libraries/1?delete_data=true" && method === "DELETE") {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              error: { code: "bad_request", message: "Confirm" },
              counts: { models: 42, tag_links: 10, prints: 17 },
            }),
            { status: 400, headers: { "Content-Type": "application/json" } }
          )
        );
      }
      if (url === "/api/libraries/1?delete_data=true&confirm=42" && method === "DELETE") {
        return Promise.resolve(new Response(null, { status: 204 }));
      }
      if (url === "/api/libraries" && method === "POST") {
        return Promise.resolve(
          new Response(JSON.stringify({ ...sampleLibraries[1], state: "active" }), {
            status: 201,
            headers: { "Content-Type": "application/json" },
          })
        );
      }
      return Promise.resolve(new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } }));
    });
    vi.stubGlobal("fetch", fetchMock);

    renderManager();
    const user = userEvent.setup();

    expect(await screen.findByText("Prints")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: /Removed/i })).toBeInTheDocument();
    expect(screen.getByText("Old Prints")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /^Remove$/i }));
    await waitFor(() => {
      expect(calls).toContainEqual({ url: "/api/libraries/1/remove", method: "POST" });
    });

    await user.click(screen.getByRole("button", { name: /Remove and delete data/i }));
    expect(
      await screen.findByText(/Delete 42 models, their tag links and 17 printed records\?/i)
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /Confirm delete/i }));
    await waitFor(() => {
      expect(calls).toContainEqual({
        url: "/api/libraries/1?delete_data=true&confirm=42",
        method: "DELETE",
      });
    });

    await user.click(screen.getByRole("button", { name: /Re-add/i }));
    await waitFor(() => {
      expect(calls).toContainEqual({ url: "/api/libraries", method: "POST" });
    });
  });

  it("shows friendly overlap error message on 409", async () => {
    const fetchMock = vi.fn().mockImplementation((url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      if (url === "/api/libraries" && method === "GET") {
        return Promise.resolve(
          new Response(JSON.stringify({ libraries: sampleLibraries }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          })
        );
      }
      if (url.startsWith("/api/mounts")) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              path: "prints/sub",
              dirs: [{ name: "sub", path: "prints/sub", is_library: false }],
            }),
            { status: 200, headers: { "Content-Type": "application/json" } }
          )
        );
      }
      if (url === "/api/libraries" && method === "POST") {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              error: { code: "conflict", message: "overlap" },
              overlaps: { id: 1, label: "Prints", path: "/libraries/prints" },
            }),
            { status: 409, headers: { "Content-Type": "application/json" } }
          )
        );
      }
      return Promise.resolve(new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } }));
    });
    vi.stubGlobal("fetch", fetchMock);

    renderManager();
    const user = userEvent.setup();
    expect(await screen.findByText("Prints")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /Add folder/i }));
    await user.click(await screen.findByRole("button", { name: /Add this folder/i }));
    expect(
      await screen.findByText(/This folder overlaps the library “Prints”\./i)
    ).toBeInTheDocument();
  });
});
