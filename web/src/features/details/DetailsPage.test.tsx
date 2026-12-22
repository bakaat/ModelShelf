import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useEffect, type ComponentType } from "react";
import { MemoryRouter, Route, Routes, useLocation, useNavigate } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import { queryKeys } from "../../api/hooks";
import { adminUser, sessionJson, standardUser } from "../../test/session";
import type { ModelViewerProps } from "../viewer/ModelViewer";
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
        if (url === "/api/session") return sessionJson(adminUser);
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
        if (url === "/api/session") return sessionJson(adminUser);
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

  describe("controls by role", () => {
    const withPrint = {
      ...sampleDetail,
      printed_by: [{ user: "alice", printed_at: "2025-11-20T10:00:00Z" }],
    };

    function renderAs(who: Parameters<typeof sessionJson>[0]) {
      vi.stubGlobal(
        "fetch",
        vi.fn().mockImplementation(async (url: string) => {
          if (url === "/api/session") return sessionJson(who);
          if (url === "/api/models/3") {
            return new Response(JSON.stringify(withPrint), {
              status: 200,
              headers: { "Content-Type": "application/json" },
            });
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
      const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
      render(
        <QueryClientProvider client={qc}>
          <ApiClientProvider initialBase="">
            <MemoryRouter initialEntries={["/models/3"]}>
              <Routes>
                <Route path="/models/:id" element={<DetailsPage />} />
              </Routes>
            </MemoryRouter>
          </ApiClientProvider>
        </QueryClientProvider>
      );
    }

    it("anonymous: read-only", async () => {
      renderAs(null);
      expect(await screen.findByText("Articulated Dragon")).toBeInTheDocument();
      expect(await screen.findByRole("button", { name: /^Login$/i })).toBeInTheDocument();
      expect(screen.getByText("alice")).toBeInTheDocument();
      expect(screen.getByText("articulated")).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: /Mark as printed/i })).not.toBeInTheDocument();
      expect(screen.queryByLabelText(/Add tag/i)).not.toBeInTheDocument();
      expect(screen.queryByRole("button", { name: /Remove tag/i })).not.toBeInTheDocument();
      expect(screen.queryByRole("button", { name: /^Rename$/i })).not.toBeInTheDocument();
      expect(screen.queryByRole("button", { name: /Set image as model cover/i })).not.toBeInTheDocument();
    });

    it("standard user: printed and tags, no rename or cover", async () => {
      renderAs(standardUser);
      expect(await screen.findByRole("button", { name: /Mark as printed/i })).toBeInTheDocument();
      expect(screen.getByLabelText(/Add tag/i)).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: /^Rename$/i })).not.toBeInTheDocument();
      expect(screen.queryByRole("button", { name: /Set image as model cover/i })).not.toBeInTheDocument();
    });

    it("admin: printed, tags and rename", async () => {
      renderAs(adminUser);
      expect(await screen.findByRole("button", { name: /Mark as printed/i })).toBeInTheDocument();
      expect(screen.getByLabelText(/Add tag/i)).toBeInTheDocument();
      expect(screen.getByRole("button", { name: /^Rename$/i })).toBeInTheDocument();
    });
  });
});

