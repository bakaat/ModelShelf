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

type Call = { url: string; method: string; body?: unknown };
type Handler = (url: string, method: string) => Response | Promise<Response> | undefined;

function suggestionItem(id: number, name: string, targetId: number): MissingItem {
  return {
    model: makeModel({ id, name, dir_name: name }),
    missing_since: "2026-12-13T12:00:00Z",
    suggestion: {
      model: makeModel({ id: targetId, name: `${name} new`, dir_name: `${name} new`, status: "present" }),
      score: 1,
      matched: 5,
      total: 5,
    },
  };
}

function orphanItem(id: number, name: string): MissingItem {
  return {
    model: makeModel({ id, name, dir_name: name, tags: [], printed_by: [] }),
    missing_since: "2026-12-13T12:00:00Z",
    suggestion: null,
  };
}

// Stubs fetch with a mutable missing list. handler answers mutations; by
// default a mutation removes its item from the list and returns 204.
function stubServer(initial: MissingItem[], opts: { who?: typeof adminUser; handler?: Handler } = {}) {
  const state = { items: initial };
  const calls: Call[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn().mockImplementation(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const body = init?.body ? JSON.parse(String(init.body)) : undefined;
      if (url === "/api/session") return sessionJson(opts.who ?? adminUser);
      if (url === "/api/missing" && method === "GET") {
        return new Response(JSON.stringify({ items: state.items }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      calls.push({ url, method, body });
      const custom = opts.handler?.(url, method);
      if (custom) return custom;
      const m = url.match(/^\/api\/missing\/(\d+)/);
      if (m && method !== "GET") {
        state.items = state.items.filter((it) => it.model.id !== Number(m[1]));
        return new Response(null, { status: 204 });
      }
      return new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } });
    })
  );
  return { state, calls };
}

const threeItems = () => [
  suggestionItem(10, "Dragon v2", 20),
  suggestionItem(11, "Knight", 21),
  orphanItem(12, "Orc bust"),
];

