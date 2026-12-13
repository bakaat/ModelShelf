import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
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

    const downloadLinks = screen.getAllByRole("link", { name: /^Download$/i });
    expect(downloadLinks[0]).toHaveAttribute("href", "https://api.lan/api/files/10");

    const downloadAll = screen.getByRole("link", { name: /Download all \(\.zip\)/i });
    expect(downloadAll).toHaveAttribute("href", "https://api.lan/api/models/42/download");

    const user = userEvent.setup();
    await user.click(previewBtn);
    expect(onPreview).toHaveBeenCalledWith(files[0]);
  });
});
