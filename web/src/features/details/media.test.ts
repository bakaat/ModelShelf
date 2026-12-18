import { describe, expect, it } from "vitest";
import type { FileInfo } from "../../api/types";
import { orderMedia } from "./media";

const f = (id: number, rel_path: string, kind: FileInfo["kind"]) =>
  ({ id, rel_path, kind, size: 1, mtime: "", previewable: false }) as FileInfo;

describe("orderMedia", () => {
  it("puts videos first, then images, drops the rest", () => {
    const out = orderMedia([
      f(1, "b.png", "image"),
      f(2, "z.mp4", "video"),
      f(3, "a.stl", "model"),
      f(4, "A.webm", "video"),
    ]);
    expect(out.map((x) => x.id)).toEqual([4, 2, 1]);
  });

  it("sorts numerically and ignores case", () => {
    const out = orderMedia([f(1, "img10.png", "image"), f(2, "IMG2.png", "image")]);
    expect(out.map((x) => x.id)).toEqual([2, 1]);
  });

  it("returns [] for no media", () => {
    expect(orderMedia([f(1, "a.stl", "model")])).toEqual([]);
  });
});
