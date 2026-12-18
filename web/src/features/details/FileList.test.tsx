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
            activeFileId={null}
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

    const downloadAll = screen.getByRole("link", { name: /Download all \(\.zip\)/i });
    expect(downloadAll).toHaveAttribute("href", "https://api.lan/api/models/42/download");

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

  function renderList(list: FileInfo[], activeFileId: number | null = null) {
    return render(
      <QueryClientProvider client={new QueryClient()}>
        <ApiClientProvider initialBase="https://api.lan">
          <FileList modelId={42} files={list} previewMaxMb={150} activeFileId={activeFileId} onPreview={vi.fn()} />
        </ApiClientProvider>
      </QueryClientProvider>,
    );
  }

  it("hides preview media and groups the rest by variant", () => {
    renderList(
      [
        v(1, "a.stl", "model"),
        v(2, "supported/a.stl", "model"),
        v(3, "supported/b.zip", "archive"),
        v(4, "cover.png", "image"),
        v(5, "clip.mp4", "video"),
      ],
      2,
    );
    expect(screen.getByRole("heading", { name: "Files (3)" })).toBeInTheDocument();
    expect(screen.queryByText("cover.png")).toBeNull();
    expect(screen.queryByText("clip.mp4")).toBeNull();

    const region = screen.getByRole("region", { name: "Variant supported" });
    expect(within(region).getByText("a.stl")).toBeInTheDocument();
    expect(within(region).getByText("b.zip")).toBeInTheDocument();
    expect(within(region).getByText(/2 files/)).toBeInTheDocument();
    expect(within(region).getByRole("button", { name: "Previewing" })).toBeInTheDocument();

    const rootRow = screen.getAllByText("a.stl").find((el) => !region.contains(el));
    expect(rootRow).toBeDefined();
    expect(rootRow?.closest("section")).toBeNull();
  });

  it("a single remaining group has no heading and full paths", () => {
    renderList([v(1, "files/a.stl", "model"), v(2, "images/c.png", "image")]);
    expect(screen.queryAllByRole("region")).toHaveLength(0);
    expect(screen.getByText("files/a.stl")).toBeInTheDocument();
  });
});
