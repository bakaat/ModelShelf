import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import type { FileInfo } from "../../api/types";
import { FileList } from "./FileList";

const files: FileInfo[] = [
  {
    id: 10,
    rel_path: "dragon.stl",
    kind: "model",
    size: 1024 * 1024,
    mtime: "2026-12-13T10:00:00Z",
    previewable: true,
  },
  {
    id: 11,
    rel_path: "huge.obj",
    kind: "model",
    size: 200 * 1024 * 1024,
    mtime: "2026-12-13T10:00:00Z",
    previewable: false,
  },
  {
    id: 12,
    rel_path: "bundle.zip",
    kind: "archive",
    size: 5 * 1024 * 1024,
    mtime: "2026-12-13T10:00:00Z",
    previewable: false,
  },
];

describe("FileList", () => {
  it("shows Preview/Too large/No preview states and builds Download and Download all hrefs via ApiClient", async () => {
    const onPreview = vi.fn();
    const qc = new QueryClient();
    render(
      <QueryClientProvider client={qc}>
        <ApiClientProvider initialBase="https://api.lan">
          <FileList
            modelId={42}
            files={files}
            previewMaxMb={150}
            onPreview={onPreview}
          />
        </ApiClientProvider>
      </QueryClientProvider>
    );

    const previewBtn = screen.getByRole("button", { name: /^Preview$/i });
    expect(previewBtn).toBeEnabled();

    const tooLargeBtn = screen.getByRole("button", { name: /Too large/i });
    expect(tooLargeBtn).toBeDisabled();
    expect(tooLargeBtn).toHaveAttribute("title", "Larger than the 150 MB preview limit");

    const noPreviewBtn = screen.getByRole("button", { name: /No preview/i });
    expect(noPreviewBtn).toBeDisabled();

    const dragonRow = screen.getByText("dragon.stl").closest(".file-row") as HTMLElement;
    expect(within(dragonRow).getByRole("link", { name: /^Download$/i })).toHaveAttribute(
      "href",
      "https://api.lan/api/files/10",
    );

    const downloadAll = screen.getByRole("link", { name: "Download all files" });
    expect(downloadAll).toHaveAttribute("href", "https://api.lan/api/models/42/download");
    expect(downloadAll).toHaveAttribute(
      "title",
      "Downloads every model file, subfolders included. Images and videos are not included.",
    );
    expect(screen.getByRole("link", { name: "Download current folder" })).toHaveAttribute(
      "href",
      "https://api.lan/api/models/42/download?folder=.",
    );

    const user = userEvent.setup();
    await user.click(previewBtn);
    expect(onPreview).toHaveBeenCalledWith(files[0]);
  });

  const v = (id: number, rel_path: string, kind: FileInfo["kind"], size = 1): FileInfo => ({
    id,
    rel_path,
    kind,
    size,
    mtime: "2026-12-13T10:00:00Z",
    previewable: kind === "model",
  });

  function renderList(list: FileInfo[], modelId = 42) {
    return (
      <QueryClientProvider client={new QueryClient()}>
        <ApiClientProvider initialBase="https://api.lan">
          <FileList key={modelId} modelId={modelId} files={list} previewMaxMb={150} onPreview={vi.fn()} />
        </ApiClientProvider>
      </QueryClientProvider>
    );
  }

  const tree = [
    v(1, "a.stl", "model"),
    v(2, "parts/wing.stl", "model"),
    v(3, "parts/inner/tail.stl", "model"),
    v(4, "Dräche #1/x.stl", "model"),
    v(5, "cover.png", "image"),
    v(6, "clip.mp4", "video"),
    v(7, "renders/r.png", "image"),
  ];
  const folderLink = () => screen.getByRole("link", { name: "Download current folder" });

  it("shows the root's model files and its subfolders, not media", () => {
    render(renderList(tree));
    expect(screen.getByRole("heading", { name: "Files (1)" })).toBeInTheDocument();
    expect(screen.getByText("a.stl")).toBeInTheDocument();
    expect(screen.queryByText("wing.stl")).toBeNull();
    expect(screen.queryByText("cover.png")).toBeNull();
    expect(screen.queryByText("clip.mp4")).toBeNull();
    expect(screen.queryByRole("button", { name: "Open folder renders" })).toBeNull();
    const parts = screen.getByRole("button", { name: "Open folder parts" }).closest(".file-row") as HTMLElement;
    expect(within(parts).getByText(/2 files/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Open folder Dräche #1" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Up/ })).toBeNull();
    expect(screen.getByRole("status")).toHaveTextContent("Current folder: /");
  });

  it("opens a subfolder, zips it, and goes back up", async () => {
    const user = userEvent.setup();
    render(renderList(tree));
    await user.click(screen.getByRole("button", { name: "Open folder parts" }));

    const row = screen.getByText("wing.stl").closest(".file-row") as HTMLElement;
    expect(within(row).getByRole("link", { name: "Download" })).toHaveAttribute("href", "https://api.lan/api/files/2");
    expect(within(row).getByRole("button", { name: "Preview" })).toBeEnabled();
    expect(screen.getByRole("status")).toHaveTextContent("Current folder: /parts");
    expect(folderLink().getAttribute("href")).toMatch(/\/api\/models\/42\/download\?folder=parts$/);
    expect(screen.getByRole("link", { name: "Download all files" })).toHaveAttribute(
      "href",
      "https://api.lan/api/models/42/download",
    );

    await user.click(screen.getByRole("button", { name: "Open folder inner" }));
    expect(screen.getByText("tail.stl")).toBeInTheDocument();
    expect(folderLink().getAttribute("href")).toMatch(/folder=parts%2Finner$/);

    await user.click(screen.getByRole("button", { name: "Up to /parts" }));
    await user.click(screen.getByRole("button", { name: "Up to model root" }));
    expect(screen.getByText("a.stl")).toBeInTheDocument();
    expect(folderLink().getAttribute("href")).toMatch(/\?folder=\.$/);
  });

  it("offers the same preview states in a subfolder", async () => {
    const user = userEvent.setup();
    const onPreview = vi.fn();
    const nested = files.map((f) => ({ ...f, rel_path: `parts/${f.rel_path}` }));
    render(
      <QueryClientProvider client={new QueryClient()}>
        <ApiClientProvider initialBase="https://api.lan">
          <FileList modelId={42} files={nested} previewMaxMb={150} onPreview={onPreview} />
        </ApiClientProvider>
      </QueryClientProvider>
    );
    await user.click(screen.getByRole("button", { name: "Open folder parts" }));
    await user.click(screen.getByRole("button", { name: "Preview" }));
    expect(onPreview).toHaveBeenCalledWith(nested[0]);
    expect(screen.getByRole("button", { name: "Too large" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "No preview" })).toBeDisabled();
  });

  it("URL-encodes folder names", async () => {
    const user = userEvent.setup();
    render(renderList(tree));
    await user.click(screen.getByRole("button", { name: "Open folder Dräche #1" }));
    expect(folderLink().getAttribute("href")).toContain("folder=Dr%C3%A4che+%231");
  });

  it("disables Download current folder when the view has no model files", async () => {
    const user = userEvent.setup();
    render(renderList([v(1, "a.stl", "model"), v(2, "deep/a/b.stl", "model")]));
    await user.click(screen.getByRole("button", { name: "Open folder deep" }));
    expect(screen.queryByRole("link", { name: "Download current folder" })).toBeNull();
    const btn = screen.getByRole("button", { name: "Download current folder" });
    expect(btn).toHaveAttribute("aria-disabled", "true");
    expect(btn).not.toBeDisabled(); // stays focusable so the hint is reachable
    expect(btn).toHaveAccessibleDescription("No model files here");
    btn.focus();
    expect(btn).toHaveFocus();
  });

  it("explains why a folder whose name has a backslash can't be zipped", async () => {
    const user = userEvent.setup();
    render(renderList([v(1, "a.stl", "model"), v(2, "win\\dir/x.stl", "model")]));
    await user.click(screen.getByRole("button", { name: "Open folder win\\dir" }));
    expect(screen.getByText("x.stl")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Download current folder" })).toBeNull();
    const btn = screen.getByRole("button", { name: "Download current folder" });
    expect(btn).toHaveAttribute("aria-disabled", "true");
    expect(btn).toHaveAccessibleDescription(
      "This folder can't be zipped: its path contains a backslash. Download its files one by one.",
    );
  });

  it("disables Download all files when the model has only media", () => {
    render(renderList([v(1, "cover.png", "image")]));
    expect(screen.queryByRole("link", { name: "Download all files" })).toBeNull();
    const btn = screen.getByRole("button", { name: "Download all files" });
    expect(btn).toHaveAttribute("aria-disabled", "true");
    expect(btn).toHaveAccessibleDescription("No model files here");
  });

  it("starts at the root again for another model", async () => {
    const user = userEvent.setup();
    const { rerender } = render(renderList(tree, 1));
    await user.click(screen.getByRole("button", { name: "Open folder parts" }));
    expect(screen.getByText("wing.stl")).toBeInTheDocument();
    rerender(renderList(tree, 2));
    expect(screen.getByText("a.stl")).toBeInTheDocument();
    expect(screen.queryByText("wing.stl")).toBeNull();
  });
});