describe("MissingPage bulk", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("select all ticks every item and shows the bar", async () => {
    stubServer(threeItems());
    renderMissing();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("checkbox", { name: "Select all (3)" }));
    const bar = screen.getByRole("region", { name: "Bulk actions" });
    expect(bar).toHaveTextContent("3 selected");
    expect(screen.getByRole("button", { name: "Accept 2 renames" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Dismiss 2 suggestions" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Remove 3 records" })).toBeEnabled();
  });

  it("select all is indeterminate when some are ticked", async () => {
    stubServer(threeItems());
    renderMissing();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("checkbox", { name: "Select Dragon v2" }));
    const all = screen.getByRole("checkbox", { name: "Select all (3)" }) as HTMLInputElement;
    expect(all.indeterminate).toBe(true);
    expect(all).not.toBeChecked();
    await user.click(all);
    expect(all).toBeChecked();
    expect(screen.getByRole("checkbox", { name: "Select Orc bust" })).toBeChecked();
    await user.click(all);
    expect(screen.queryByRole("region", { name: "Bulk actions" })).not.toBeInTheDocument();
    expect(screen.getByRole("checkbox", { name: "Select Dragon v2" })).not.toBeChecked();
  });

  it("singular copy for one item", async () => {
    stubServer(threeItems());
    renderMissing();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("checkbox", { name: "Select Knight" }));
    expect(screen.getByRole("region", { name: "Bulk actions" })).toHaveTextContent("1 selected");
    expect(screen.getByRole("button", { name: "Accept 1 rename" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Dismiss 1 suggestion" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Remove 1 record" })).toBeInTheDocument();
  });

  it("disables suggestion actions when no ticked item has a suggestion", async () => {
    stubServer(threeItems());
    renderMissing();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("checkbox", { name: "Select Orc bust" }));
    expect(screen.getByRole("button", { name: "Accept 0 renames" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Dismiss 0 suggestions" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Remove 1 record" })).toBeEnabled();
  });

  it("Clear unticks everything", async () => {
    stubServer(threeItems());
    renderMissing();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("checkbox", { name: "Select Dragon v2" }));
    await user.click(screen.getByRole("checkbox", { name: "Select Orc bust" }));
    await user.click(screen.getByRole("button", { name: "Clear" }));
    expect(screen.queryByRole("region", { name: "Bulk actions" })).not.toBeInTheDocument();
    expect(screen.getByRole("checkbox", { name: "Select Dragon v2" })).not.toBeChecked();
    expect(screen.getByRole("checkbox", { name: "Select Orc bust" })).not.toBeChecked();
  });

  it("standard user sees no selection controls", async () => {
    stubServer(threeItems(), { who: standardUser });
    renderMissing();
    expect(await screen.findByText("Dragon v2")).toBeInTheDocument();
    expect(screen.queryAllByRole("checkbox")).toHaveLength(0);
    expect(screen.queryByText(/Select all/)).not.toBeInTheDocument();
  });

  it("accepts renames only for ticked items with a suggestion", async () => {
    const { calls } = stubServer(threeItems());
    renderMissing();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("checkbox", { name: "Select all (3)" }));
    await user.click(screen.getByRole("button", { name: "Accept 2 renames" }));
    await waitFor(() => expect(screen.queryByText("Knight")).not.toBeInTheDocument());
    expect(calls).toEqual([
      { url: "/api/missing/10/migrate", method: "POST", body: { target_model_id: 20 } },
      { url: "/api/missing/11/migrate", method: "POST", body: { target_model_id: 21 } },
    ]);
    expect(screen.queryByText("Dragon v2")).not.toBeInTheDocument();
    expect(screen.getByRole("region", { name: "Bulk actions" })).toHaveTextContent("1 selected");
  });

  it("dismisses suggestions for ticked items", async () => {
    const server = stubServer(threeItems(), {
      handler: (url) => {
        const m = url.match(/^\/api\/missing\/(\d+)\/dismiss$/);
        if (!m) return undefined;
        server.state.items = server.state.items.map((it) =>
          it.model.id === Number(m[1]) ? { ...it, suggestion: null } : it
        );
        return new Response(null, { status: 204 });
      },
    });
    renderMissing();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("checkbox", { name: "Select Dragon v2" }));
    await user.click(screen.getByRole("checkbox", { name: "Select Knight" }));
    await user.click(screen.getByRole("button", { name: "Dismiss 2 suggestions" }));
    await waitFor(() =>
      expect(screen.queryByRole("region", { name: "Bulk actions" })).not.toBeInTheDocument()
    );
    expect(server.calls).toEqual([
      { url: "/api/missing/10/dismiss", method: "POST", body: { candidate_model_id: 20 } },
      { url: "/api/missing/11/dismiss", method: "POST", body: { candidate_model_id: 21 } },
    ]);
    await waitFor(() => expect(screen.queryByText(/5 of 5 files match/)).not.toBeInTheDocument());
    expect(screen.getByText("Dragon v2")).toBeInTheDocument();
    expect(screen.getByText("Knight")).toBeInTheDocument();
    expect(screen.getByRole("checkbox", { name: "Select Dragon v2" })).not.toBeChecked();
  });

  it("removes ticked records after confirm", async () => {
    const { calls } = stubServer(threeItems());
    renderMissing();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("checkbox", { name: "Select Dragon v2" }));
    await user.click(screen.getByRole("checkbox", { name: "Select Orc bust" }));
    await user.click(screen.getByRole("button", { name: "Remove 2 records" }));
    expect(
      screen.getByText("Remove 2 records? Their tags and print history are deleted.")
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(calls).toEqual([]);
    await user.click(screen.getByRole("button", { name: "Remove 2 records" }));
    await user.click(screen.getByRole("button", { name: "Yes, remove" }));
    await waitFor(() =>
      expect(screen.queryByRole("region", { name: "Bulk actions" })).not.toBeInTheDocument()
    );
    expect(calls).toEqual([
      { url: "/api/missing/10", method: "DELETE", body: undefined },
      { url: "/api/missing/12", method: "DELETE", body: undefined },
    ]);
    await waitFor(() => expect(screen.queryByText("Orc bust")).not.toBeInTheDocument());
    expect(screen.getByText("Knight")).toBeInTheDocument();
  });

  it("keeps failed items ticked and reports the count", async () => {
    stubServer(threeItems(), {
      handler: (url) =>
        url === "/api/missing/11/migrate"
          ? new Response(
              JSON.stringify({ error: { code: "conflict", message: "Model is not missing" } }),
              { status: 409, headers: { "Content-Type": "application/json" } }
            )
          : undefined,
    });
    renderMissing();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("checkbox", { name: "Select Dragon v2" }));
    await user.click(screen.getByRole("checkbox", { name: "Select Knight" }));
    await user.click(screen.getByRole("button", { name: "Accept 2 renames" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("1 of 2 failed: Model is not missing");
    await waitFor(() => expect(screen.queryByText("Dragon v2")).not.toBeInTheDocument());
    expect(screen.getByRole("region", { name: "Bulk actions" })).toHaveTextContent("1 selected");
    expect(screen.getByRole("checkbox", { name: "Select Knight" })).toBeChecked();
  });

  it("counts follow the refreshed list after a run", async () => {
    stubServer(threeItems());
    renderMissing();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("checkbox", { name: "Select all (3)" }));
    await user.click(screen.getByRole("button", { name: "Accept 2 renames" }));
    const all = await screen.findByRole("checkbox", { name: "Select all (1)" });
    expect(all).toBeChecked();
    expect(screen.getByRole("region", { name: "Bulk actions" })).toHaveTextContent("1 selected");
  });

  it("disables controls while running", async () => {
    let release: () => void = () => {};
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    stubServer(threeItems(), {
      handler: (url) =>
        url === "/api/missing/10/migrate"
          ? gate.then(() => new Response(null, { status: 204 }))
          : undefined,
    });
    renderMissing();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("checkbox", { name: "Select Dragon v2" }));
    await user.click(screen.getByRole("checkbox", { name: "Select Knight" }));
    await user.click(screen.getByRole("button", { name: "Accept 2 renames" }));
    expect(await screen.findByText("Working… 0 of 2")).toBeInTheDocument();
    for (const b of screen.getAllByRole("button", { name: /Yes, it was renamed/ })) {
      expect(b).toBeDisabled();
    }
    for (const c of screen.getAllByRole("checkbox")) {
      expect(c).toBeDisabled();
    }
    release();
    await waitFor(() => expect(screen.queryByText(/Working…/)).not.toBeInTheDocument());
    await waitFor(() =>
      expect(screen.getByRole("checkbox", { name: "Select all (2)" })).toBeEnabled()
    );
  });

  it("bulk and per-card remove confirms are exclusive", async () => {
    stubServer(threeItems());
    renderMissing();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("checkbox", { name: "Select Orc bust" }));
    await user.click(screen.getByRole("button", { name: "Remove record" }));
    expect(screen.getByRole("button", { name: "Confirm remove" })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Remove 1 record" }));
    expect(screen.queryByRole("button", { name: "Confirm remove" })).not.toBeInTheDocument();
    expect(
      screen.getByText("Remove 1 record? Its tags and print history are deleted.")
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Remove record" }));
    expect(screen.queryByText(/Its tags and print history/)).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Confirm remove" })).toBeInTheDocument();
  });

  it("does not reopen a bulk remove confirm after the selection empties", async () => {
    stubServer(threeItems());
    renderMissing();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("checkbox", { name: "Select Orc bust" }));
    await user.click(screen.getByRole("button", { name: "Remove 1 record" }));
    expect(screen.getByRole("button", { name: "Yes, remove" })).toBeInTheDocument();
    await user.click(screen.getByRole("checkbox", { name: "Select Orc bust" }));
    await user.click(screen.getByRole("checkbox", { name: "Select Orc bust" }));
    expect(screen.queryByRole("button", { name: "Yes, remove" })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Remove 1 record" })).toBeInTheDocument();
  });

  it("drops ticked ids that leave the list", async () => {
    const orc = orphanItem(12, "Orc bust");
    const server = stubServer(threeItems());
    renderMissing();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("checkbox", { name: "Select Orc bust" }));
    // Handled elsewhere: 12 leaves the list on the next refetch.
    server.state.items = server.state.items.filter((it) => it.model.id !== 12);
    await user.click(screen.getAllByRole("button", { name: /Yes, it was renamed/ })[0]);
    await waitFor(() => expect(screen.queryByText("Orc bust")).not.toBeInTheDocument());
    // It goes missing again: it must come back unticked.
    server.state.items = [...server.state.items, orc];
    await user.click(screen.getByRole("button", { name: /Yes, it was renamed/ }));
    expect(await screen.findByRole("checkbox", { name: "Select Orc bust" })).not.toBeChecked();
    expect(screen.queryByRole("region", { name: "Bulk actions" })).not.toBeInTheDocument();
  });
});
