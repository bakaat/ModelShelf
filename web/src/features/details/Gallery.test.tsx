import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import type { FileInfo } from "../../api/types";
import { Gallery } from "./Gallery";
import { orderMedia } from "./media";

const f = (id: number, rel_path: string, kind: FileInfo["kind"]) =>
  ({ id, rel_path, kind, size: 1, mtime: "", previewable: false }) as FileInfo;

const media = orderMedia([f(20, "a.png", "image"), f(21, "cover.png", "image"), f(10, "clip.mp4", "video")], 21);

function renderGallery(items: FileInfo[], coverFileId: number | null, canSetCover = true) {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <ApiClientProvider initialBase="https://api.lan">
        <Gallery modelId={1} media={items} coverFileId={coverFileId} canSetCover={canSetCover} />
      </ApiClientProvider>
    </QueryClientProvider>,
  );
}

describe("Gallery", () => {
  it("orders the strip videos, cover, then other images", () => {
    renderGallery(media, 21);
    const strip = screen.getByRole("group", { name: "Model media" });
    const names = Array.from(strip.querySelectorAll("button")).map((b) => b.getAttribute("aria-label"));
    expect(names).toEqual(["Video clip.mp4", "Image cover.png", "Image a.png"]);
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

  describe("cover button", () => {
    afterEach(() => vi.unstubAllGlobals());

    it("sets the shown image as cover", async () => {
      const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
      vi.stubGlobal("fetch", fetchMock);
      const user = userEvent.setup();
      renderGallery(media, 21);
      expect(screen.getByRole("img", { name: "Model cover" })).toHaveAttribute("title", "Model cover");
      expect(screen.queryByRole("button", { name: "Set image as model cover" })).toBeNull();

      await user.click(screen.getByRole("button", { name: "Image a.png" }));
      const btn = screen.getByRole("button", { name: "Set image as model cover" });
      expect(btn).toHaveAttribute("title", "Set image as model cover");
      await user.click(btn);
      expect(fetchMock).toHaveBeenCalledTimes(1);
      const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
      expect(url).toBe("https://api.lan/api/models/1/cover");
      expect(init.method).toBe("PUT");
      expect(JSON.parse(init.body as string)).toEqual({ file_id: 20 });
    });

    it("says so when the cover can't be set", async () => {
      vi.stubGlobal(
        "fetch",
        vi.fn().mockResolvedValue(
          new Response(JSON.stringify({ error: { code: "internal", message: "Something went wrong" } }), {
            status: 500,
            headers: { "Content-Type": "application/json" },
          }),
        ),
      );
      const user = userEvent.setup();
      renderGallery(media, 21);
      await user.click(screen.getByRole("button", { name: "Image a.png" }));
      await user.click(screen.getByRole("button", { name: "Set image as model cover" }));
      expect(await screen.findByRole("alert")).toHaveTextContent(/Couldn't set the cover/);
    });

    it("has no cover button unless allowed", async () => {
      const user = userEvent.setup();
      renderGallery(media, 21, false);
      await user.click(screen.getByRole("button", { name: "Image a.png" }));
      expect(screen.queryByRole("button", { name: "Set image as model cover" })).toBeNull();
    });

    it("has no cover button on a video", async () => {
      const user = userEvent.setup();
      renderGallery(media, 21);
      await user.click(screen.getByRole("button", { name: "Video clip.mp4" }));
      expect(screen.queryByRole("button", { name: "Set image as model cover" })).toBeNull();
      expect(screen.queryByRole("img", { name: "Model cover" })).toBeNull();
    });
  });
});