describe("DetailsPage 3D preview", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  const [stl, cover] = sampleDetail.files;
  const twoStls = {
    ...sampleDetail,
    files: [{ ...stl, rel_path: "bad.stl" }, { ...stl, id: 22, rel_path: "good.stl" }, cover],
  };

  function Viewer({ url }: ModelViewerProps) {
    return <div data-testid="mock-viewer">{url}</div>;
  }

  function renderDetail(detail: unknown, viewer: ComponentType<ModelViewerProps> = Viewer) {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation(async (url: string) => {
        if (url === "/api/session") return sessionJson(null);
        const body = url === "/api/models/3" ? detail : {};
        return new Response(JSON.stringify(body), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      })
    );
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const loadViewer = async () => ({ default: viewer });
    render(
      <QueryClientProvider client={qc}>
        <ApiClientProvider initialBase="">
          <MemoryRouter initialEntries={["/", "/models/3"]} initialIndex={1}>
            <Routes>
              <Route path="/" element={<p>list</p>} />
              <Route path="/models/:id" element={<DetailsPage loadViewer={loadViewer} />} />
            </Routes>
          </MemoryRouter>
        </ApiClientProvider>
      </QueryClientProvider>
    );
    return { qc, user: userEvent.setup() };
  }

  const dialog = (name: string) => screen.findByRole("dialog", { name });

  it("opens in the overlay and keeps the gallery", async () => {
    const { user } = renderDetail(sampleDetail);
    await user.click(await screen.findByRole("button", { name: "Preview" }));
    const box = await dialog("dragon.stl");
    expect(await within(box).findByTestId("mock-viewer")).toBeInTheDocument();
    expect(document.querySelector(".stage img")).toBeInTheDocument();
    await user.click(within(box).getByRole("button", { name: "Close" }));
    await waitFor(() => expect(screen.queryByTestId("mock-viewer")).toBeNull());
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByText("Articulated Dragon")).toBeInTheDocument();
  });

  it("does not carry a failed preview's error into the next one", async () => {
    function BadFirst({ url, onError }: ModelViewerProps) {
      useEffect(() => {
        if (url.includes("/files/20")) onError("Bad mesh");
      }, [url, onError]);
      return <div data-testid="mock-viewer">{url}</div>;
    }
    const { user } = renderDetail(twoStls, BadFirst);
    const [bad, good] = await screen.findAllByRole("button", { name: "Preview" });
    await user.click(bad);
    const box = await dialog("bad.stl");
    expect(await within(box).findByRole("alert")).toHaveTextContent("Bad mesh");
    await user.click(within(box).getByRole("button", { name: "Close" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await user.click(good);
    expect(await within(await dialog("good.stl")).findByTestId("mock-viewer")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("closes when the previewed file disappears", async () => {
    const { qc, user } = renderDetail(sampleDetail);
    await user.click(await screen.findByRole("button", { name: "Preview" }));
    await dialog("dragon.stl");
    act(() => {
      qc.setQueryData(queryKeys.model(3), { ...sampleDetail, files: [cover] });
    });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    // The history entry is gone too: one step back is the list.
    await user.click(screen.getByRole("link", { name: "← Back to catalogue" }));
    expect(await screen.findByText("list")).toBeInTheDocument();
  });
});

describe("DetailsPage back to catalogue", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  function Where() {
    const location = useLocation();
    return <output aria-label="where">{location.pathname + location.search}</output>;
  }

  function renderAt(entries: string[]) {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation(async (url: string) => {
        if (url === "/api/session") return sessionJson(adminUser);
        if (url === "/api/models/3") {
          return new Response(JSON.stringify(sampleDetail), {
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
          <MemoryRouter initialEntries={entries} initialIndex={entries.length - 1}>
            <Routes>
              <Route path="/" element={<Where />} />
              <Route path="/models/:id" element={<DetailsPage />} />
            </Routes>
          </MemoryRouter>
        </ApiClientProvider>
      </QueryClientProvider>
    );
  }

  it("back to catalogue returns to the previous list entry", async () => {
    renderAt(["/?tags=dragon&page=2", "/models/3"]);
    await userEvent.setup().click(screen.getByRole("link", { name: "← Back to catalogue" }));
    expect(await screen.findByLabelText("where")).toHaveTextContent("/?tags=dragon&page=2");
  });

  it("back to catalogue is still one step after the large view was open", async () => {
    renderAt(["/?tags=dragon", "/models/3"]);
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "View large" }));
    await user.click(screen.getByRole("button", { name: "Close" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await user.click(screen.getByRole("link", { name: "← Back to catalogue" }));
    expect(await screen.findByLabelText("where")).toHaveTextContent("/?tags=dragon");
  });

  it("back to catalogue opens the catalogue on a first entry", async () => {
    renderAt(["/models/3"]);
    await userEvent.setup().click(screen.getByRole("link", { name: "← Back to catalogue" }));
    expect(await screen.findByLabelText("where")).toHaveTextContent(/^\/$/);
  });
});
