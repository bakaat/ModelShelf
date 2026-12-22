import { useCallback, useEffect, useRef, useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";

export type OverlayTarget = { kind: "media" } | { kind: "mesh"; fileId: number };

function overlayOf(state: unknown): OverlayTarget | null {
  return (state as { overlay?: OverlayTarget } | null)?.overlay ?? null;
}

// What the full-screen overlay shows lives on the history entry: opening
// pushes one entry and every way of closing goes back over it. So browser Back
// closes the overlay, and no duplicate entry is left for "Back to catalogue".
export function useOverlay() {
  const location = useLocation();
  const navigate = useNavigate();
  // An entry that already carries the flag on mount is a reload: never open it.
  const [staleKey] = useState(() => (overlayOf(location.state) ? location.key : null));
  const target = location.key === staleKey ? null : overlayOf(location.state);

  // Back lands asynchronously; a second close before that must not go further.
  const closing = useRef(false);
  useEffect(() => {
    closing.current = false;
  }, [location.key]);

  const dropped = useRef(false);
  useEffect(() => {
    if (staleKey === null || dropped.current) return;
    dropped.current = true;
    navigate(-1);
  }, [staleKey, navigate]);

  const show = useCallback(
    (t: OverlayTarget) => {
      if (target) return;
      navigate({ search: location.search }, { state: { overlay: t } });
    },
    [target, navigate, location.search]
  );

  const close = useCallback(() => {
    if (!target || closing.current) return;
    closing.current = true;
    navigate(-1);
  }, [target, navigate]);

  return { target, show, close };
}
