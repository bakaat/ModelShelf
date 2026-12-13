import { useState } from "react";
import { useMarkPrinted, useUnmarkPrinted } from "../../api/hooks";
import type { PrintedBy } from "../../api/types";
import { formatIsoDate } from "../../ui/format";

const CURRENT_USER = "Local";

export function PrintedSection({
  modelId,
  printedBy,
}: {
  modelId: number;
  printedBy: PrintedBy[];
}) {
  const markPrinted = useMarkPrinted(modelId);
  const unmarkPrinted = useUnmarkPrinted(modelId);
  const [error, setError] = useState<string | null>(null);

  const myRecord = printedBy.find((p) => p.user === CURRENT_USER);
  const busy = markPrinted.isPending || unmarkPrinted.isPending;

  const handleToggle = async () => {
    setError(null);
    try {
      if (myRecord) {
        await unmarkPrinted.mutateAsync();
      } else {
        await markPrinted.mutateAsync(undefined);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not update printed status");
    }
  };

  const handleDateChange = async (dateStr: string) => {
    if (!/^\d{4}-\d{2}-\d{2}$/.test(dateStr)) return;
    setError(null);
    try {
      await markPrinted.mutateAsync(`${dateStr}T00:00:00Z`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not update printed date");
    }
  };

  return (
    <div className="stack" style={{ gap: 8 }}>
      <h3 className="section-h">Printed</h3>
      {error && (
        <div className="alert-error" role="alert">
          {error}
        </div>
      )}
      <div className="row">
        <button
          type="button"
          className={myRecord ? "" : "primary"}
          disabled={busy}
          onClick={() => void handleToggle()}
        >
          {myRecord ? "Unmark printed" : "Mark as printed"}
        </button>
        {myRecord && (
          <label className="row" style={{ gap: 6, fontSize: 12 }}>
            <span className="muted">Date</span>
            <input
              type="date"
              className="input mono"
              aria-label="Printed date"
              value={formatIsoDate(myRecord.printed_at)}
              disabled={busy}
              onChange={(e) => void handleDateChange(e.target.value)}
            />
          </label>
        )}
      </div>
      {printedBy.length > 0 ? (
        <ul style={{ listStyle: "none", margin: 0, padding: 0 }} className="stack">
          {printedBy.map((p) => (
            <li key={p.user} className="row" style={{ gap: 8, fontSize: 13 }}>
              <span className="badge badge-printed">{p.user}</span>
              <span className="mono muted">{formatIsoDate(p.printed_at)}</span>
            </li>
          ))}
        </ul>
      ) : (
        <p className="muted" style={{ margin: 0, fontSize: 13 }}>
          Not printed yet.
        </p>
      )}
    </div>
  );
}
