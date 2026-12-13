import { useState } from "react";
import { useMounts } from "../../api/hooks";

export interface FolderPickerProps {
  onPick: (path: string) => void;
  selectedPaths?: string[];
  disabled?: boolean;
}

export function FolderPicker({
  onPick,
  selectedPaths = [],
  disabled = false,
}: FolderPickerProps) {
  const [currentPath, setCurrentPath] = useState("");
  const mounts = useMounts(currentPath);

  const resolvedPath = mounts.data?.path ?? currentPath;
  const parentPath = resolvedPath.includes("/")
    ? resolvedPath.slice(0, resolvedPath.lastIndexOf("/"))
    : "";

  const isSelected = (p: string) => selectedPaths.includes(p);

  return (
    <div
      className="stack"
      style={{
        border: "1px solid var(--line)",
        borderRadius: 8,
        padding: 12,
        background: "var(--bg)",
      }}
    >
      <div className="row" style={{ justifyContent: "space-between" }}>
        <div className="row">
          <span className="mono" style={{ fontSize: 12.5 }}>
            /{resolvedPath}
          </span>
          {resolvedPath && (
            <button type="button" onClick={() => setCurrentPath(parentPath)}>
              Up
            </button>
          )}
        </div>
        <button
          type="button"
          className="primary"
          disabled={
            disabled || mounts.isPending || mounts.isError || !resolvedPath || isSelected(resolvedPath)
          }
          onClick={() => onPick(resolvedPath)}
        >
          Add this folder
        </button>
      </div>

      {mounts.isPending && <p className="muted">Loading folders…</p>}
      {mounts.isError && (
        <div className="alert-error" role="alert">
          {mounts.error instanceof Error ? mounts.error.message : "Could not list folders"}
        </div>
      )}
      {mounts.data && mounts.data.dirs.length === 0 && (
        <p className="muted" style={{ margin: 0 }}>
          No subdirectories here.
        </p>
      )}
      {mounts.data && mounts.data.dirs.length > 0 && (
        <ul
          style={{
            listStyle: "none",
            margin: 0,
            padding: 0,
            display: "flex",
            flexDirection: "column",
            gap: 4,
          }}
        >
          {mounts.data.dirs.map((d) => {
            const already = d.is_library || isSelected(d.path);
            return (
              <li
                key={d.path}
                className="row"
                style={{
                  justifyContent: "space-between",
                  padding: "6px 8px",
                  borderRadius: 6,
                  background: "var(--surface)",
                  border: "1px solid var(--line)",
                }}
              >
                <div className="row">
                  <button
                    type="button"
                    style={{ border: 0, background: "none", padding: 0, fontWeight: 500 }}
                    onClick={() => setCurrentPath(d.path)}
                  >
                    {d.name}
                  </button>
                  {already && <span className="badge badge-printed">Library</span>}
                  {d.inside_library && !already && (
                    <span className="badge badge-neutral">Inside library</span>
                  )}
                </div>
                <button
                  type="button"
                  disabled={disabled || already || Boolean(d.inside_library)}
                  onClick={() => onPick(d.path)}
                >
                  Select
                </button>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
