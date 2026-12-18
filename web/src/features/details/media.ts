import type { FileInfo } from "../../api/types";
import { comparePaths } from "./paths";

/** Preview-box media: videos first, then images, each sorted by path. */
export function orderMedia(files: FileInfo[]): FileInfo[] {
  const byPath = (a: FileInfo, b: FileInfo) => comparePaths(a.rel_path, b.rel_path);
  return [
    ...files.filter((f) => f.kind === "video").sort(byPath),
    ...files.filter((f) => f.kind === "image").sort(byPath),
  ];
}
