import { useEffect, useId, useRef, type ReactNode } from "react";

export interface FilterPanelProps {
  open: boolean;
  onClose: () => void;
  onClear: () => void;
  total: number | undefined;
  children: ReactNode;
}

function showLabel(total: number | undefined): string {
  if (total === undefined) return "Show models";
  return total === 1 ? "Show 1 model" : `Show ${total} models`;
}

// Mobile slide-over for the filters, on a native modal <dialog>. The parent
// owns `open`; every way of closing (✕, Show, backdrop, Escape, Android back)
// goes through onClose so the parent can keep history in step.
export function FilterPanel({ open, onClose, onClear, total, children }: FilterPanelProps) {
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();

  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    if (open && !dialog.open) dialog.showModal();
    if (!open && dialog.open) dialog.close();
  }, [open]);

  return (
    <dialog
      ref={ref}
      id="filter-panel"
      className="filter-panel"
      aria-labelledby={titleId}
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
      onClose={() => {
        // The browser closed it on its own (e.g. Chrome ignoring a repeated
        // cancel preventDefault): tell the parent, unless it closed it itself.
        if (open) onClose();
      }}
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="filter-panel-head">
        <h2 id={titleId}>Filters</h2>
        <button
          type="button"
          className="filter-panel-close"
          aria-label="Close filters"
          onClick={onClose}
        >
          <svg
            width="20"
            height="20"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2"
            strokeLinecap="round"
            aria-hidden="true"
          >
            <path d="M6 6l12 12M18 6L6 18" />
          </svg>
        </button>
      </div>
      <div className="filter-panel-body">{children}</div>
      <div className="filter-panel-foot">
        <button type="button" onClick={onClear}>
          Clear all
        </button>
        <button type="button" className="primary" onClick={onClose}>
          {showLabel(total)}
        </button>
      </div>
    </dialog>
  );
}
