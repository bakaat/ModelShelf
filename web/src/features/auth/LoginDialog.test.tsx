import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import { adminUser, sessionJson, standardUser } from "../../test/session";
import { AccountControl } from "./AccountControl";

function Where() {
  return <output aria-label="path">{useLocation().pathname}</output>;
}

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

// Session starts logged out; a successful POST to login/signup flips it to bob.
function mockApi(opts: { allowSignup?: boolean; loginOk?: boolean } = {}) {
  let loggedIn = false;
  const calls: string[] = [];
  const fn = vi.fn().mockImplementation((url: string, init?: RequestInit) => {
    const method = init?.method ?? "GET";
    calls.push(`${method} ${url}`);
    if (url === "/api/session" && method === "GET") {
      return Promise.resolve(
        sessionJson(loggedIn ? standardUser : null, opts.allowSignup ?? false)
      );
    }
    if (url === "/api/session" && method === "POST") {
      if (opts.loginOk === false) {
        return Promise.resolve(
          json({ error: { code: "unauthenticated", message: "Unknown username or PIN" } }, 401)
        );
      }
      loggedIn = true;
      return Promise.resolve(json({ user: standardUser }));
    }
    if (url === "/api/signup") {
      loggedIn = true;
      return Promise.resolve(json({ user: standardUser }, 201));
    }
    if (url === "/api/session" && method === "DELETE") {
      loggedIn = false;
      return Promise.resolve(new Response(null, { status: 204 }));
    }
    return Promise.resolve(json({}));
  });
  vi.stubGlobal("fetch", fn);
  return calls;
}

function renderControl(path = "/") {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <ApiClientProvider initialBase="">
        <MemoryRouter initialEntries={[path]}>
          <Routes>
            <Route path="*" element={<AccountControl />} />
          </Routes>
          <Where />
        </MemoryRouter>
      </ApiClientProvider>
    </QueryClientProvider>
  );
}

describe("AccountControl and LoginDialog", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("logged out shows Login and no Settings link", async () => {
    mockApi();
    renderControl();
    expect(await screen.findByRole("button", { name: "Login" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Settings" })).not.toBeInTheDocument();
  });

  it("logs in, closes the dialog and shows bob · Logout", async () => {
    mockApi();
    renderControl();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Login" }));
    const pin = screen.getByLabelText("PIN");
    expect(pin).toHaveAttribute("type", "password");
    expect(pin).toHaveAttribute("inputmode", "numeric");
    expect(pin).toHaveAttribute("maxlength", "4");
    await user.type(screen.getByLabelText("Username"), "bob");
    await user.type(pin, "1234");
    await user.click(screen.getByRole("button", { name: "Log in" }));
    expect(await screen.findByRole("button", { name: "Logout" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "bob" })).toHaveAttribute("href", "/account");
    // Standard users have no admin settings, so no Settings link.
    expect(screen.queryByRole("link", { name: "Settings" })).not.toBeInTheDocument();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("wrong PIN shows the server message and keeps the dialog open", async () => {
    mockApi({ loginOk: false });
    renderControl();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Login" }));
    await user.type(screen.getByLabelText("Username"), "bob");
    await user.type(screen.getByLabelText("PIN"), "0000");
    await user.click(screen.getByRole("button", { name: "Log in" }));
    expect(await screen.findByText("Unknown username or PIN")).toBeInTheDocument();
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });

  it("offers Create account only when sign-up is allowed", async () => {
    mockApi({ allowSignup: false });
    renderControl();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Login" }));
    expect(screen.queryByRole("button", { name: "Create account" })).not.toBeInTheDocument();
  });

  it("creates an account and logs in; mismatched PINs never call the api", async () => {
    const calls = mockApi({ allowSignup: true });
    renderControl();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Login" }));
    await user.click(screen.getByRole("button", { name: "Create account" }));
    await user.type(screen.getByLabelText("Username"), "bob");
    await user.type(screen.getByLabelText("Name (optional)"), "Bob");
    await user.type(screen.getByLabelText("PIN"), "1234");
    await user.type(screen.getByLabelText("Repeat PIN"), "1235");
    await user.click(screen.getByRole("button", { name: "Create account" }));
    expect(await screen.findByText("PINs do not match")).toBeInTheDocument();
    expect(calls).not.toContain("POST /api/signup");

    await user.clear(screen.getByLabelText("Repeat PIN"));
    await user.type(screen.getByLabelText("Repeat PIN"), "1234");
    await user.click(screen.getByRole("button", { name: "Create account" }));
    expect(await screen.findByRole("button", { name: "Logout" })).toBeInTheDocument();
    expect(calls).toContain("POST /api/signup");
  });

  it("logout ends the session and the page stays", async () => {
    const calls = mockApi();
    renderControl();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Login" }));
    await user.type(screen.getByLabelText("Username"), "bob");
    await user.type(screen.getByLabelText("PIN"), "1234");
    await user.click(screen.getByRole("button", { name: "Log in" }));
    await user.click(await screen.findByRole("button", { name: "Logout" }));
    await waitFor(() => expect(calls).toContain("DELETE /api/session"));
    expect(await screen.findByRole("button", { name: "Login" })).toBeInTheDocument();
  });

  it("logout on /settings goes to /", async () => {
    mockApi();
    renderControl("/settings");
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Login" }));
    await user.type(screen.getByLabelText("Username"), "bob");
    await user.type(screen.getByLabelText("PIN"), "1234");
    await user.click(screen.getByRole("button", { name: "Log in" }));
    expect(screen.getByLabelText("path")).toHaveTextContent("/settings");
    await user.click(await screen.findByRole("button", { name: "Logout" }));
    await waitFor(() => expect(screen.getByLabelText("path")).toHaveTextContent(/^\/$/));
  });

  it("logout on /account goes to /", async () => {
    mockApi();
    renderControl("/account");
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Login" }));
    await user.type(screen.getByLabelText("Username"), "bob");
    await user.type(screen.getByLabelText("PIN"), "1234");
    await user.click(screen.getByRole("button", { name: "Log in" }));
    await user.click(await screen.findByRole("button", { name: "Logout" }));
    await waitFor(() => expect(screen.getByLabelText("path")).toHaveTextContent(/^\/$/));
  });

  it("clicking the username opens /account", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(sessionJson(standardUser)));
    renderControl();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("link", { name: standardUser.username }));
    expect(screen.getByLabelText("path")).toHaveTextContent("/account");
  });

  it("forgets fields and error when closed", async () => {
    mockApi({ loginOk: false });
    renderControl();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Login" }));
    await user.type(screen.getByLabelText("Username"), "bob");
    await user.type(screen.getByLabelText("PIN"), "1234");
    await user.click(screen.getByRole("button", { name: "Log in" }));
    await screen.findByText("Unknown username or PIN");
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Login" }));
    expect(screen.getByLabelText("Username")).toHaveValue("");
    expect(screen.getByLabelText("PIN")).toHaveValue("");
    expect(screen.queryByText("Unknown username or PIN")).not.toBeInTheDocument();
  });

  it("admin sees the Settings link", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(sessionJson(adminUser)));
    renderControl();
    expect(await screen.findByRole("link", { name: "Settings" })).toBeInTheDocument();
  });
});
