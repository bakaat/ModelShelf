import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import type { MissingItem, ModelSummary } from "../../api/types";
import { adminUser, sessionJson, standardUser } from "../../test/session";
import { MissingPage } from "./MissingPage";

function makeModel(overrides: Partial<ModelSummary> = {}): ModelSummary {
  return {
    id: 1,
    name: "Dragon v2",
    dir_name: "Dragon v2",
    folder: "Creatures",
    library_id: 1,
    library_label: "Prints",
    status: "missing",
    tags: ["gift"],
    printed_by: [{ user: "Local", printed_at: "2025-11-20T00:00:00Z" }],
    cover_file_id: null,
    file_count: 5,
    total_size: 102400,
    has_zip: false,
    created_at: "2026-12-13T10:00:00Z",
    ...overrides,
  };
}

function renderMissing() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <ApiClientProvider initialBase="">
        <MemoryRouter>
          <MissingPage />
        </MemoryRouter>
      </ApiClientProvider>
    </QueryClientProvider>
  );
}

describe("MissingPage", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("migrates a suggested rename, dismisses a suggestion, and supports manual pick + confirm delete for unmatched items", async () => {
    let items: MissingItem[] = [
      {
        model: makeModel({ id: 10, name: "Dragon v2", dir_name: "Dragon v2" }),
        missing_since: "2026-12-13T12:00:00Z",
        suggestion: {
          model: makeModel({
            id: 20,
            name: "Articulated Dragon",
            dir_name: "Articulated Dragon",
            status: "present",
          }),
          score: 1,
          matched: 5,
          total: 5,
        },
      },
      {
        model: makeModel({ id: 11, name: "Old Benchy", dir_name: "Old Benchy", tags: [], printed_by: [] }),
        missing_since: "2026-12-13T12:00:00Z",
        suggestion: null,
      },
    ];

    const calls: Array<{ url: string; method: string; body?: unknown }> = [];
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation(async (url: string, init?: RequestInit) => {
        const method = init?.method ?? "GET";
        const body = init?.body ? JSON.parse(String(init.body)) : undefined;
        calls.push({ url, method, body });

        if (url === "/api/session") return sessionJson(adminUser);
        if (url === "/api/missing" && method === "GET") {
          return new Response(JSON.stringify({ items }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          });
        }
        if (url === "/api/missing/10/migrate" && method === "POST") {
          items = items.filter((it) => it.model.id !== 10);
          return new Response(null, { status: 204 });
        }
        if (url === "/api/missing/11/migrate" && method === "POST") {
          items = items.filter((it) => it.model.id !== 11);
          return new Response(null, { status: 204 });
        }
        if (url === "/api/missing/11" && method === "DELETE") {
          items = items.filter((it) => it.model.id !== 11);
          return new Response(null, { status: 204 });
        }
        if (url.startsWith("/api/models") && method === "GET") {
          return new Response(
            JSON.stringify({
              items: [
                makeModel({ id: 30, name: "New Benchy", dir_name: "New Benchy", status: "present" }),
              ],
              total: 1,
              page: 1,
              per_page: 20,
            }),
            { status: 200, headers: { "Content-Type": "application/json" } }
          );
        }
        return new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } });
      })
    );

    renderMissing();
    const user = userEvent.setup();

    expect(await screen.findByText("Dragon v2")).toBeInTheDocument();
    expect(screen.getByText("Articulated Dragon")).toBeInTheDocument();
    expect(screen.getByText(/5 of 5 files match/i)).toBeInTheDocument();

    // Accept suggestion
    await user.click(screen.getByRole("button", { name: /Yes, it was renamed/i }));
    await waitFor(() => {
      expect(screen.queryByText("Dragon v2")).not.toBeInTheDocument();
    });
    expect(calls).toContainEqual({
      url: "/api/missing/10/migrate",
      method: "POST",
      body: { target_model_id: 20 },
    });

    // Unmatched item offers Pick a model, Keep as missing, Remove record
    expect(screen.getByText("Old Benchy")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Keep as missing/i })).toBeInTheDocument();

    // Open manual target picker dialog and test Escape dismissal
    await user.click(screen.getByRole("button", { name: /Pick a model to migrate to/i }));
    expect(await screen.findByText("New Benchy")).toBeInTheDocument();
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();

    // Cancel delete confirmation does not delete
    await user.click(screen.getByRole("button", { name: /Remove record/i }));
    await user.click(await screen.findByRole("button", { name: /^Cancel$/i }));
    expect(calls.filter((c) => c.method === "DELETE")).toHaveLength(0);

    // In-page confirm delete removes item and shows empty state
    await user.click(screen.getByRole("button", { name: /Remove record/i }));
    await user.click(await screen.findByRole("button", { name: /Confirm remove/i }));
    await waitFor(() => {
      expect(screen.getByText(/No missing models\./i)).toBeInTheDocument();
    });
    expect(calls).toContainEqual({
      url: "/api/missing/11",
      method: "DELETE",
      body: undefined,
    });
  });

  it("completes manual migration end-to-end and surfaces errors inside MigrateDialog", async () => {
    let items: MissingItem[] = [
      {
        model: makeModel({ id: 12, name: "Orphan Cube", dir_name: "Orphan Cube" }),
        missing_since: "2026-12-13T12:00:00Z",
        suggestion: null,
      },
    ];
    let failOnce = true;
    const calls: Array<{ url: string; method: string; body?: unknown }> = [];
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation(async (url: string, init?: RequestInit) => {
        const method = init?.method ?? "GET";
        const body = init?.body ? JSON.parse(String(init.body)) : undefined;
        calls.push({ url, method, body });
        if (url === "/api/session") return sessionJson(adminUser);
        if (url === "/api/missing" && method === "GET") {
          return new Response(JSON.stringify({ items }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          });
        }
        if (url.startsWith("/api/models") && method === "GET") {
          return new Response(
            JSON.stringify({
              items: [makeModel({ id: 40, name: "Renamed Cube", dir_name: "Renamed Cube", status: "present" })],
              total: 1,
              page: 1,
              per_page: 20,
            }),
            { status: 200, headers: { "Content-Type": "application/json" } }
          );
        }
        if (url === "/api/missing/12/migrate" && method === "POST") {
          if (failOnce) {
            failOnce = false;
            return new Response(
              JSON.stringify({ error: { code: "conflict", message: "Target unavailable" } }),
              { status: 409, headers: { "Content-Type": "application/json" } }
            );
          }
          items = [];
          return new Response(null, { status: 204 });
        }
        return new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } });
      })
    );

    renderMissing();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: /Pick a model to migrate to/i }));
    expect(await screen.findByText("Renamed Cube")).toBeInTheDocument();

    // First click surfaces error inside the open dialog
    await user.click(screen.getByRole("button", { name: /Migrate here/i }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Target unavailable");
    expect(screen.getByRole("dialog")).toBeInTheDocument();

    // Retry succeeds, closes dialog and removes missing item
    await user.click(screen.getByRole("button", { name: /Migrate here/i }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      expect(screen.getByText(/No missing models\./i)).toBeInTheDocument();
    });
    expect(calls).toContainEqual({
      url: "/api/missing/12/migrate",
      method: "POST",
      body: { target_model_id: 40 },
    });
  });

  it("dismisses a suggestion when 'Not the same model' is clicked", async () => {
    let items: MissingItem[] = [
      {
        model: makeModel({ id: 10, name: "Dragon v2" }),
        missing_since: "2026-12-13T12:00:00Z",
        suggestion: {
          model: makeModel({ id: 20, name: "Wyvern", status: "present" }),
          score: 0.75,
          matched: 3,
          total: 4,
        },
      },
    ];
    const calls: Array<{ url: string; method: string; body?: unknown }> = [];
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation(async (url: string, init?: RequestInit) => {
        const method = init?.method ?? "GET";
        const body = init?.body ? JSON.parse(String(init.body)) : undefined;
        calls.push({ url, method, body });
        if (url === "/api/session") return sessionJson(adminUser);
        if (url === "/api/missing" && method === "GET") {
          return new Response(JSON.stringify({ items }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          });
        }
        if (url === "/api/missing/10/dismiss" && method === "POST") {
          items = [{ ...items[0], suggestion: null }];
          return new Response(null, { status: 204 });
        }
        return new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } });
      })
    );

    renderMissing();
    const user = userEvent.setup();
    expect(await screen.findByText(/3 of 4 files match/i)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /Not the same model/i }));
    await waitFor(() => {
      expect(screen.queryByText(/3 of 4 files match/i)).not.toBeInTheDocument();
    });
    expect(calls).toContainEqual({
      url: "/api/missing/10/dismiss",
      method: "POST",
      body: { candidate_model_id: 20 },
    });
  });

  it.each([
    ["anonymous", null],
    ["standard", standardUser],
  ])("lists missing models read-only for a %s user", async (_label, who) => {
    const items: MissingItem[] = [
      {
        model: makeModel({ id: 10, name: "Dragon v2" }),
        missing_since: "2026-12-13T12:00:00Z",
        suggestion: {
          model: makeModel({ id: 20, name: "Wyvern", status: "present" }),
          score: 0.75,
          matched: 3,
          total: 4,
        },
      },
      {
        model: makeModel({ id: 11, name: "Old Benchy" }),
        missing_since: "2026-12-13T12:00:00Z",
        suggestion: null,
      },
    ];
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation(async (url: string) => {
        if (url === "/api/session") return sessionJson(who);
        if (url === "/api/missing") {
          return new Response(JSON.stringify({ items }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          });
        }
        return new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } });
      })
    );

    renderMissing();
    expect(await screen.findByText("Dragon v2")).toBeInTheDocument();
    expect(screen.getByText("Old Benchy")).toBeInTheDocument();
    expect(screen.getByText(/3 of 4 files match/i)).toBeInTheDocument();
    for (const name of [
      /Yes, it was renamed/i,
      /Not the same model/i,
      /Pick a model to migrate to/i,
      /Keep as missing/i,
      /Remove record/i,
    ]) {
      expect(screen.queryByRole("button", { name })).not.toBeInTheDocument();
    }
  });
});
