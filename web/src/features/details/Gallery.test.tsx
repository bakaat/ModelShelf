import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { ApiClientProvider } from "../../api/context";
import type { FileInfo } from "../../api/types";
import { Gallery } from "./Gallery";
import { orderMedia } from "./media";

const f = (id: number, rel_path: string, kind: FileInfo["kind"]) =>
  ({ id, rel_path, kind, size: 1, mtime: "", previewable: false }) as FileInfo;

const media = orderMedia([f(20, "a.png", "image"), f(21, "cover.png", "image"), f(10, "clip.mp4", "video")]);

function renderGallery(items: FileInfo[], coverFileId: number | null) {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <ApiClientProvider initialBase="https://api.lan">
        <Gallery modelId={1} media={items} coverFileId={coverFileId} />
      </ApiClientProvider>
    </QueryClientProvider>,
  );
}

describe("Gallery", () => {
  it("orders the strip videos first", () => {
    renderGallery(media, 21);
    const strip = screen.getByRole("group", { name: "Model media" });
    const names = Array.from(strip.querySelectorAll("button")).map((b) => b.getAttribute("aria-label"));
    expect(names).toEqual(["Video clip.mp4", "Image a.png", "Image cover.png"]);
  });

  it("opens on the cover image", () => {
    const { container } = renderGallery(media, 21);
    const stage = container.querySelector(".stage img");
    expect(stage?.getAttribute("src")).toContain("/api/files/21");
    expect(stage?.getAttribute("src")).toContain("inline=1");
    expect(container.querySelector("video")).toBeNull();
  });

  it("clicking a video tile plays it in the stage", async () => {
    const { container } = renderGallery(media, 21);
    await userEvent.click(screen.getByRole("button", { name: "Video clip.mp4" }));
    const video = container.querySelector("video");
    expect(video).not.toBeNull();
    expect(video?.hasAttribute("controls")).toBe(true);
    expect(video?.getAttribute("preload")).toBe("metadata");
    expect(video?.getAttribute("aria-label")).toBe("clip.mp4");
    expect(video?.getAttribute("src")).toContain("/api/files/10");
    expect(video?.getAttribute("src")).toContain("inline=1");
  });

  it("unplayable video shows a fallback", async () => {
    const { container } = renderGallery(media, 21);
    await userEvent.click(screen.getByRole("button", { name: "Video clip.mp4" }));
    fireEvent.error(container.querySelector("video")!);
    expect(screen.getByText(/This video can't be played in your browser/)).toBeInTheDocument();
    const link = screen.getByRole("link", { name: "Download" });
    expect(link.getAttribute("href")).toContain("/api/files/10");
    expect(link.getAttribute("href")).not.toContain("inline");
  });

  it("only videos: opens on the first video", () => {
    const { container } = renderGallery([f(10, "clip.mp4", "video")], null);
    expect(container.querySelector("video")).not.toBeNull();
    expect(screen.queryByRole("group", { name: "Model media" })).toBeNull();
  });
});
