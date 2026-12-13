import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import { RenameField } from "./RenameField";

describe("RenameField", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("PATCHes display_name on save and sends null on Reset to folder name", async () => {
    const patches: unknown[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation(async (url: string, init?: RequestInit) => {
        if (url === "/api/models/5" && init?.method === "PATCH") {
          const body = JSON.parse(String(init.body ?? "{}"));
          patches.push(body);
          return new Response(
            JSON.stringify({
              id: 5,
              name: body.display_name ?? "Dragon",
              dir_name: "Dragon",
              display_name: body.display_name,
              path: "/libraries/prints/Dragon",
              folder: "",
              library_id: 1,
              library_label: "Prints",
              status: "present",
              tags: [],
              printed_by: [],
              cover_file_id: null,
              file_count: 1,
              total_size: 100,
              has_zip: false,
              created_at: "2026-12-13T10:00:00Z",
              files: [],
            }),
            { status: 200, headers: { "Content-Type": "application/json" } }
          );
        }
        return new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } });
      })
    );

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const { rerender } = render(
      <QueryClientProvider client={qc}>
        <ApiClientProvider initialBase="">
          <RenameField modelId={5} name="Dragon" dirName="Dragon" displayName={null} />
        </ApiClientProvider>
      </QueryClientProvider>
    );

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /Rename/i }));
    const input = screen.getByLabelText(/Display name/i);
    await user.clear(input);
    await user.type(input, "Big Dragon");
    await user.click(screen.getByRole("button", { name: /^Save$/i }));

    await waitFor(() => {
      expect(patches[0]).toEqual({ display_name: "Big Dragon" });
    });

    rerender(
      <QueryClientProvider client={qc}>
        <ApiClientProvider initialBase="">
          <RenameField modelId={5} name="Big Dragon" dirName="Dragon" displayName="Big Dragon" />
        </ApiClientProvider>
      </QueryClientProvider>
    );

    await user.click(screen.getByRole("button", { name: /Rename/i }));
    await user.click(screen.getByRole("button", { name: /Reset to folder name/i }));
    await waitFor(() => {
      expect(patches[1]).toEqual({ display_name: null });
    });
  });
});
