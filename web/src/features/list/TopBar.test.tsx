import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import { adminUser, sessionJson, standardUser } from "../../test/session";
import { TopBar } from "./TopBar";

function renderTopBar(q = "", onSearchChange = vi.fn()) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <ApiClientProvider initialBase="">
        <MemoryRouter>
          <TopBar search={q} onSearchChange={onSearchChange} />
        </MemoryRouter>
      </ApiClientProvider>
    </QueryClientProvider>
  );
}

describe("TopBar", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("posts /api/scan on Rescan and shows friendly message on 409 conflict", async () => {
    const fetchMock = vi.fn().mockImplementation((url: string, init?: RequestInit) => {
      if (url === "/api/session") return Promise.resolve(sessionJson(adminUser));
      if (url === "/api/scan/status") {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              running: false,
              status: "ok",
              models_found: 12,
              finished_at: "2026-12-13T12:00:00Z",
            }),
            { status: 200, headers: { "Content-Type": "application/json" } }
          )
        );
      }
      if (url === "/api/scan" && init?.method === "POST") {
        return Promise.resolve(
          new Response(
            JSON.stringify({ error: { code: "conflict", message: "A scan is already running" } }),
            { status: 409, headers: { "Content-Type": "application/json" } }
          )
        );
      }
      return Promise.resolve(new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } }));
    });
    vi.stubGlobal("fetch", fetchMock);

    renderTopBar();
    const user = userEvent.setup();
    expect(await screen.findByText(/12 models/i)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /Rescan/i }));
    await waitFor(() => {
      expect(screen.getByText(/A scan is already running/i)).toBeInTheDocument();
    });
  });

  it("shows running scan progress when scan status reports running=true", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation((url: string) =>
        Promise.resolve(
          url === "/api/session"
            ? sessionJson(adminUser)
            : new Response(
                JSON.stringify({ running: true, status: "running", models_found: 5 }),
                { status: 200, headers: { "Content-Type": "application/json" } }
              )
        )
      )
    );

    renderTopBar();
    expect(await screen.findByText(/Scanning… \(5 found\)/i)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Scanning/i })).toBeDisabled();
  });

  it.each([
    ["logged out", null, false, false],
    ["a standard user", standardUser, false, false],
    ["an admin", adminUser, true, true],
  ])("for %s: Settings=%s Rescan=%s", async (_label, who, settings, rescan) => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation((url: string) =>
        Promise.resolve(
          url === "/api/session"
            ? sessionJson(who)
            : new Response(JSON.stringify({ running: false }), {
                status: 200,
                headers: { "Content-Type": "application/json" },
              })
        )
      )
    );
    renderTopBar();
    await screen.findByRole("button", { name: who ? "Logout" : "Login" });
    expect(!!screen.queryByRole("link", { name: "Settings" })).toBe(settings);
    expect(!!screen.queryByRole("button", { name: "Rescan" })).toBe(rescan);
  });
});
