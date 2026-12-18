import { describe, expect, it } from "vitest";
import type { FileInfo } from "../../api/types";
import { groupFiles } from "./variants";

const f = (id: number, rel_path: string, kind: FileInfo["kind"], size = 1) =>
  ({ id, rel_path, kind, size, mtime: "", previewable: false }) as FileInfo;

const labels = (g: { files: { label: string }[] }) => g.files.map((x) => x.label);

describe("groupFiles", () => {
  it("drops images and videos", () => {
    const out = groupFiles([f(1, "a.stl", "model"), f(2, "b.png", "image"), f(3, "c.mp4", "video")]);
    expect(out).toHaveLength(1);
    expect(out[0].name).toBeNull();
    expect(labels(out[0])).toEqual(["a.stl"]);
  });

  it("root first, no heading, then variants", () => {
    const out = groupFiles([
      f(1, "supported/a.stl", "model"),
      f(2, "a.stl", "model"),
      f(3, "unsupported/a.stl", "model"),
      f(4, "notes.txt", "other"),
    ]);
    expect(out.map((g) => g.name)).toEqual([null, "supported", "unsupported"]);
    expect(labels(out[0])).toEqual(["a.stl", "notes.txt"]);
    expect(labels(out[1])).toEqual(["a.stl"]);
  });

  it("deeper folders stay in their variant", () => {
    const out = groupFiles([f(1, "supported/parts/x.stl", "model"), f(2, "exploded/y.stl", "model")]);
    const supported = out.find((g) => g.name === "supported");
    expect(supported && labels(supported)).toEqual(["parts/x.stl"]);
  });

  it("promoted generic layout looks like v0.1", () => {
    const out = groupFiles([f(1, "files/b.stl", "model"), f(2, "files/a.stl", "model"), f(3, "images/c.png", "image")]);
    expect(out).toHaveLength(1);
    expect(out[0].name).toBeNull();
    expect(labels(out[0])).toEqual(["files/a.stl", "files/b.stl"]);
  });

  it("media-only folder disappears", () => {
    const out = groupFiles([f(1, "x.stl", "model"), f(2, "renders/r.png", "image"), f(3, "renders/s.mp4", "video")]);
    expect(out).toHaveLength(1);
    expect(out[0].name).toBeNull();
  });

  it("numeric variant order", () => {
    const out = groupFiles([f(1, "option 10/a.stl", "model"), f(2, "option 2/a.stl", "model")]);
    expect(out.map((g) => g.name)).toEqual(["option 2", "option 10"]);
  });

  it("group size sums files", () => {
    const out = groupFiles([f(1, "a.stl", "model"), f(2, "supported/a.stl", "model", 3), f(3, "supported/b.stl", "model", 4)]);
    expect(out.find((g) => g.name === "supported")?.size).toBe(7);
  });
});
