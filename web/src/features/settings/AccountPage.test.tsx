import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import { adminUser, sessionJson, standardUser } from "../../test/session";
import { AccountPage } from "./AccountPage";

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });

function renderAt(handler: (url: string, init?: RequestInit) => Response | Promise<Response>) {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockImplementation(async (url: string, init?: RequestInit) => handler(url, init))
  );
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <ApiClientProvider initialBase="">
        <MemoryRouter initialEntries={["/account"]}>
          <Routes>
            <Route path="/account" element={<AccountPage />} />
            <Route path="/" element={<div>Home Catalogue</div>} />
          </Routes>
        </MemoryRouter>
      </ApiClientProvider>
    </QueryClientProvider>
  );
}

describe("AccountPage", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("redirects to / when logged out", async () => {
    renderAt((url) => (url === "/api/session" ? sessionJson(null) : json({})));
    expect(await screen.findByText("Home Catalogue")).toBeInTheDocument();
  });

  it("shows standard users Your account, no Settings link, and saves it", async () => {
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
    expect(screen.queryByRole("link", { name: "Settings" })).not.toBeInTheDocument();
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

  it("shows admins Your account only, with a Settings link", async () => {
    renderAt((url) => (url === "/api/session" ? sessionJson(adminUser) : json({})));
    expect(await screen.findByRole("heading", { name: "Your account" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Settings" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Libraries" })).not.toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Users" })).not.toBeInTheDocument();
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
});
