import { useState } from "react";
import { ApiError } from "../../api/client";
import {
  useAddLibrary,
  useDeleteLibraryData,
  useLibraries,
  useRefreshAfterScan,
  useRemoveLibrary,
  useRenameLibrary,
  useScanLibrary,
} from "../../api/hooks";
import type { DeleteCounts, Library } from "../../api/types";
import { formatBytes } from "../../ui/format";
import { FolderPicker } from "./FolderPicker";

export interface WizardLibrary {
  path: string;
  label: string;
}

export interface LibraryManagerProps {
  mode: "wizard" | "settings";
  wizardLibraries?: WizardLibrary[];
  // Upgrade setup: libraries that already exist; shown, never removable here.
  existingLibraries?: Library[];
  onWizardChange?: (libs: WizardLibrary[]) => void;
}

function defaultLabelFor(path: string): string {
  const parts = path.split("/").filter(Boolean);
  return parts[parts.length - 1] ?? path;
}

function pathsOverlap(a: string, b: string): boolean {
  return a === b || a.startsWith(`${b}/`) || b.startsWith(`${a}/`);
}

/** "42 models · 18.3 GB"; the size is left out when unknown. */
function modelsAndSize(models: number, size: number | undefined): string {
  return size === undefined ? `${models} models` : `${models} models · ${formatBytes(size)}`;
}

export function formatLibraryError(err: unknown): string {
  if (err instanceof ApiError && err.status === 409 && err.data?.overlaps) {
    const ov = err.data.overlaps as { label?: string; path?: string };
    return `This folder overlaps the library “${ov.label || ov.path || ""}”.`;
  }
  return err instanceof Error ? err.message : "Operation failed";
}

