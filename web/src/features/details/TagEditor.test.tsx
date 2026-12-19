import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import { TagEditor } from "./TagEditor";

describe("TagEditor", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("autocompletes from /api/tags, adds on Enter, removes on ×, and PUTs full list", async () => {
    const sentBodies: string[][] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation(async (url: string, init?: RequestInit) => {
        if (url === "/api/tags") {
          return new Response(
            JSON.stringify({
              tags: [
                { name: "articulated", count: 5 },
                { name: "gift", count: 2 },
              ],
            }),
            { status: 200, headers: { "Content-Type": "application/json" } }
          );
        }
        if (url === "/api/models/7/tags" && init?.method === "PUT") {
          const parsed = JSON.parse(String(init.body ?? "[]")) as string[];
          sentBodies.push(parsed);
          return new Response(JSON.stringify({ tags: parsed }), {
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
          <TagEditor modelId={7} tags={["articulated"]} canEdit />
        </ApiClientProvider>
      </QueryClientProvider>
    );

    const user = userEvent.setup();
    const input = screen.getByLabelText(/Add tag/i);
    await waitFor(() => {
      expect(document.querySelector('option[value="gift"]')).toBeInTheDocument();
    });

    await user.type(input, "gift{Enter}");
    await waitFor(() => {
      expect(sentBodies[0]).toEqual(["articulated", "gift"]);
    });

    await user.click(screen.getByRole("button", { name: /Remove tag articulated/i }));
    await waitFor(() => {
      expect(sentBodies[1]).toEqual([]);
    });
  });

  it("rejects tags containing commas without calling the api", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ tags: [] }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      })
    );
    vi.stubGlobal("fetch", fetchMock);
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <ApiClientProvider initialBase="">
          <TagEditor modelId={7} tags={[]} canEdit />
        </ApiClientProvider>
      </QueryClientProvider>
    );
    const user = userEvent.setup();
    await user.type(screen.getByLabelText(/Add tag/i), "red, blue{Enter}");
    expect(await screen.findByRole("alert")).toHaveTextContent(/can't contain commas/i);
    expect(fetchMock.mock.calls.some(([, init]) => (init as RequestInit | undefined)?.method === "PUT")).toBe(false);
  });

  it("read-only: lists tags without the input or remove buttons", () => {
    render(
      <QueryClientProvider client={new QueryClient()}>
        <ApiClientProvider initialBase="">
          <TagEditor modelId={7} tags={["articulated"]} canEdit={false} />
        </ApiClientProvider>
      </QueryClientProvider>
    );
    expect(screen.getByText("articulated")).toBeInTheDocument();
    expect(screen.queryByLabelText(/Add tag/i)).not.toBeInTheDocument();
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });
});
