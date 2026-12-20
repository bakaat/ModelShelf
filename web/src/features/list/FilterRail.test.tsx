import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import type { FolderNode, ListModelsQuery } from "../../api/types";
import { FilterRail } from "./FilterRail";

const tree: FolderNode[] = [
  {
    library_id: 1,
    path: "",
    count: 3,
    children: [
      {
        library_id: 1,
        path: "Minis",
        count: 2,
        children: [
          {
            library_id: 1,
            path: "Minis/Dragons",
            count: 1,
            children: [{ library_id: 1, path: "Minis/Dragons/Red", count: 1, children: [] }],
          },
        ],
      },
      { library_id: 1, path: "Terrain", count: 1, children: [] },
    ],
  },
];

function json(body: unknown) {
  return Promise.resolve(
    new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } })
  );
}

function stubApi() {
  vi.stubGlobal(
    "fetch",
    vi.fn((input: RequestInfo | URL) => {
      const url = typeof input === "string" ? input : input.toString();
      if (url === "/api/folders") return json({ folders: tree });
      if (url === "/api/libraries")
        return json({ libraries: [{ id: 1, path: "/libraries/prints", rel_path: "prints", label: "Prints" }] });
      if (url === "/api/tags") return json({ tags: [] });
      if (url === "/api/missing") return json({ items: [] });
      return json({});
    })
  );
}

function renderRail(query: ListModelsQuery = {}, onChange = vi.fn()) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const utils = render(
    <QueryClientProvider client={qc}>
      <ApiClientProvider initialBase="">
        <FilterRail query={query} onChange={onChange} />
      </ApiClientProvider>
    </QueryClientProvider>
  );
  return { ...utils, onChange };
}

describe("FilterRail folder tree", () => {
  beforeEach(() => {
    window.localStorage.clear();
    stubApi();
  });
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("shows library roots open and subfolders collapsed by default", async () => {
    renderRail();
    expect(await screen.findByRole("button", { name: /^Minis/ })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^Terrain/ })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Dragons/ })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Collapse Prints" })).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByRole("button", { name: "Expand Minis" })).toHaveAttribute("aria-expanded", "false");
    // Leaf folders get no chevron.
    expect(screen.queryByRole("button", { name: "Expand Terrain" })).not.toBeInTheDocument();
  });

  it("chevron toggles subfolders without changing the filter", async () => {
    const user = userEvent.setup();
    const { onChange } = renderRail();
    await user.click(await screen.findByRole("button", { name: "Expand Minis" }));
    expect(screen.getByRole("button", { name: /^Dragons/ })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Collapse Minis" })).toHaveAttribute("aria-expanded", "true");

    await user.click(screen.getByRole("button", { name: "Collapse Minis" }));
    expect(screen.queryByRole("button", { name: /^Dragons/ })).not.toBeInTheDocument();
    expect(onChange).not.toHaveBeenCalled();
  });

  it("clicking the folder name selects it without expanding it", async () => {
    const user = userEvent.setup();
    const { onChange } = renderRail();
    await user.click(await screen.findByRole("button", { name: /^Minis/ }));
    expect(onChange).toHaveBeenCalledWith({ library: 1, folder: "Minis" });
    expect(screen.queryByRole("button", { name: /^Dragons/ })).not.toBeInTheDocument();
  });

  it("collapsing a library root hides its folders", async () => {
    const user = userEvent.setup();
    renderRail();
    await user.click(await screen.findByRole("button", { name: "Collapse Prints" }));
    expect(screen.queryByRole("button", { name: /^Minis/ })).not.toBeInTheDocument();
  });

  it("opens the ancestors of the active folder", async () => {
    renderRail({ library: 1, folder: "Minis/Dragons/Red" });
    const red = await screen.findByRole("button", { name: /^Red/ });
    expect(red).toHaveAttribute("aria-current", "true");
    expect(screen.getByRole("button", { name: "Collapse Dragons" })).toBeInTheDocument();
  });

  it("remembers expanded folders across remounts", async () => {
    const user = userEvent.setup();
    const first = renderRail();
    await user.click(await screen.findByRole("button", { name: "Expand Minis" }));
    first.unmount();

    renderRail();
    expect(await screen.findByRole("button", { name: /^Dragons/ })).toBeInTheDocument();
  });
});
