import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import { FolderPicker } from "./FolderPicker";

function renderPicker(onPick = vi.fn()) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <ApiClientProvider initialBase="">
        <FolderPicker onPick={onPick} />
      </ApiClientProvider>
    </QueryClientProvider>
  );
}

describe("FolderPicker", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("shows dirs from /api/mounts, navigates into a dir, marks libraries, and calls onPick", async () => {
    const fetchMock = vi.fn().mockImplementation((input: string) => {
      if (input.includes("path=prints")) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              path: "prints",
              dirs: [{ name: "minis", path: "prints/minis", is_library: false }],
            }),
            { status: 200, headers: { "Content-Type": "application/json" } }
          )
        );
      }
      return Promise.resolve(
        new Response(
          JSON.stringify({
            path: "",
            dirs: [
              { name: "prints", path: "prints", is_library: false },
              { name: "existing", path: "existing", is_library: true },
            ],
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        )
      );
    });
    vi.stubGlobal("fetch", fetchMock);

    const onPick = vi.fn();
    renderPicker(onPick);

    expect(await screen.findByText("prints")).toBeInTheDocument();
    expect(screen.getByText("existing")).toBeInTheDocument();
    expect(screen.getByText(/Library/i)).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "prints" }));
    expect(await screen.findByText("minis")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /Add this folder/i }));
    expect(onPick).toHaveBeenCalledWith("prints");
  });
});
