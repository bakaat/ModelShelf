export interface BulkBarProps {
  selectedCount: number;
  suggestionCount: number;
  progress: { done: number; total: number } | null;
  confirmingRemove: boolean;
  disabled: boolean;
  onAccept(): void;
  onDismiss(): void;
  onRemove(): void;
  onConfirmRemove(): void;
  onCancelRemove(): void;
  onClear(): void;
}

function plural(n: number, one: string, many: string): string {
  return `${n} ${n === 1 ? one : many}`;
}

export function BulkBar(props: BulkBarProps) {
  const { selectedCount: n, suggestionCount: k, progress, disabled } = props;

  let body;
  if (progress) {
    body = (
      <span className="muted" aria-live="polite">
        Working… {progress.done} of {progress.total}
      </span>
    );
  } else if (props.confirmingRemove) {
    body = (
      <>
        <span>
          Remove {plural(n, "record", "records")}? {n === 1 ? "Its" : "Their"} tags and print
          history are deleted.
        </span>
        <button type="button" className="danger" disabled={disabled} onClick={props.onConfirmRemove}>
          Yes, remove
        </button>
        <button type="button" disabled={disabled} onClick={props.onCancelRemove}>
          Cancel
        </button>
      </>
    );
  } else {
    body = (
      <>
        <button type="button" className="primary" disabled={disabled || k === 0} onClick={props.onAccept}>
          Accept {plural(k, "rename", "renames")}
        </button>
        <button type="button" disabled={disabled || k === 0} onClick={props.onDismiss}>
          Dismiss {plural(k, "suggestion", "suggestions")}
        </button>
        <button type="button" className="danger" disabled={disabled} onClick={props.onRemove}>
          Remove {plural(n, "record", "records")}
        </button>
        <button type="button" disabled={disabled} onClick={props.onClear}>
          Clear
        </button>
      </>
    );
  }

  return (
    <div className="bulk-bar" role="region" aria-label="Bulk actions">
      <strong>{n} selected</strong>
      {body}
    </div>
  );
}
