import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import { Gate } from "./Gate";

function renderGate(initialPath = "/", initialBase: string | null = "") {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={qc}>
      <ApiClientProvider initialBase={initialBase}>
        <MemoryRouter initialEntries={[initialPath]}>
          <Routes>
            <Route
              path="/setup"
              element={
                <Gate allowSetup>
                  <div>Setup Wizard Page</div>
                </Gate>
              }
            />
            <Route
              path="*"
              element={
                <Gate>
                  <div>Main App Content</div>
                </Gate>
              }
            />
          </Routes>
        </MemoryRouter>
      </ApiClientProvider>
    </QueryClientProvider>
  );
}

describe("Gate", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    window.localStorage.clear();
  });

  it("shows DbUnavailable screen when health reports db=false", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            status: "db_unavailable",
            db: false,
            setup_completed: false,
            preview_max_mb: 150,
            version: "dev",
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        )
      )
    );

    renderGate("/");
    expect(await screen.findByText(/Can't reach the database/i)).toBeInTheDocument();
    expect(screen.getByText(/DB_HOST/)).toBeInTheDocument();
  });

  it("shows ServerAddress screen when health fetch rejects", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("Failed to fetch")));

    renderGate("/");
    expect(await screen.findByText(/Enter server address/i)).toBeInTheDocument();
  });

  it("redirects to /setup when setup_completed is false", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            status: "ok",
            db: true,
            setup_completed: false,
            preview_max_mb: 150,
            version: "dev",
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        )
      )
    );

    renderGate("/");
    await waitFor(() => {
      expect(screen.getByText("Setup Wizard Page")).toBeInTheDocument();
    });
  });

  it("renders children when db=true and setup_completed=true", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            status: "ok",
            db: true,
            setup_completed: true,
            preview_max_mb: 150,
            version: "dev",
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        )
      )
    );

    renderGate("/");
    expect(await screen.findByText("Main App Content")).toBeInTheDocument();
  });

  it("renders ServerAddress without fetching when base is null, and connects when saved", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          status: "ok",
          db: true,
          setup_completed: true,
          preview_max_mb: 150,
          version: "dev",
        }),
        { status: 200, headers: { "Content-Type": "application/json" } }
      )
    );
    vi.stubGlobal("fetch", fetchMock);

    renderGate("/", null);
    expect(screen.getByText(/Enter server address/i)).toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();

    const user = userEvent.setup();
    await user.type(screen.getByLabelText(/API URL/i), "https://api.lan");
    await user.click(screen.getByRole("button", { name: /Save and connect/i }));

    expect(await screen.findByText("Main App Content")).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith(
      "https://api.lan/api/health",
      expect.objectContaining({ method: "GET" })
    );
  });

  it("retries health when re-submitting the same server address", async () => {
    const fetchMock = vi
      .fn()
      .mockRejectedValueOnce(new TypeError("Failed to fetch"))
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            status: "ok",
            db: true,
            setup_completed: true,
            preview_max_mb: 150,
            version: "dev",
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        )
      );
    vi.stubGlobal("fetch", fetchMock);

    renderGate("/", "https://api.lan");
    expect(await screen.findByText(/Enter server address/i)).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /Save and connect/i }));
    expect(await screen.findByText("Main App Content")).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("redirects away from /setup to / when setup_completed is already true", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            status: "ok",
            db: true,
            setup_completed: true,
            preview_max_mb: 150,
            version: "dev",
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        )
      )
    );

    renderGate("/setup");
    await waitFor(() => {
      expect(screen.getByText("Main App Content")).toBeInTheDocument();
    });
  });

  it("keeps the page when a health refetch fails after a good response", async () => {
    const ok = new Response(
      JSON.stringify({
        status: "ok",
        db: true,
        setup_completed: true,
        preview_max_mb: 150,
        version: "dev",
      }),
      { status: 200, headers: { "Content-Type": "application/json" } }
    );
    const fetchMock = vi.fn().mockResolvedValueOnce(ok).mockRejectedValue(new TypeError("Failed to fetch"));
    vi.stubGlobal("fetch", fetchMock);
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <ApiClientProvider initialBase="">
          <MemoryRouter>
            <Gate>
              <div>Main App Content</div>
            </Gate>
          </MemoryRouter>
        </ApiClientProvider>
      </QueryClientProvider>
    );
    expect(await screen.findByText("Main App Content")).toBeInTheDocument();
    await qc.refetchQueries();
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2));
    expect(screen.getByText("Main App Content")).toBeInTheDocument();
    expect(screen.queryByText(/Enter server address/i)).not.toBeInTheDocument();
  });
});
