/** Natural, case-insensitive path order: "img2" before "img10". */
export function comparePaths(a: string, b: string): number {
  return a.localeCompare(b, undefined, { numeric: true, sensitivity: "base" });
}
