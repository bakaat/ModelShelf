import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../../api/context";
import type { FileInfo } from "../../api/types";
import { Gallery } from "./Gallery";
import { orderMedia } from "./media";

const f = (id: number, rel_path: string, kind: FileInfo["kind"]) =>
  ({ id, rel_path, kind, size: 1, mtime: "", previewable: false }) as FileInfo;

const media = orderMedia([f(20, "a.png", "image"), f(21, "cover.png", "image"), f(10, "clip.mp4", "video")], 21);

/** Gallery with the large view's open state held locally instead of in history. */
function TestGallery({ items, coverFileId, canSetCover = true }: { items: FileInfo[]; coverFileId: number | null; canSetCover?: boolean }) {
  const [expanded, setExpanded] = useState(false);
  return (
    <Gallery
      modelId={1}
      media={items}
      coverFileId={coverFileId}
      canSetCover={canSetCover}
      expanded={expanded}
      onExpand={() => setExpanded(true)}
      onCollapse={() => setExpanded(false)}
    />
  );
}

function renderGallery(items: FileInfo[], coverFileId: number | null, canSetCover = true) {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <ApiClientProvider initialBase="https://api.lan">
        <TestGallery items={items} coverFileId={coverFileId} canSetCover={canSetCover} />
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

  const stageSrc = (c: HTMLElement) => c.querySelector(".stage img, .stage video")?.getAttribute("src") ?? "";

  describe("step buttons", () => {
    it("step through the media and wrap", async () => {
      const user = userEvent.setup();
      const { container } = renderGallery(media, 21);
      await user.click(screen.getByRole("button", { name: "Next" }));
      expect(stageSrc(container)).toContain("/api/files/20");
      await user.click(screen.getByRole("button", { name: "Next" }));
      expect(stageSrc(container)).toContain("/api/files/10");
      await user.click(screen.getByRole("button", { name: "Previous" }));
      expect(stageSrc(container)).toContain("/api/files/20");
    });

    it("are absent for a single item", () => {
      renderGallery([f(20, "a.png", "image")], null);
      expect(screen.queryByRole("button", { name: "Next" })).toBeNull();
      expect(screen.queryByRole("button", { name: "Previous" })).toBeNull();
    });
  });

  describe("large view", () => {
    const large = (name: string) => within(screen.getByRole("dialog", { name }));
    const largeSrc = () => document.querySelector("dialog img, dialog video")?.getAttribute("src") ?? "";

    it("opens from the picture, with a counter", async () => {
      const { container } = renderGallery(media, 21);
      await userEvent.click(container.querySelector(".stage img")!);
      expect(large("cover.png").getByText("2 / 3")).toBeInTheDocument();
      expect(largeSrc()).toContain("/api/files/21");
    });

    it("steps by button and key, and the gallery keeps the last item", async () => {
      const user = userEvent.setup();
      const { container } = renderGallery(media, 21);
      await user.click(screen.getByRole("button", { name: "View large" }));
      await user.click(large("cover.png").getByRole("button", { name: "Next" }));
      expect(large("a.png").getByText("3 / 3")).toBeInTheDocument();
      expect(largeSrc()).toContain("/api/files/20");
      fireEvent.keyDown(window, { key: "ArrowRight" });
      expect(large("clip.mp4").getByText("1 / 3")).toBeInTheDocument();
      fireEvent.keyDown(window, { key: "ArrowLeft" });
      await user.click(large("a.png").getByRole("button", { name: "Close" }));
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(stageSrc(container)).toContain("/api/files/20");
    });

    it("opens a video by the expand button only, and pauses the one on the stage", async () => {
      const pause = vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => {});
      const user = userEvent.setup();
      const { container } = renderGallery(media, 21);
      await user.click(screen.getByRole("button", { name: "Video clip.mp4" }));
      await user.click(container.querySelector(".stage video")!);
      expect(screen.queryByRole("dialog")).toBeNull();
      await user.click(screen.getByRole("button", { name: "View large" }));
      expect(largeSrc()).toContain("/api/files/10");
      expect(pause.mock.contexts).toEqual([container.querySelector(".stage video")]);
      pause.mockRestore();
    });

    it("shows the video fallback", async () => {
      vi.spyOn(HTMLMediaElement.prototype, "pause").mockImplementation(() => {});
      const user = userEvent.setup();
      renderGallery([f(10, "clip.mp4", "video")], null);
      await user.click(screen.getByRole("button", { name: "View large" }));
      fireEvent.error(document.querySelector("dialog video")!);
      expect(large("clip.mp4").getByText(/can't be played in your browser/)).toBeInTheDocument();
      expect(large("clip.mp4").queryByText("1 / 1")).toBeNull();
      vi.restoreAllMocks();
    });
  });

  describe("arrow keys", () => {
    it("are ignored while another dialog is open", () => {
      const { container } = renderGallery(media, 21);
      const other = document.createElement("dialog");
      other.setAttribute("open", "");
      document.body.appendChild(other);
      fireEvent.keyDown(window, { key: "ArrowRight" });
      other.remove();
      expect(stageSrc(container)).toContain("/api/files/21");
    });

    it("move through the media in strip order and wrap", () => {
      const { container } = renderGallery(media, 21);
      fireEvent.keyDown(window, { key: "ArrowRight" });
      expect(stageSrc(container)).toContain("/api/files/20");
      fireEvent.keyDown(window, { key: "ArrowRight" });
      expect(stageSrc(container)).toContain("/api/files/10");
      fireEvent.keyDown(window, { key: "ArrowLeft" });
      expect(stageSrc(container)).toContain("/api/files/20");
      fireEvent.keyDown(window, { key: "ArrowLeft" });
      fireEvent.keyDown(window, { key: "ArrowLeft" });
      expect(stageSrc(container)).toContain("/api/files/10");
      expect(screen.getByRole("button", { name: "Video clip.mp4" })).toHaveAttribute("aria-pressed", "true");
    });

    it("are ignored with a modifier, in a text field, on a video and under a modal", async () => {
      const { container } = render(
        <QueryClientProvider client={new QueryClient()}>
          <ApiClientProvider initialBase="https://api.lan">
            <input aria-label="Notes" />
            <TestGallery items={media} coverFileId={21} />
          </ApiClientProvider>
        </QueryClientProvider>,
      );
      fireEvent.keyDown(window, { key: "ArrowRight", altKey: true });
      fireEvent.keyDown(screen.getByRole("textbox", { name: "Notes" }), { key: "ArrowRight" });
      expect(stageSrc(container)).toContain("/api/files/21");

      await userEvent.click(screen.getByRole("button", { name: "Video clip.mp4" }));
      fireEvent.keyDown(container.querySelector("video")!, { key: "ArrowRight" });
      expect(stageSrc(container)).toContain("/api/files/10");

      const modal = document.createElement("div");
      modal.setAttribute("aria-modal", "true");
      document.body.appendChild(modal);
      fireEvent.keyDown(window, { key: "ArrowRight" });
      modal.remove();
      expect(stageSrc(container)).toContain("/api/files/10");
    });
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
