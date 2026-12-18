import type { FileInfo } from "../../api/types";
import { comparePaths } from "./paths";

export interface FolderEntry {
  name: string;
  /** Slash-separated path relative to the model root. */
  path: string;
  /** Model files anywhere under this folder. */
  fileCount: number;
  size: number;
}

export interface FolderView {
  folders: FolderEntry[];
  files: FileInfo[];
}

/** Model files are everything except images and videos (those live in the gallery). */
export function isModelFile(f: FileInfo): boolean {
  return f.kind !== "image" && f.kind !== "video";
}

/** "a/b" → "a", "a" → "" (the model root). */
export function parentFolder(folder: string): string {
  const slash = folder.lastIndexOf("/");
  return slash === -1 ? "" : folder.slice(0, slash);
}

/**
 * The model files directly in folder ("" = model root) and its subfolders,
 * in natural order. Folders holding no model files are left out.
 */
export function listFolder(files: FileInfo[], folder: string): FolderView {
  const prefix = folder === "" ? "" : folder + "/";
  const direct: FileInfo[] = [];
  const sub = new Map<string, FolderEntry>();
  for (const f of files) {
    if (!isModelFile(f) || !f.rel_path.startsWith(prefix)) continue;
    const rest = f.rel_path.slice(prefix.length);
    const slash = rest.indexOf("/");
    if (slash === -1) {
      direct.push(f);
      continue;
    }
    const name = rest.slice(0, slash);
    const entry = sub.get(name) ?? { name, path: prefix + name, fileCount: 0, size: 0 };
    entry.fileCount += 1;
    entry.size += f.size;
    sub.set(name, entry);
  }
  direct.sort((a, b) => comparePaths(a.rel_path, b.rel_path));
  const folders = [...sub.values()].sort((a, b) => comparePaths(a.name, b.name));
  return { folders, files: direct };
}
