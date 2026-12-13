import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import { SetupWizard } from "./SetupWizard";

describe("SetupWizard", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("walks Check -> Libraries -> Scanning -> Access, enforces >=1 library, posts setup and navigates to /", async () => {
    let postedSetup: unknown = null;
    const fetchMock = vi.fn().mockImplementation(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      if (url === "/api/settings" && method === "GET") {
        return new Response(
          JSON.stringify({
            values: {
              scan_interval: "1h",
              scan_on_start: true,
              scan_workers: 2,
              preview_max_mb: 150,
              model_subdir_names: ["stl"],
              cors_origins: [],
            },
            locked: { scan_workers: true },
            database: { host: "postgres", name: "modelshelf" },
            mount_base: "/libraries",
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        );
      }
      if (url === "/api/mounts" && method === "GET") {
        return new Response(
          JSON.stringify({
            path: "",
            dirs: [{ name: "prints", path: "prints", is_library: false }],
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        );
      }
      if (url === "/api/mounts?path=prints" && method === "GET") {
        return new Response(
          JSON.stringify({ path: "prints", dirs: [] }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        );
      }
      if (url === "/api/setup" && method === "POST") {
        postedSetup = JSON.parse(String(init?.body ?? "{}"));
        return new Response(JSON.stringify({ completed: true }), {
          status: 201,
          headers: { "Content-Type": "application/json" },
        });
      }
      return new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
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

    const user = userEvent.setup();
    expect(await screen.findByText("Check")).toBeInTheDocument();
    expect(screen.getByText("Libraries")).toBeInTheDocument();
    expect(screen.getByText("Scanning")).toBeInTheDocument();
    expect(screen.getByText("Access")).toBeInTheDocument();

    // Step 1 -> Step 2
    await user.click(screen.getByRole("button", { name: /^Next$/i }));

    // Next on Libraries disabled until one folder is picked
    expect(screen.getByRole("button", { name: /^Next$/i })).toBeDisabled();
    await user.click(await screen.findByRole("button", { name: "prints" }));
    await user.click(await screen.findByRole("button", { name: /Add this folder/i }));

    expect(screen.getByRole("button", { name: /^Next$/i })).not.toBeDisabled();
    await user.click(screen.getByRole("button", { name: /^Next$/i }));

    // Step 3 (Scanning) -> Step 4 (Access)
    expect(screen.getByLabelText(/Scan interval/i)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /^Next$/i }));

    // Step 4 -> Finish
    await user.click(screen.getByRole("button", { name: /Finish/i }));

    await waitFor(() => {
      expect(screen.getByText("Home Catalogue")).toBeInTheDocument();
    });
    expect(postedSetup).toMatchObject({
      libraries: [{ path: "prints", label: "prints" }],
    });
    // Env-locked key must not be sent in settings payload.
    expect((postedSetup as { settings: Record<string, unknown> }).settings).not.toHaveProperty(
      "scan_workers"
    );
  });
});
