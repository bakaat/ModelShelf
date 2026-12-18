import type { FileInfo } from "../../api/types";
import { comparePaths } from "./paths";

/**
 * Preview-box media: videos, then the cover image, then the other images,
 * each group sorted by path.
 */
export function orderMedia(files: FileInfo[], coverFileId: number | null): FileInfo[] {
  const byPath = (a: FileInfo, b: FileInfo) => comparePaths(a.rel_path, b.rel_path);
  const images = files.filter((f) => f.kind === "image").sort(byPath);
  const cover = images.filter((f) => f.id === coverFileId);
  return [
    ...files.filter((f) => f.kind === "video").sort(byPath),
    ...cover,
    ...images.filter((f) => f.id !== coverFileId),
  ];
}
