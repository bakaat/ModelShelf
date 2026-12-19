import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import { adminUser, standardUser } from "../../test/session";
import { UsersSection } from "./UsersSection";

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });

const carol = {
  id: 3,
  username: "carol",
  name: "",
  is_admin: true,
  is_owner: false,
};

function setup(self = adminUser) {
  const calls: Array<{ method: string; url: string; body: unknown }> = [];
  vi.stubGlobal(
    "fetch",
    vi.fn().mockImplementation(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      calls.push({
        method,
        url,
        body: init?.body ? JSON.parse(String(init.body)) : undefined,
      });
      if (url === "/api/users" && method === "GET") {
        return json({ users: [adminUser, standardUser, carol] });
      }
      if (url === "/api/users/2/counts") return json({ prints: 12 });
      if (url === "/api/users" && method === "POST") return json({ user: standardUser }, 201);
      if (url.startsWith("/api/users/") && method === "DELETE") {
        return new Response(null, { status: 204 });
      }
      return json({ user: standardUser });
    })
  );
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <ApiClientProvider initialBase="">
        <UsersSection self={self} />
      </ApiClientProvider>
    </QueryClientProvider>
  );
  return calls;
}

describe("UsersSection", () => {
  afterEach(() => vi.restoreAllMocks());

  it("lists users with an owner marker and per-row actions by rule", async () => {
    setup();
    const ownerRow = (await screen.findByText("boss")).closest("tr")!;
    expect(within(ownerRow).getByText("Owner")).toBeInTheDocument();
    expect(within(ownerRow).queryByRole("button", { name: /Make/ })).not.toBeInTheDocument();
    expect(within(ownerRow).queryByRole("button", { name: "Delete" })).not.toBeInTheDocument();
    expect(within(ownerRow).getByRole("button", { name: "Set PIN" })).toBeInTheDocument();

    const bobRow = screen.getByText("bob").closest("tr")!;
    expect(within(bobRow).getByRole("button", { name: "Make admin" })).toBeInTheDocument();
    expect(within(bobRow).getByRole("button", { name: "Delete" })).toBeInTheDocument();
    const carolRow = screen.getByText("carol").closest("tr")!;
    expect(within(carolRow).getByRole("button", { name: "Make standard" })).toBeInTheDocument();
  });

  it("offers no Delete on the signed-in admin's own row", async () => {
    setup({ ...carol });
    const carolRow = (await screen.findByText("carol")).closest("tr")!;
    expect(within(carolRow).queryByRole("button", { name: "Delete" })).not.toBeInTheDocument();
    expect(within(carolRow).getByRole("button", { name: "Make standard" })).toBeInTheDocument();
  });

  it("asks for confirmation naming the print count, then deletes", async () => {
    const calls = setup();
    const user = userEvent.setup();
    const bobRow = (await screen.findByText("bob")).closest("tr")!;
    await user.click(within(bobRow).getByRole("button", { name: "Delete" }));
    expect(await screen.findByText("Delete bob and 12 printed records?")).toBeInTheDocument();
    expect(calls.some((c) => c.method === "DELETE")).toBe(false);
    await user.click(screen.getByRole("button", { name: "Confirm delete" }));
    await waitFor(() =>
      expect(calls.some((c) => c.method === "DELETE" && c.url === "/api/users/2")).toBe(true)
    );
  });

  it("changes type and sets a PIN", async () => {
    const calls = setup();
    const user = userEvent.setup();
    const bobRow = (await screen.findByText("bob")).closest("tr")!;
    await user.click(within(bobRow).getByRole("button", { name: "Make admin" }));
    await waitFor(() =>
      expect(calls).toContainEqual({
        method: "PATCH",
        url: "/api/users/2",
        body: { is_admin: true },
      })
    );
    await user.click(within(bobRow).getByRole("button", { name: "Set PIN" }));
    await user.type(screen.getByLabelText("New PIN for bob"), "4321");
    await user.click(screen.getByRole("button", { name: "Save PIN" }));
    await waitFor(() =>
      expect(calls).toContainEqual({
        method: "PATCH",
        url: "/api/users/2",
        body: { pin: "4321" },
      })
    );
  });

  it("adds a user", async () => {
    const calls = setup();
    const user = userEvent.setup();
    await screen.findByText("bob");
    await user.type(screen.getByLabelText("Username"), "dave");
    await user.type(screen.getByLabelText("PIN"), "1111");
    await user.selectOptions(screen.getByLabelText("Type"), "admin");
    await user.click(screen.getByRole("button", { name: "Add user" }));
    await waitFor(() =>
      expect(calls).toContainEqual({
        method: "POST",
        url: "/api/users",
        body: { username: "dave", pin: "1111", is_admin: true },
      })
    );
  });
});
