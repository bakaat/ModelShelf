import { useEffect, useRef, type ReactNode } from "react";

export interface OverlayProps {
  open: boolean;
  title: string;
  /** Position in a series, e.g. "3 / 12". */
  counter?: string;
  onClose: () => void;
  children: ReactNode;
}

// Full-window view on a native modal <dialog>. The parent owns `open`; ✕ and
// Escape go through onClose so the parent can keep history in step. Children
// mount only while open.
export function Overlay({ open, title, counter, onClose, children }: OverlayProps) {
  const ref = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    if (open && !dialog.open) dialog.showModal();
    if (!open && dialog.open) dialog.close();
  }, [open]);

  return (
    <dialog
      ref={ref}
      className="overlay"
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
      onClose={() => {
        // The browser closed it on its own (e.g. Chrome ignoring a repeated
        // cancel preventDefault): tell the parent, unless it closed it itself.
        if (open) onClose();
      }}
    >
      {open && (
        <>
          <div className="overlay-head">
            <span className="overlay-title" title={title}>
              {title}
            </span>
            {counter && <span className="overlay-counter">{counter}</span>}
            <button type="button" className="overlay-close" aria-label="Close" onClick={onClose}>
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
          <div className="overlay-body">{children}</div>
        </>
      )}
    </dialog>
  );
}