export function LibraryManager({
  mode,
  wizardLibraries = [],
  existingLibraries = [],
  onWizardChange,
}: LibraryManagerProps) {
  const [showPicker, setShowPicker] = useState(mode === "wizard");
  const [error, setError] = useState<string | null>(null);
  const [editingId, setEditingId] = useState<number | null>(null);
  const [editLabel, setEditLabel] = useState("");
  const [pendingDelete, setPendingDelete] = useState<{
    lib: Library;
    counts: DeleteCounts;
  } | null>(null);

  const librariesQuery = useLibraries(mode === "settings");
  const addLibrary = useAddLibrary();
  const renameLibrary = useRenameLibrary();
  const removeLibrary = useRemoveLibrary();
  const deleteLibraryData = useDeleteLibraryData();
  const scanLibrary = useScanLibrary();
  // Settings has no TopBar, so counts and sizes are refreshed from here.
  useRefreshAfterScan(undefined, mode === "settings");

  if (mode === "wizard") {
    const handleWizardPick = (path: string) => {
      setError(null);
      const conflict = [
        ...existingLibraries.map((l) => ({ path: l.rel_path, label: l.label })),
        ...wizardLibraries,
      ].find((l) => pathsOverlap(l.path, path));
      if (conflict) {
        setError(`This folder overlaps the library “${conflict.label || conflict.path}”.`);
        return;
      }
      onWizardChange?.([...wizardLibraries, { path, label: defaultLabelFor(path) }]);
    };

    return (
      <div className="stack">
        {error && (
          <div className="alert-error" role="alert">
            {error}
          </div>
        )}
        <FolderPicker
          onPick={handleWizardPick}
          selectedPaths={[
            ...existingLibraries.map((l) => l.rel_path),
            ...wizardLibraries.map((l) => l.path),
          ]}
        />
        {existingLibraries.length > 0 && (
          <div className="stack" style={{ gap: 8 }}>
            <strong>Existing libraries ({existingLibraries.length})</strong>
            {existingLibraries.map((lib) => (
              <div
                key={lib.id}
                className="stack"
                style={{
                  gap: 2,
                  padding: "8px 10px",
                  border: "1px solid var(--line)",
                  borderRadius: 6,
                }}
              >
                <span>{lib.label || lib.rel_path}</span>
                <span className="mono muted" style={{ fontSize: 12 }}>
                  /{lib.rel_path} · {lib.model_count} models
                </span>
              </div>
            ))}
          </div>
        )}
        {wizardLibraries.length > 0 && (
          <div className="stack" style={{ gap: 8 }}>
            <strong>Selected libraries ({wizardLibraries.length})</strong>
            {wizardLibraries.map((lib, idx) => (
              <div
                key={lib.path}
                className="row"
                style={{
                  justifyContent: "space-between",
                  padding: "8px 10px",
                  border: "1px solid var(--line)",
                  borderRadius: 6,
                }}
              >
                <div className="stack" style={{ gap: 4, flex: 1 }}>
                  <span className="mono" style={{ fontSize: 12 }}>
                    /{lib.path}
                  </span>
                  <input
                    type="text"
                    className="input"
                    aria-label={`Label for ${lib.path}`}
                    value={lib.label}
                    onChange={(e) => {
                      const next = wizardLibraries.map((item, i) =>
                        i === idx ? { ...item, label: e.target.value } : item
                      );
                      onWizardChange?.(next);
                    }}
                  />
                </div>
                <button
                  type="button"
                  onClick={() =>
                    onWizardChange?.(wizardLibraries.filter((item) => item.path !== lib.path))
                  }
                >
                  Remove
                </button>
              </div>
            ))}
          </div>
        )}
      </div>
    );
  }

  const allLibs = librariesQuery.data ?? [];
  const activeLibs = allLibs.filter((l) => l.state === "active");
  const sizesKnown = activeLibs.length > 0 && activeLibs.every((l) => l.total_size !== undefined);
  const removedLibs = allLibs.filter((l) => l.state === "removed");

  const handleAdd = async (path: string) => {
    setError(null);
    try {
      await addLibrary.mutateAsync({ path, label: defaultLabelFor(path) });
      setShowPicker(false);
    } catch (err) {
      setError(formatLibraryError(err));
    }
  };

  const handleRemove = async (id: number) => {
    setError(null);
    try {
      await removeLibrary.mutateAsync(id);
    } catch (err) {
      setError(formatLibraryError(err));
    }
  };

  const handleRequestDeleteData = async (lib: Library) => {
    setError(null);
    try {
      await deleteLibraryData.mutateAsync({ id: lib.id });
    } catch (err) {
      if (err instanceof ApiError && err.status === 400 && err.data?.counts) {
        setPendingDelete({ lib, counts: err.data.counts as DeleteCounts });
        return;
      }
      setError(formatLibraryError(err));
    }
  };

  const handleConfirmDelete = async () => {
    if (!pendingDelete) return;
    setError(null);
    try {
      await deleteLibraryData.mutateAsync({
        id: pendingDelete.lib.id,
        confirm: pendingDelete.counts.models,
      });
      setPendingDelete(null);
    } catch (err) {
      if (err instanceof ApiError && err.status === 400 && err.data?.counts) {
        setPendingDelete({ lib: pendingDelete.lib, counts: err.data.counts as DeleteCounts });
        return;
      }
      setError(formatLibraryError(err));
    }
  };

  const handleReAdd = async (lib: Library) => {
    setError(null);
    try {
      await addLibrary.mutateAsync({ path: lib.rel_path, label: lib.label });
    } catch (err) {
      setError(formatLibraryError(err));
    }
  };

  const handleSaveRename = async (id: number) => {
    setError(null);
    try {
      await renameLibrary.mutateAsync({ id, label: editLabel });
      setEditingId(null);
    } catch (err) {
      setError(formatLibraryError(err));
    }
  };

  return (
    <div className="stack">
      <div className="row" style={{ justifyContent: "space-between" }}>
        <h2 style={{ margin: 0, fontSize: 16 }}>Libraries</h2>
        <button type="button" className="primary" onClick={() => setShowPicker((v) => !v)}>
          {showPicker ? "Close folder picker" : "Add folder"}
        </button>
      </div>

      {sizesKnown && (
        <span className="mono muted" style={{ fontSize: 12 }}>
          {`Whole collection: ${modelsAndSize(
            activeLibs.reduce((n, l) => n + l.model_count, 0),
            activeLibs.reduce((n, l) => n + (l.total_size ?? 0), 0)
          )}`}
        </span>
      )}

      {error && (
        <div className="alert-error" role="alert">
          {error}
        </div>
      )}

      {showPicker && (
        <FolderPicker
          onPick={(p) => void handleAdd(p)}
          selectedPaths={activeLibs.map((l) => l.rel_path)}
          disabled={addLibrary.isPending}
        />
      )}

      {pendingDelete && (
        <div className="alert-warn stack" role="alertdialog" aria-label="Confirm library data deletion">
          <strong>
            {pendingDelete.lib.label || pendingDelete.lib.rel_path}: Delete{" "}
            {pendingDelete.counts.models} models, their tag links and{" "}
            {pendingDelete.counts.prints} printed records?
          </strong>
          <span>
            Files on disk are never touched. Global tags remain available for other models.
          </span>
          <div className="row">
            <button
              type="button"
              className="danger"
              disabled={deleteLibraryData.isPending}
              onClick={() => void handleConfirmDelete()}
            >
              Confirm delete
            </button>
            <button type="button" onClick={() => setPendingDelete(null)}>
              Cancel
            </button>
          </div>
        </div>
      )}

      {librariesQuery.isPending && <p className="muted">Loading libraries…</p>}
      {librariesQuery.isError && (
        <div className="alert-error" role="alert">
          {formatLibraryError(librariesQuery.error)}
        </div>
      )}
      {!librariesQuery.isPending && !librariesQuery.isError && activeLibs.length === 0 && (
        <p className="muted">No active libraries yet. Add a folder to begin scanning.</p>
      )}

      {activeLibs.map((lib) => (
        <div
          key={lib.id}
          className="stack"
          style={{
            padding: 12,
            border: "1px solid var(--line)",
            borderRadius: 8,
            background: "var(--surface)",
            gap: 8,
          }}
        >
          <div className="row" style={{ justifyContent: "space-between" }}>
            <div className="row">
              {editingId === lib.id ? (
                <>
                  <input
                    type="text"
                    className="input"
                    value={editLabel}
                    onChange={(e) => setEditLabel(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter") void handleSaveRename(lib.id);
                      if (e.key === "Escape") setEditingId(null);
                    }}
                    aria-label="Library label"
                  />
                  <button
                    type="button"
                    className="primary"
                    disabled={renameLibrary.isPending}
                    onClick={() => void handleSaveRename(lib.id)}
                  >
                    Save
                  </button>
                  <button type="button" onClick={() => setEditingId(null)}>
                    Cancel
                  </button>
                </>
              ) : (
                <>
                  <strong>{lib.label || lib.rel_path}</strong>
                  <button
                    type="button"
                    onClick={() => {
                      setEditingId(lib.id);
                      setEditLabel(lib.label);
                    }}
                  >
                    Rename
                  </button>
                </>
              )}
              <span
                className={`badge ${
                  lib.last_status === "unreachable"
                    ? "badge-missing"
                    : lib.last_status === "ok"
                      ? "badge-printed"
                      : "badge-neutral"
                }`}
              >
                {lib.last_status}
              </span>
            </div>
            <span className="mono muted" style={{ fontSize: 12 }}>
              {modelsAndSize(lib.model_count, lib.total_size)}
            </span>
          </div>

          <div className="row muted" style={{ fontSize: 12, justifyContent: "space-between" }}>
            <span className="mono">{lib.path}</span>
            <span className="mono">
              {lib.last_scan_at
                ? `Last scan: ${new Date(lib.last_scan_at).toLocaleString()}`
                : "Never scanned"}
            </span>
          </div>

          <div className="row">
            <button
              type="button"
              disabled={scanLibrary.isPending}
              onClick={() => {
                setError(null);
                void scanLibrary
                  .mutateAsync(lib.id)
                  .catch((e) => setError(formatLibraryError(e)));
              }}
            >
              Scan now
            </button>
            <button
              type="button"
              disabled={removeLibrary.isPending}
              onClick={() => void handleRemove(lib.id)}
            >
              Remove
            </button>
            <button
              type="button"
              className="danger"
              disabled={deleteLibraryData.isPending}
              onClick={() => void handleRequestDeleteData(lib)}
            >
              Remove and delete data
            </button>
          </div>
        </div>
      ))}

      {removedLibs.length > 0 && (
        <div className="stack" style={{ marginTop: 8 }}>
          <h3 style={{ margin: 0, fontSize: 14, color: "var(--muted)" }}>Removed</h3>
          {removedLibs.map((lib) => (
            <div
              key={lib.id}
              className="row"
              style={{
                justifyContent: "space-between",
                padding: 10,
                border: "1px dashed var(--line)",
                borderRadius: 8,
              }}
            >
              <div className="stack" style={{ gap: 2 }}>
                <strong>{lib.label || lib.rel_path}</strong>
                <span className="mono muted" style={{ fontSize: 12 }}>
                  {lib.path} · {lib.model_count} saved models
                </span>
              </div>
              <div className="row">
                <button
                  type="button"
                  disabled={addLibrary.isPending}
                  onClick={() => void handleReAdd(lib)}
                >
                  Re-add
                </button>
                <button
                  type="button"
                  className="danger"
                  disabled={deleteLibraryData.isPending}
                  onClick={() => void handleRequestDeleteData(lib)}
                >
                  Delete data
                </button>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
