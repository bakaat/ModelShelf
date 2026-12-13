export type MeshKind = "stl" | "obj";

export function meshKindFor(relPath: string): MeshKind | null {
  const lower = relPath.toLowerCase();
  if (lower.endsWith(".stl")) return "stl";
  if (lower.endsWith(".obj")) return "obj";
  return null;
}
