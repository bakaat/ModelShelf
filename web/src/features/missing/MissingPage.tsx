import { Brand } from "../../ui/Brand";
import { AccountControl } from "../auth/AccountControl";
import { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import {
  useDeleteMissing,
  useDismissMissing,
  useMigrateMissing,
  useMissing,
  useSession,
} from "../../api/hooks";
import type { MissingItem, ModelSummary } from "../../api/types";
import { formatIsoDate } from "../../ui/format";
import { PrintedPill } from "../list/PrintedPill";
import { BulkBar } from "./BulkBar";
import { type BulkAction, useBulkMissing } from "./useBulkMissing";
import { formatFullModelPath, MigrateDialog } from "./MigrateDialog";

export function MissingPage() {
  const isAdmin = useSession().data?.user?.is_admin === true;
  const missingQuery = useMissing();
  const migrate = useMigrateMissing();
  const dismiss = useDismissMissing();
  const remove = useDeleteMissing();
  const bulk = useBulkMissing();

  const [pickingFor, setPickingFor] = useState<ModelSummary | null>(null);
  const [dialogError, setDialogError] = useState<string | null>(null);
  const [confirmRemoveId, setConfirmRemoveId] = useState<number | null>(null);
  const [keptIds, setKeptIds] = useState<Record<number, boolean>>({});
  const [error, setError] = useState<string | null>(null);
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [confirmingBulkRemove, setConfirmingBulkRemove] = useState(false);
  const selectAllRef = useRef<HTMLInputElement>(null);

  const items = missingQuery.data ?? [];
  const busy =
    migrate.isPending || dismiss.isPending || remove.isPending || bulk.progress !== null;
  // Counts derive from the current list, so ids that left it never count.
  const ticked = items.filter((it) => selected.has(it.model.id));
  const tickedWithSuggestion = ticked.filter((it) => it.suggestion);
  const allTicked = items.length > 0 && ticked.length === items.length;

  // Drop ticked ids that left the list, so a model that goes missing again
  // comes back unticked (adjusting state during render, not in an effect).
  const [seenData, setSeenData] = useState(missingQuery.data);
  if (missingQuery.data !== seenData) {
    setSeenData(missingQuery.data);
    const present = new Set(items.map((it) => it.model.id));
    const kept = [...selected].filter((id) => present.has(id));
    if (kept.length !== selected.size) setSelected(new Set(kept));
  }

  // A bulk remove confirm only lives while the bar is shown.
  if (confirmingBulkRemove && ticked.length === 0) {
    setConfirmingBulkRemove(false);
  }

  useEffect(() => {
    if (selectAllRef.current) {
      selectAllRef.current.indeterminate = ticked.length > 0 && !allTicked;
    }
  });

  const toggle = (id: number) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(id)) {
        next.delete(id);
      } else {
        next.add(id);
      }
      return next;
    });
  };

  const runBulkAction = async (action: BulkAction, list: MissingItem[]) => {
    setError(null);
    const result = await bulk.run(action, list);
    setConfirmingBulkRemove(false);
    setSelected((prev) => {
      const next = new Set(prev);
      for (const id of result.succeeded) next.delete(id);
      return next;
    });
    if (result.failed.length > 0) {
      const total = result.failed.length + result.succeeded.length;
      setError(`${result.failed.length} of ${total} failed: ${result.firstError}`);
    }
  };

  const toggleAll = () => {
    setSelected(allTicked ? new Set() : new Set(items.map((it) => it.model.id)));
  };

  const handleMigrate = async (missingId: number, targetId: number, inDialog = false) => {
    if (inDialog) {
      setDialogError(null);
    } else {
      setError(null);
    }
    try {
      await migrate.mutateAsync({ missingId, targetId });
      setPickingFor(null);
      setDialogError(null);
    } catch (err) {
      const msg = err instanceof Error ? err.message : "Migration failed";
      if (inDialog) {
        setDialogError(msg);
      } else {
        setError(msg);
      }
    }
  };

  const handleDismiss = async (missingId: number, candidateId: number) => {
    setError(null);
    try {
      await dismiss.mutateAsync({ missingId, candidateId });
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not dismiss suggestion");
    }
  };

  const handleDelete = async (missingId: number) => {
    setError(null);
    try {
      await remove.mutateAsync(missingId);
      setConfirmRemoveId(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not remove record");
    }
  };

  const renderSuggestionCard = (item: MissingItem) => {
    const s = item.suggestion!;
    return (
      <div key={item.model.id} className="pair">
        <div className="side-box old">
          <div className="row" style={{ justifyContent: "space-between" }}>
            <span className="badge" style={{ background: "var(--surface)", color: "var(--warn)" }}>
              Missing
            </span>
            <span className="mono muted" style={{ fontSize: 11.5 }}>
              since {formatIsoDate(item.missing_since)}
            </span>
          </div>
          <b>{item.model.name}</b>
          <span className="path">{formatFullModelPath(item.model)}</span>
          <div className="row">
            <PrintedPill printedBy={item.model.printed_by} />
            {item.model.tags.map((t) => (
              <span key={t} className="chip-static">
                {t}
              </span>
            ))}
          </div>
        </div>

        <div className="arrow" aria-hidden="true">
          →
        </div>

        <div className="side-box new">
          <div className="row" style={{ justifyContent: "space-between" }}>
            <span className="badge badge-printed">Possible rename</span>
            <span className="mono" style={{ fontSize: 12 }}>
              {s.matched} of {s.total} files match
            </span>
          </div>
          <b>
            <Link to={`/models/${s.model.id}`} style={{ color: "inherit" }}>
              {s.model.name}
            </Link>
          </b>
          <span className="path">{formatFullModelPath(s.model)}</span>
        </div>

        {isAdmin && (
          <div className="acts">
            <button
              type="button"
              className="primary"
              disabled={busy}
              onClick={() => void handleMigrate(item.model.id, s.model.id, false)}
            >
              Yes, it was renamed — move tags &amp; printed
            </button>
            <button
              type="button"
              disabled={busy}
              onClick={() => void handleDismiss(item.model.id, s.model.id)}
            >
              Not the same model
            </button>
          </div>
        )}
      </div>
    );
  };

  const renderOrphanCard = (item: MissingItem) => {
    const confirming = confirmRemoveId === item.model.id;
    const kept = Boolean(keptIds[item.model.id]);
    return (
      <div key={item.model.id} className="orphan">
        <div className="stack" style={{ gap: 4, minWidth: 0 }}>
          <div className="row">
            <strong>{item.model.name}</strong>
            <span className="badge badge-missing">Missing</span>
            <span className="mono muted" style={{ fontSize: 12 }}>
              since {formatIsoDate(item.missing_since)}
            </span>
            {kept && <span className="badge badge-neutral">Kept as missing</span>}
          </div>
          <span className="path">{formatFullModelPath(item.model)}</span>
          <div className="row">
            <PrintedPill printedBy={item.model.printed_by} />
            {item.model.tags.map((t) => (
              <span key={t} className="chip-static">
                {t}
              </span>
            ))}
          </div>
        </div>

        {isAdmin && (
          <div className="row">
            <button
              type="button"
              disabled={busy}
              onClick={() => {
                setConfirmRemoveId(null);
                setDialogError(null);
                setPickingFor(item.model);
              }}
            >
              Pick a model to migrate to…
            </button>
            <button
              type="button"
              disabled={busy}
              onClick={() => {
                setConfirmRemoveId(null);
                setKeptIds((prev) => ({ ...prev, [item.model.id]: true }));
              }}
            >
              Keep as missing
            </button>
            {confirming ? (
              <>
                <button
                  type="button"
                  className="danger"
                  disabled={busy}
                  onClick={() => void handleDelete(item.model.id)}
                >
                  Confirm remove
                </button>
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => setConfirmRemoveId(null)}
                >
                  Cancel
                </button>
              </>
            ) : (
              <button
                type="button"
                className="danger"
                disabled={busy}
                onClick={() => {
                  setConfirmingBulkRemove(false);
                  setConfirmRemoveId(item.model.id);
                }}
              >
                Remove record
              </button>
            )}
          </div>
        )}
      </div>
    );
  };

  return (
    <div className="app-shell">
      <div className="app-frame">
        <header className="topbar" style={{ justifyContent: "space-between" }}>
          <div className="row" style={{ gap: 12 }}>
            <Brand />
            <span className="muted">/ Missing models</span>
          </div>
          <div className="row">
            <Link to="/" style={{ fontSize: 13 }}>
              Catalogue
            </Link>
            <AccountControl />
          </div>
        </header>

        <main className="main-pane">
          <h1 style={{ margin: 0, font: "600 20px var(--f-display)" }}>Missing models</h1>
          <p className="muted" style={{ margin: 0 }}>
            These folders were not found during the latest scan. If you renamed or moved a folder,
            migrate its tags, printed history, and custom name onto the new model.
          </p>

          {error && (
            <div className="alert-error" role="alert">
              {error}
            </div>
          )}

          {missingQuery.isPending && <p className="muted">Loading missing models…</p>}
          {missingQuery.isError && (
            <div className="alert-error" role="alert">
              {missingQuery.error instanceof Error
                ? missingQuery.error.message
                : "Could not load missing models"}
            </div>
          )}

          {!missingQuery.isPending && !missingQuery.isError && items.length === 0 && (
            <div className="empty-state stack">
              <p style={{ margin: 0 }}>No missing models.</p>
              <Link to="/">Back to catalogue</Link>
            </div>
          )}

          {items.length > 0 && isAdmin && (
            <label className="row select-all">
              <input
                ref={selectAllRef}
                type="checkbox"
                checked={allTicked}
                disabled={busy}
                onChange={toggleAll}
              />
              Select all ({items.length})
            </label>
          )}

          {isAdmin && ticked.length > 0 && (
            <BulkBar
              selectedCount={ticked.length}
              suggestionCount={tickedWithSuggestion.length}
              progress={bulk.progress}
              confirmingRemove={confirmingBulkRemove}
              disabled={busy}
              onAccept={() => void runBulkAction("accept", tickedWithSuggestion)}
              onDismiss={() => void runBulkAction("dismiss", tickedWithSuggestion)}
              onRemove={() => {
                setConfirmRemoveId(null);
                setConfirmingBulkRemove(true);
              }}
              onConfirmRemove={() => void runBulkAction("remove", ticked)}
              onCancelRemove={() => setConfirmingBulkRemove(false)}
              onClear={() => {
                setConfirmingBulkRemove(false);
                setSelected(new Set());
              }}
            />
          )}

          {items.length > 0 && (
            <div className="stack">
              {items.map((item) => {
                const card = item.suggestion ? renderSuggestionCard(item) : renderOrphanCard(item);
                if (!isAdmin) return card;
                return (
                  <div key={item.model.id} className="select-row">
                    <input
                      type="checkbox"
                      aria-label={`Select ${item.model.name}`}
                      checked={selected.has(item.model.id)}
                      disabled={busy}
                      onChange={() => toggle(item.model.id)}
                    />
                    {card}
                  </div>
                );
              })}
            </div>
          )}
        </main>
      </div>

      {pickingFor && (
        <MigrateDialog
          source={pickingFor}
          busy={migrate.isPending}
          error={dialogError}
          onSelect={(target) => void handleMigrate(pickingFor.id, target.id, true)}
          onCancel={() => {
            setDialogError(null);
            setPickingFor(null);
          }}
        />
      )}
    </div>
  );
}
