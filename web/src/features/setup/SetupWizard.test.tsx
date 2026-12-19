import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import { SetupWizard } from "./SetupWizard";

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });

const settingsBody = {
  values: {
    scan_interval: "1h",
    scan_on_start: true,
    scan_workers: 2,
    preview_max_mb: 150,
    model_subdir_names: ["stl"],
    model_subdir_contains: [],
    cors_origins: [],
    allow_signup: false,
  },
  locked: { scan_workers: true },
  database: { host: "postgres", name: "modelshelf" },
  mount_base: "/libraries",
};

const existingLib = {
  id: 1,
  path: "/libraries/old",
  rel_path: "old",
  label: "Old stuff",
  state: "active",
  last_status: "ok",
  last_scan_at: null,
  model_count: 4,
  created_at: "2026-01-01T00:00:00Z",
  removed_at: null,
};

function renderWizard(opts: { upgrade?: boolean } = {}) {
  const state: { posted: unknown; invalidated: string[] } = {
    posted: null,
    invalidated: [],
  };
  vi.stubGlobal(
    "fetch",
    vi.fn().mockImplementation(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      if (url === "/api/health") {
        return json({
          status: "ok",
          db: true,
          setup_completed: false,
          preview_max_mb: 150,
          version: "0.4.0",
          upgrade: opts.upgrade ?? false,
        });
      }
      if (url === "/api/settings" && method === "GET") return json(settingsBody);
      if (url === "/api/libraries") return json({ libraries: opts.upgrade ? [existingLib] : [] });
      if (url === "/api/mounts") {
        return json({
          path: "",
          dirs: [
            { name: "old", path: "old", is_library: opts.upgrade ?? false },
            { name: "prints", path: "prints", is_library: false },
          ],
        });
      }
      if (url === "/api/mounts?path=prints") return json({ path: "prints", dirs: [] });
      if (url === "/api/setup" && method === "POST") {
        state.posted = JSON.parse(String(init?.body ?? "{}"));
        return json({ completed: true }, 201);
      }
      return json({});
    })
  );
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const spy = vi.spyOn(qc, "invalidateQueries");
  render(
    <QueryClientProvider client={qc}>
      <ApiClientProvider initialBase="">
        <MemoryRouter initialEntries={["/setup"]}>
          <Routes>
            <Route path="/setup" element={<SetupWizard />} />
            <Route path="/" element={<div>Home Catalogue</div>} />
          </Routes>
        </MemoryRouter>
      </ApiClientProvider>
    </QueryClientProvider>
  );
  return { state, spy };
}

async function fillOwner(user: ReturnType<typeof userEvent.setup>) {
  await user.type(screen.getByLabelText("Username"), "boss");
  await user.type(screen.getByLabelText("Name (optional)"), "The Boss");
  await user.type(screen.getByLabelText("PIN"), "1234");
  await user.type(screen.getByLabelText("Repeat PIN"), "1234");
}

describe("SetupWizard", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("shows the logotype and walks Check -> Owner -> Libraries -> Scanning -> Access", async () => {
    const { state, spy } = renderWizard();
    const user = userEvent.setup();

    const logo = await screen.findByAltText("Model Shelf");
    expect(logo).toHaveAttribute("src", "/logo-horizontal-light.svg");
    expect(logo).toHaveAttribute("width", "320");
    expect(logo.closest("picture")!.querySelector("source")).toHaveAttribute(
      "srcset",
      "/logo-horizontal-dark.svg"
    );
    expect(screen.getByRole("heading", { level: 1, name: "Setup" })).toBeInTheDocument();
    for (const s of ["Check", "Owner", "Libraries", "Scanning", "Access"]) {
      expect(screen.getByText(s)).toBeInTheDocument();
    }

    await user.click(screen.getByRole("button", { name: /^Next$/i }));

    // Owner step: cannot advance until valid.
    const next = screen.getByRole("button", { name: /^Next$/i });
    expect(next).toBeDisabled();
    await user.type(screen.getByLabelText("Username"), "bad name");
    expect(screen.getByText("Username must be 1–32 letters or digits")).toBeInTheDocument();
    await user.clear(screen.getByLabelText("Username"));
    await user.type(screen.getByLabelText("PIN"), "12");
    expect(screen.getByText("PIN must be exactly 4 digits")).toBeInTheDocument();
    await user.clear(screen.getByLabelText("PIN"));
    await fillOwner(user);
    await user.clear(screen.getByLabelText("Repeat PIN"));
    await user.type(screen.getByLabelText("Repeat PIN"), "1235");
    expect(screen.getByText("PINs do not match")).toBeInTheDocument();
    expect(next).toBeDisabled();
    await user.clear(screen.getByLabelText("Repeat PIN"));
    await user.type(screen.getByLabelText("Repeat PIN"), "1234");
    expect(next).not.toBeDisabled();
    await user.click(next);

    // Libraries: needs one.
    expect(screen.getByRole("button", { name: /^Next$/i })).toBeDisabled();
    await user.click(await screen.findByRole("button", { name: "prints" }));
    await user.click(await screen.findByRole("button", { name: /Add this folder/i }));
    await user.click(screen.getByRole("button", { name: /^Next$/i }));

    expect(screen.getByLabelText(/Scan interval/i)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /^Next$/i }));
    await user.click(screen.getByRole("button", { name: /Finish/i }));

    await waitFor(() => expect(screen.getByText("Home Catalogue")).toBeInTheDocument());
    expect(state.posted).toMatchObject({
      owner: { username: "boss", name: "The Boss", pin: "1234" },
      libraries: [{ path: "prints", label: "prints" }],
    });
    expect((state.posted as { settings: Record<string, unknown> }).settings).not.toHaveProperty(
      "scan_workers"
    );
    const keys = spy.mock.calls.map((c) => JSON.stringify(c[0]?.queryKey));
    expect(keys).toContain(JSON.stringify(["session"]));
    expect(keys.some((k) => k.startsWith('["health"'))).toBe(true);
  });

  it("upgrade mode lists existing libraries without Remove and skips Scanning when none added", async () => {
    const { state } = renderWizard({ upgrade: true });
    const user = userEvent.setup();
    await screen.findByAltText("Model Shelf");
    await user.click(screen.getByRole("button", { name: /^Next$/i }));
    await fillOwner(user);
    await user.click(screen.getByRole("button", { name: /^Next$/i }));

    expect(await screen.findByText("Old stuff")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Remove" })).not.toBeInTheDocument();
    // No new library needed in upgrade mode.
    expect(screen.queryByText("Scanning", { selector: "li" })).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /^Next$/i }));
    expect(screen.getByText(/Allowed CORS origins/i)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /Finish/i }));

    await waitFor(() => expect(screen.getByText("Home Catalogue")).toBeInTheDocument());
    expect(state.posted).toMatchObject({
      owner: { username: "boss", pin: "1234" },
      libraries: [],
    });
  });

  it("upgrade mode runs Scanning when a library was added", async () => {
    renderWizard({ upgrade: true });
    const user = userEvent.setup();
    await screen.findByAltText("Model Shelf");
    await user.click(screen.getByRole("button", { name: /^Next$/i }));
    await fillOwner(user);
    await user.click(screen.getByRole("button", { name: /^Next$/i }));
    await user.click(await screen.findByRole("button", { name: "prints" }));
    await user.click(await screen.findByRole("button", { name: /Add this folder/i }));
    expect(screen.getByText("Scanning", { selector: "li" })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /^Next$/i }));
    expect(screen.getByLabelText(/Scan interval/i)).toBeInTheDocument();
  });
});
