import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { MemoryRouter, useLocation } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../api/context";
import { adminUser, sessionJson, standardUser } from "../test/session";
import type { User } from "../api/types";
import { AppRoutes } from "./routes";

function Where() {
  return <output aria-label="path">{useLocation().pathname}</output>;
}

const json = (body: unknown) =>
  new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });

function renderRoutes(path: string, who: User) {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockImplementation(async (url: string) => {
      if (url === "/api/health") {
        return json({ status: "ok", db: true, setup_completed: true, preview_max_mb: 150, version: "dev" });
      }
      if (url === "/api/session") return sessionJson(who);
      return json({});
    })
  );
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <ApiClientProvider initialBase="">
        <MemoryRouter initialEntries={[path]}>
          <AppRoutes />
          <Where />
        </MemoryRouter>
      </ApiClientProvider>
    </QueryClientProvider>
  );
}

describe("AppRoutes account settings", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("serves Your account at /account", async () => {
    renderRoutes("/account", standardUser);
    expect(await screen.findByRole("heading", { name: "Your account" })).toBeInTheDocument();
    expect(screen.getByLabelText("path")).toHaveTextContent("/account");
  });

  it("sends standard users from /settings to /account", async () => {
    renderRoutes("/settings", standardUser);
    expect(await screen.findByRole("heading", { name: "Your account" })).toBeInTheDocument();
    expect(screen.getByLabelText("path")).toHaveTextContent("/account");
  });

  it("sends /settings?tab=account to /account", async () => {
    renderRoutes("/settings?tab=account", adminUser);
    expect(await screen.findByRole("heading", { name: "Your account" })).toBeInTheDocument();
    expect(screen.getByLabelText("path")).toHaveTextContent("/account");
  });
});
