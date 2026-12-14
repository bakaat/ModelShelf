import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import { SettingsPage } from "./SettingsPage";

describe("SettingsPage", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("saves unlocked settings only and shows read-only database info", async () => {
    let sentPatch: Record<string, unknown> | null = null;
    const initialSettings = {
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
    };

    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation(async (url: string, init?: RequestInit) => {
        const method = init?.method ?? "GET";
        if (url === "/api/settings" && method === "GET") {
          return new Response(JSON.stringify(initialSettings), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          });
        }
        if (url === "/api/settings" && method === "PUT") {
          sentPatch = JSON.parse(String(init?.body ?? "{}"));
          return new Response(
            JSON.stringify({
              ...initialSettings,
              values: { ...initialSettings.values, ...sentPatch },
            }),
            { status: 200, headers: { "Content-Type": "application/json" } }
          );
        }
        if (url === "/api/libraries") {
          return new Response(JSON.stringify({ libraries: [] }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          });
        }
        return new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } });
      })
    );

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <ApiClientProvider initialBase="">
          <MemoryRouter>
            <SettingsPage />
          </MemoryRouter>
        </ApiClientProvider>
      </QueryClientProvider>
    );

    const user = userEvent.setup();
    expect(await screen.findByText("postgres")).toBeInTheDocument();
    // "Settings → Access" (UI and api copy) must point at a real section.
    expect(screen.getByRole("heading", { name: "Scanning" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Access" })).toBeInTheDocument();
    await user.click(screen.getByLabelText(/Scan on start/i));
    await user.click(screen.getByRole("button", { name: /Save settings/i }));

    await waitFor(() => {
      expect(screen.getByText(/Settings saved\./i)).toBeInTheDocument();
    });
    expect(sentPatch).toMatchObject({ scan_on_start: false });
    expect(sentPatch).not.toHaveProperty("scan_workers");
  });
});
