import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import { PrintedSection } from "./PrintedSection";

describe("PrintedSection", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("lists everyone with dates and toggles current user with PUT/DELETE /printed", async () => {
    const calls: Array<{ url: string; method: string }> = [];
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation(async (url: string, init?: RequestInit) => {
        calls.push({ url, method: init?.method ?? "GET" });
        return new Response(null, { status: 204 });
      })
    );

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const { rerender } = render(
      <QueryClientProvider client={qc}>
        <ApiClientProvider initialBase="">
          <PrintedSection
            modelId={9}
            username="bob"
            printedBy={[{ user: "Alice", printed_at: "2025-11-20T10:00:00Z" }]}
          />
        </ApiClientProvider>
      </QueryClientProvider>
    );

    expect(screen.getByText(/Alice/)).toBeInTheDocument();
    expect(screen.getByText(/2025-11-20/)).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /Mark as printed/i }));
    await waitFor(() => {
      expect(calls).toContainEqual({ url: "/api/models/9/printed", method: "PUT" });
    });

    rerender(
      <QueryClientProvider client={qc}>
        <ApiClientProvider initialBase="">
          <PrintedSection
            modelId={9}
            username="bob"
            printedBy={[
              { user: "Alice", printed_at: "2025-11-20T10:00:00Z" },
              { user: "bob", printed_at: "2025-12-01T10:00:00Z" },
            ]}
          />
        </ApiClientProvider>
      </QueryClientProvider>
    );

    await user.click(screen.getByRole("button", { name: /Unmark printed/i }));
    await waitFor(() => {
      expect(calls).toContainEqual({ url: "/api/models/9/printed", method: "DELETE" });
    });
  });

  it("logged out: lists who printed it, hides the toggle and date", () => {
    render(
      <QueryClientProvider client={new QueryClient()}>
        <ApiClientProvider initialBase="">
          <PrintedSection
            modelId={9}
            username={null}
            printedBy={[{ user: "bob", printed_at: "2025-12-01T10:00:00Z" }]}
          />
        </ApiClientProvider>
      </QueryClientProvider>
    );
    expect(screen.getByText("bob")).toBeInTheDocument();
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
    expect(screen.queryByLabelText("Printed date")).not.toBeInTheDocument();
  });
});
