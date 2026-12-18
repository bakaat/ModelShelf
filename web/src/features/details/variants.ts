import type { FileInfo } from "../../api/types";
import { comparePaths } from "./paths";

export interface FileGroup {
  /** null = files in the model root, or the only group left (no heading). */
  name: string | null;
  files: { file: FileInfo; label: string }[];
  /** Sum of file.size in the group. */
  size: number;
}

/**
 * Groups the non-media files of a model by variant: the first path segment
 * of rel_path. Root files come first, then variants in natural order. When
 * only one group is left it gets no heading and full-path labels, as in v0.1.
 */
export function groupFiles(files: FileInfo[]): FileGroup[] {
  const buckets = new Map<string | null, { file: FileInfo; label: string }[]>();
  for (const file of files) {
    if (file.kind === "image" || file.kind === "video") continue;
    const slash = file.rel_path.indexOf("/");
    const name = slash === -1 ? null : file.rel_path.slice(0, slash);
    const label = slash === -1 ? file.rel_path : file.rel_path.slice(slash + 1);
    const bucket = buckets.get(name) ?? [];
    bucket.push({ file, label });
    buckets.set(name, bucket);
  }

  const names = [...buckets.keys()].sort((a, b) =>
    a === null ? -1 : b === null ? 1 : comparePaths(a, b),
  );
  let groups: FileGroup[] = names.map((name) => {
    const rows = buckets.get(name)!;
    return {
      name,
      files: rows,
      size: rows.reduce((sum, r) => sum + r.file.size, 0),
    };
  });
  if (groups.length === 1) {
    groups = [
      { ...groups[0], name: null, files: groups[0].files.map((r) => ({ file: r.file, label: r.file.rel_path })) },
    ];
  }
  for (const g of groups) g.files.sort((a, b) => comparePaths(a.label, b.label));
  return groups;
}
