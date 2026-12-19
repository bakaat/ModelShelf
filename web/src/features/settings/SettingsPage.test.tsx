import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import { adminUser, sessionJson, standardUser } from "../../test/session";
import { SettingsPage } from "./SettingsPage";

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
  locked: {} as Record<string, boolean>,
  database: { host: "postgres", name: "modelshelf" },
  mount_base: "/libraries",
};

function renderAt(
  handler: (url: string, init?: RequestInit) => Response | Promise<Response>,
  path = "/settings"
) {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockImplementation(async (url: string, init?: RequestInit) => {
      const res = await handler(url, init);
      return res;
    })
  );
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <ApiClientProvider initialBase="">
        <MemoryRouter initialEntries={[path]}>
          <Routes>
            <Route path="/settings" element={<SettingsPage />} />
            <Route path="/" element={<div>Home Catalogue</div>} />
          </Routes>
        </MemoryRouter>
      </ApiClientProvider>
    </QueryClientProvider>
  );
}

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
        model_subdir_contains: [],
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
        if (url === "/api/session") return sessionJson(adminUser);
        if (url === "/api/users") return json({ users: [adminUser] });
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

  it("redirects to / when logged out", async () => {
    renderAt((url) => (url === "/api/session" ? sessionJson(null) : json({})));
    expect(await screen.findByText("Home Catalogue")).toBeInTheDocument();
  });

  it("shows standard users only Your account, and saves it", async () => {
    let patched: unknown = null;
    renderAt((url, init) => {
      if (url === "/api/session") return sessionJson(standardUser);
      if (url === "/api/me" && init?.method === "PATCH") {
        patched = JSON.parse(String(init.body));
        return json({ user: { ...standardUser, name: "Robert" } });
      }
      return json({});
    });
    const user = userEvent.setup();
    expect(await screen.findByRole("heading", { name: "Your account" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Users" })).not.toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Libraries" })).not.toBeInTheDocument();
    expect(screen.queryByText(/Allow sign-up from the login popup/)).not.toBeInTheDocument();
    expect(screen.queryByRole("tablist")).not.toBeInTheDocument();

    const nameInput = screen.getByLabelText("Name");
    await user.clear(nameInput);
    await user.type(nameInput, "Robert");
    await user.type(screen.getByLabelText("New PIN"), "1234");
    await user.type(screen.getByLabelText("Repeat new PIN"), "1234");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Saved.")).toBeInTheDocument();
    expect(patched).toEqual({ name: "Robert", pin: "1234" });
  });

  it("shows the server error when saving the account fails", async () => {
    renderAt((url, init) => {
      if (url === "/api/session") return sessionJson(standardUser);
      if (url === "/api/me" && init?.method === "PATCH") {
        return json({ error: { code: "conflict", message: "Username is taken" } }, 409);
      }
      return json({});
    });
    const user = userEvent.setup();
    const username = await screen.findByLabelText("Username");
    await user.clear(username);
    await user.type(username, "boss");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Username is taken")).toBeInTheDocument();
  });

  it("rejects mismatched new PINs before sending", async () => {
    renderAt((url) => (url === "/api/session" ? sessionJson(standardUser) : json({})));
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText("New PIN"), "1234");
    await user.type(screen.getByLabelText("Repeat new PIN"), "1235");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("PINs do not match")).toBeInTheDocument();
  });

  it("gives admins General, Account and Users tabs, General first", async () => {
    let put: unknown = null;
    renderAt((url, init) => {
      if (url === "/api/session") return sessionJson(adminUser);
      if (url === "/api/users") return json({ users: [adminUser, standardUser] });
      if (url === "/api/settings" && init?.method === "PUT") {
        put = JSON.parse(String(init.body));
        return json(settingsBody);
      }
      if (url === "/api/settings") return json(settingsBody);
      if (url === "/api/libraries") return json({ libraries: [] });
      return json({});
    });
    const user = userEvent.setup();
    const tabs = await screen.findAllByRole("tab");
    expect(tabs.map((t) => t.textContent)).toEqual(["General", "Account", "Users"]);
    expect(screen.getByRole("tab", { name: "General" })).toHaveAttribute("aria-selected", "true");
    expect(await screen.findByRole("heading", { name: "Libraries" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Application settings" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Your account" })).not.toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Users" })).not.toBeInTheDocument();

    await user.click(screen.getByRole("tab", { name: "Account" }));
    expect(await screen.findByRole("heading", { name: "Your account" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Libraries" })).not.toBeInTheDocument();

    await user.click(screen.getByRole("tab", { name: "Users" }));
    const usersHeading = await screen.findByRole("heading", { name: "Users" });
    const toggle = await screen.findByLabelText(/Allow sign-up from the login popup/);
    expect(
      usersHeading.compareDocumentPosition(toggle) & Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy();
    expect(screen.queryByRole("heading", { name: "Your account" })).not.toBeInTheDocument();
    await user.click(toggle);
    await waitFor(() => expect(put).toEqual({ allow_signup: true }));
  });

  it("opens the tab named in the URL", async () => {
    renderAt((url) => {
      if (url === "/api/session") return sessionJson(adminUser);
      if (url === "/api/users") return json({ users: [adminUser] });
      if (url === "/api/settings") return json(settingsBody);
      return json({});
    }, "/settings?tab=account");
    expect(await screen.findByRole("heading", { name: "Your account" })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "Account" })).toHaveAttribute("aria-selected", "true");
  });

  it("falls back to Account when a standard user asks for an admin tab", async () => {
    renderAt(
      (url) => (url === "/api/session" ? sessionJson(standardUser) : json({})),
      "/settings?tab=users"
    );
    expect(await screen.findByRole("heading", { name: "Your account" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Users" })).not.toBeInTheDocument();
  });

  it("disables the sign-up switch when set by environment", async () => {
    renderAt((url) => {
      if (url === "/api/session") return sessionJson(adminUser);
      if (url === "/api/users") return json({ users: [adminUser] });
      if (url === "/api/settings") return json({ ...settingsBody, locked: { allow_signup: true } });
      if (url === "/api/libraries") return json({ libraries: [] });
      return json({});
    }, "/settings?tab=users");
    const toggle = await screen.findByLabelText(/Allow sign-up from the login popup/);
    expect(toggle).toBeDisabled();
    expect(screen.getAllByText("Set by environment").length).toBeGreaterThan(0);
  });

  it("shows the sign-up switch's own save error without touching Save settings", async () => {
    renderAt((url, init) => {
      if (url === "/api/session") return sessionJson(adminUser);
      if (url === "/api/users") return json({ users: [adminUser] });
      if (url === "/api/settings" && init?.method === "PUT") {
        return json({ error: { code: "conflict", message: "allow_signup is set by environment" } }, 409);
      }
      if (url === "/api/settings") return json(settingsBody);
      if (url === "/api/libraries") return json({ libraries: [] });
      return json({});
    }, "/settings?tab=users");
    const user = userEvent.setup();
    const toggle = await screen.findByLabelText(/Allow sign-up from the login popup/);
    await user.click(toggle);
    expect(await screen.findByText("allow_signup is set by environment")).toBeInTheDocument();
    expect(toggle).not.toBeChecked();
    expect(toggle).not.toBeDisabled();
    await user.click(screen.getByRole("tab", { name: "General" }));
    expect(await screen.findByRole("button", { name: "Save settings" })).not.toBeDisabled();
  });
});
