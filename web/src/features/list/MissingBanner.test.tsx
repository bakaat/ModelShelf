import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import { MissingBanner } from "./MissingBanner";

function renderBanner() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <ApiClientProvider initialBase="">
        <MemoryRouter>
          <MissingBanner />
        </MemoryRouter>
      </ApiClientProvider>
    </QueryClientProvider>
  );
}

describe("MissingBanner", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("shows missing and rename suggestion counts with a link to /missing", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            items: [
              {
                model: { id: 1, name: "Dragon" },
                missing_since: "2026-12-13T10:00:00Z",
                suggestion: { model: { id: 2, name: "Dragon v2" }, score: 1, matched: 2, total: 2 },
              },
              {
                model: { id: 3, name: "Benchy" },
                missing_since: "2026-12-13T10:00:00Z",
                suggestion: null,
              },
            ],
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        )
      )
    );

    renderBanner();
    expect(await screen.findByText(/2 models missing · 1 possible rename/i)).toBeInTheDocument();
    const link = screen.getByRole("link", { name: /Review/i });
    expect(link).toHaveAttribute("href", "/missing");
  });

  it("is hidden when there are zero missing models", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ items: [] }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        })
      )
    );

    const { container } = renderBanner();
    await vi.waitFor(() => {
      expect(container).toBeEmptyDOMElement();
    });
  });
});
