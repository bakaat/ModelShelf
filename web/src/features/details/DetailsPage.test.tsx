import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes, useNavigate } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import { DetailsPage } from "./DetailsPage";

const sampleDetail = {
  id: 3,
  name: "Articulated Dragon",
  dir_name: "Articulated Dragon",
  display_name: null,
  path: "/libraries/prints/Creatures/Articulated Dragon",
  folder: "Creatures",
  library_id: 1,
  library_label: "Prints",
  status: "present",
  tags: ["articulated"],
  printed_by: [],
  cover_file_id: 21,
  file_count: 2,
  total_size: 4096,
  has_zip: false,
  created_at: "2026-12-13T10:00:00Z",
  files: [
    {
      id: 20,
      rel_path: "dragon.stl",
      kind: "model",
      size: 2048,
      mtime: "2026-12-13T10:00:00Z",
      previewable: true,
    },
    {
      id: 21,
      rel_path: "cover.png",
      kind: "image",
      size: 2048,
      mtime: "2026-12-13T10:00:00Z",
      previewable: false,
    },
  ],
};

describe("DetailsPage", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("shows on-disk path and does not import the 3D viewer until Preview is clicked", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation(async (url: string) => {
        if (url === "/api/models/3") {
          return new Response(JSON.stringify(sampleDetail), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          });
        }
        if (url === "/api/health") {
          return new Response(
            JSON.stringify({
              status: "ok",
              db: true,
              setup_completed: true,
              preview_max_mb: 150,
              version: "dev",
            }),
            { status: 200, headers: { "Content-Type": "application/json" } }
          );
        }
        if (url === "/api/tags") {
          return new Response(JSON.stringify({ tags: [] }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          });
        }
        return new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } });
      })
    );

    const loadViewer = vi.fn().mockResolvedValue({
      default: ({ url, kind }: { url: string; kind: string }) => (
        <div data-testid="mock-viewer">
          Viewer {kind} {url}
        </div>
      ),
    });

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <ApiClientProvider initialBase="">
          <MemoryRouter initialEntries={["/models/3"]}>
            <Routes>
              <Route path="/models/:id" element={<DetailsPage loadViewer={loadViewer} />} />
            </Routes>
          </MemoryRouter>
        </ApiClientProvider>
      </QueryClientProvider>
    );

    expect(await screen.findByText("Articulated Dragon")).toBeInTheDocument();
    expect(screen.getByText("/libraries/prints/Creatures/Articulated Dragon")).toBeInTheDocument();
    expect(loadViewer).not.toHaveBeenCalled();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /^Preview$/i }));

    expect(await screen.findByTestId("mock-viewer")).toHaveTextContent(
      "Viewer stl /api/files/20?inline=1"
    );
    expect(loadViewer).toHaveBeenCalledTimes(1);
  });

  it("shows Invalid model ID for /models/0 and resets preview state on route param change", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation(async (url: string) => {
        if (url === "/api/models/3") {
          return new Response(JSON.stringify(sampleDetail), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          });
        }
        if (url === "/api/models/4") {
          return new Response(
            JSON.stringify({ ...sampleDetail, id: 4, name: "Other Model", files: [] }),
            { status: 200, headers: { "Content-Type": "application/json" } }
          );
        }
        if (url === "/api/health") {
          return new Response(
            JSON.stringify({
              status: "ok",
              db: true,
              setup_completed: true,
              preview_max_mb: 150,
              version: "dev",
            }),
            { status: 200, headers: { "Content-Type": "application/json" } }
          );
        }
        if (url === "/api/tags") {
          return new Response(JSON.stringify({ tags: [] }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          });
        }
        return new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } });
      })
    );

    const loadViewer = vi.fn().mockResolvedValue({
      default: ({ url }: { url: string }) => <div data-testid="mock-viewer">{url}</div>,
    });

    function NavButton() {
      const navigate = useNavigate();
      return (
        <>
          <button type="button" onClick={() => navigate("/models/4")}>
            Go 4
          </button>
          <button type="button" onClick={() => navigate("/models/0")}>
            Go 0
          </button>
        </>
      );
    }

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <ApiClientProvider initialBase="">
          <MemoryRouter initialEntries={["/models/3"]}>
            <NavButton />
            <Routes>
              <Route path="/models/:id" element={<DetailsPage loadViewer={loadViewer} />} />
            </Routes>
          </MemoryRouter>
        </ApiClientProvider>
      </QueryClientProvider>
    );

    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: /^Preview$/i }));
    expect(await screen.findByTestId("mock-viewer")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Go 4" }));
    expect(await screen.findByText("Other Model")).toBeInTheDocument();
    expect(screen.queryByTestId("mock-viewer")).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Go 0" }));
    expect(await screen.findByText(/Invalid model ID/i)).toBeInTheDocument();
  });
});
