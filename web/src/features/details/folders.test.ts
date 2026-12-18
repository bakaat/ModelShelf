import { describe, expect, it } from "vitest";
import type { FileInfo } from "../../api/types";
import { isModelFile, listFolder, parentFolder } from "./folders";
import { comparePaths } from "./paths";

let nextId = 1;
function file(rel_path: string, kind: FileInfo["kind"] = "model", size = 1): FileInfo {
  return { id: nextId++, rel_path, kind, size, mtime: "2026-12-18T10:00:00Z", previewable: true };
}

const files: FileInfo[] = [
  file("b.stl"),
  file("a10.stl"),
  file("a2.stl"),
  file("cover.png", "image"),
  file("parts/wing.stl", "model", 10),
  file("parts/inner/tail.stl", "model", 5),
  file("parts/photo.jpg", "image", 100),
  file("renders/r.png", "image"),
  file("renders/clip.mp4", "video"),
  file("Part 10/x.stl"),
  file("Part 2/y.stl"),
];

describe("listFolder", () => {
  it("lists root model files and subfolders, hiding media-only folders", () => {
    const view = listFolder(files, "");
    expect(view.files.map((f) => f.rel_path)).toEqual(["a2.stl", "a10.stl", "b.stl"]);
    expect(view.folders.map((f) => f.name)).toEqual(["Part 2", "Part 10", "parts"].sort(comparePaths));
    expect(view.folders.find((f) => f.name === "parts")).toEqual({
      name: "parts",
      path: "parts",
      fileCount: 2,
      size: 15,
    });
    expect(view.folders.some((f) => f.name === "renders")).toBe(false);
  });

  it("lists a nested folder", () => {
    const view = listFolder(files, "parts");
    expect(view.files.map((f) => f.rel_path)).toEqual(["parts/wing.stl"]);
    expect(view.folders).toEqual([{ name: "inner", path: "parts/inner", fileCount: 1, size: 5 }]);
  });

  it("returns an empty view for an unknown folder", () => {
    expect(listFolder(files, "missing")).toEqual({ folders: [], files: [] });
  });
});

describe("parentFolder", () => {
  it("drops the last segment", () => {
    expect(parentFolder("parts/inner")).toBe("parts");
    expect(parentFolder("parts")).toBe("");
  });
});

describe("isModelFile", () => {
  it("excludes images and videos only", () => {
    expect(isModelFile(file("a.png", "image"))).toBe(false);
    expect(isModelFile(file("a.mp4", "video"))).toBe(false);
    expect(isModelFile(file("a.zip", "archive"))).toBe(true);
    expect(isModelFile(file("a.pdf", "other"))).toBe(true);
  });
});
