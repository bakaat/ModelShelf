import { useEffect, useState } from "react";
import { useModels } from "../../api/hooks";
import type { ModelSummary } from "../../api/types";

export function formatFullModelPath(m: ModelSummary): string {
  return [m.library_label, m.folder, m.dir_name].filter(Boolean).join("/");
}

export function MigrateDialog({
  source,
  busy,
  error,
  onSelect,
  onCancel,
}: {
  source: ModelSummary;
  busy: boolean;
  error?: string | null;
  onSelect: (target: ModelSummary) => void;
  onCancel: () => void;
}) {
  const [search, setSearch] = useState("");
  const [debounced, setDebounced] = useState("");

  useEffect(() => {
    const h = window.setTimeout(() => setDebounced(search.trim()), 150);
    return () => window.clearTimeout(h);
  }, [search]);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !busy) {
        onCancel();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [busy, onCancel]);

  const models = useModels({
    q: debounced || undefined,
    status: "present",
    sort: "name",
    page: 1,
    per_page: 20,
  });

  const candidates = (models.data?.items ?? []).filter((m) => m.id !== source.id);

  return (
    <div
      className="dialog-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label={`Migrate data from ${source.name}`}
      onClick={(e) => {
        if (e.target === e.currentTarget && !busy) {
          onCancel();
        }
      }}
    >
      <div className="gate-card" style={{ maxWidth: 580, maxHeight: "80vh", overflow: "auto" }}>
        <div className="row" style={{ justifyContent: "space-between" }}>
          <h2 style={{ margin: 0, fontSize: 18 }}>Pick a model to migrate to</h2>
          <button type="button" onClick={onCancel} disabled={busy}>
            Cancel
          </button>
        </div>

        <p className="muted" style={{ margin: 0 }}>
          Move tags, printed history, and custom display name from{" "}
          <strong>{source.name}</strong> onto an existing present model.
        </p>

        {error && (
          <div className="alert-error" role="alert">
            {error}
          </div>
        )}

        <input
          type="search"
          className="input"
          placeholder="Search present models…"
          aria-label="Search target models"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          autoFocus
        />

        {models.isPending && <p className="muted">Searching models…</p>}
        {models.isError && (
          <div className="alert-error" role="alert">
            {models.error instanceof Error ? models.error.message : "Could not load models"}
          </div>
        )}
        {!models.isPending && !models.isError && candidates.length === 0 && (
          <p className="muted">No matching present models found.</p>
        )}

        {models.data && models.data.total > models.data.items.length && (
          <p className="muted" style={{ margin: 0, fontSize: 12 }}>
            Showing first {models.data.items.length} of {models.data.total} — type to filter.
          </p>
        )}

        <div className="stack" style={{ gap: 6 }}>
          {candidates.map((m) => (
            <div
              key={m.id}
              className="row"
              style={{
                justifyContent: "space-between",
                padding: "8px 10px",
                border: "1px solid var(--line)",
                borderRadius: 6,
              }}
            >
              <div className="stack" style={{ gap: 2, minWidth: 0 }}>
                <strong>{m.name}</strong>
                <span className="path">{formatFullModelPath(m)}</span>
              </div>
              <button
                type="button"
                className="primary"
                disabled={busy}
                onClick={() => onSelect(m)}
              >
                Migrate here
              </button>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
