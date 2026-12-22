import { useCallback, useEffect, useRef, useState } from "react";
import { useApiClient } from "../../api/context";
import { useSetCover } from "../../api/hooks";
import type { FileInfo } from "../../api/types";
import { Overlay } from "../../ui/Overlay";
import { CubePlaceholder } from "../list/ModelGrid";
import { MediaView } from "./MediaView";

function PlayGlyph() {
  return (
    <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true">
      <path d="M8 5v14l11-7z" fill="currentColor" />
    </svg>
  );
}

/** Picture frame; on the cover it is filled and carries a check mark. */
function CoverGlyph({ isCover }: { isCover: boolean }) {
  return (
    <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">
      <rect
        x="3.5"
        y="4.5"
        width="17"
        height="15"
        rx="2"
        fill={isCover ? "currentColor" : "none"}
        stroke="currentColor"
        strokeWidth="1.6"
      />
      {isCover ? (
        <path
          d="M8 12.2l2.6 2.6L16 9.4"
          fill="none"
          stroke="var(--surface)"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      ) : (
        <>
          <circle cx="9" cy="9.5" r="1.6" fill="currentColor" />
          <path
            d="M4 17.5l5-5 3.5 3.5 2.5-2.5 5 4.5"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.6"
            strokeLinejoin="round"
          />
        </>
      )}
    </svg>
  );
}

function ExpandGlyph() {
  return (
    <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">
      <path
        d="M14 4h6v6M20 4l-7 7M10 20H4v-6M4 20l7-7"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

function StepButtons({ onStep }: { onStep: (delta: 1 | -1) => void }) {
  return (
    <>
      <button type="button" className="media-step prev" aria-label="Previous" onClick={() => onStep(-1)}>
        <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true">
          <path d="M15 5l-7 7 7 7" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      </button>
      <button type="button" className="media-step next" aria-label="Next" onClick={() => onStep(1)}>
        <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true">
          <path d="M9 5l7 7-7 7" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      </button>
    </>
  );
}

/**
 * Arrow keys belong to the element when typing, seeking a video or inside a
 * modal. The gallery's own large view is no such modal.
 */
function keyIsTaken(e: KeyboardEvent, expanded: boolean): boolean {
  if (e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return true;
  const t = e.target;
  if (t instanceof HTMLElement && (t.isContentEditable || t.closest("input, textarea, select, video, audio"))) {
    return true;
  }
  const dialogs = expanded ? "dialog[open]:not(.overlay)" : "dialog[open]";
  return document.querySelector(`[aria-modal="true"], ${dialogs}`) !== null;
}

function baseName(rel: string): string {
  return rel.slice(rel.lastIndexOf("/") + 1);
}

/** Preview box: `media` is already ordered (see orderMedia). */
export function Gallery({
  modelId,
  media,
  coverFileId,
  canSetCover,
  expanded,
  onExpand,
  onCollapse,
}: {
  modelId: number;
  media: FileInfo[];
  coverFileId: number | null;
  canSetCover: boolean;
  /** The large view is open; the parent owns this. */
  expanded: boolean;
  onExpand: () => void;
  onCollapse: () => void;
}) {
  const client = useApiClient();
  const setCover = useSetCover(modelId);
  const initial =
    media.find((m) => m.id === coverFileId) ?? media.find((m) => m.kind === "image") ?? media[0] ?? null;
  const [selectedId, setSelectedId] = useState<number | null>(initial?.id ?? null);
  const [failedId, setFailedId] = useState<number | null>(null);
  const [failedThumbs, setFailedThumbs] = useState<Record<number, boolean>>({});

  const active = media.find((m) => m.id === selectedId) ?? initial;
  const stripRef = useRef<HTMLDivElement>(null);
  const stageRef = useRef<HTMLDivElement>(null);
  const activeIndex = active ? media.indexOf(active) : -1;

  const step = useCallback(
    (delta: 1 | -1) => {
      const next = (activeIndex + delta + media.length) % media.length;
      setSelectedId(media[next].id);
      // Scroll the strip only: scrollIntoView would also move the page.
      const strip = stripRef.current;
      const item = strip?.children[next];
      if (strip && item instanceof HTMLElement) {
        strip.scrollTo?.({
          left: item.offsetLeft - strip.offsetLeft - (strip.clientWidth - item.clientWidth) / 2,
        });
      }
    },
    [media, activeIndex]
  );

  useEffect(() => {
    if (media.length < 2) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.key !== "ArrowLeft" && e.key !== "ArrowRight") || keyIsTaken(e, expanded)) return;
      e.preventDefault();
      step(e.key === "ArrowRight" ? 1 : -1);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [media.length, step, expanded]);

  // The large view plays its own copy.
  useEffect(() => {
    if (expanded) stageRef.current?.querySelector("video")?.pause();
  }, [expanded]);

  if (!active) {
    return (
      <div className="stage">
        <CubePlaceholder seed={modelId} />
      </div>
    );
  }

  const isVideo = active.kind === "video";
  const several = media.length > 1;
  const view = {
    modelId,
    file: active,
    failed: failedId === active.id,
    onError: () => setFailedId(active.id),
  };

  return (
    <div className="stack" style={{ gap: 8 }}>
      <div ref={stageRef} className="stage">
        <MediaView {...view} onClick={onExpand} />
        {several && <StepButtons onStep={step} />}
        <span className={`stage-tag${isVideo ? " top" : ""}`}>{active.rel_path}</span>
        {!isVideo &&
          (active.id === coverFileId ? (
            <span className="stage-cover on" role="img" aria-label="Model cover" title="Model cover">
              <CoverGlyph isCover />
            </span>
          ) : canSetCover ? (
            <button
              type="button"
              className="stage-cover"
              aria-label="Set image as model cover"
              title="Set image as model cover"
              disabled={setCover.isPending}
              onClick={() => setCover.mutate(active.id)}
            >
              <CoverGlyph isCover={false} />
            </button>
          ) : null)}
        <button
          type="button"
          className={`stage-expand${isVideo ? " top" : ""}`}
          aria-label="View large"
          title="View large"
          onClick={onExpand}
        >
          <ExpandGlyph />
        </button>
      </div>
      <Overlay
        open={expanded}
        title={active.rel_path}
        counter={several ? `${activeIndex + 1} / ${media.length}` : undefined}
        onClose={onCollapse}
      >
        <MediaView {...view} />
        {several && <StepButtons onStep={step} />}
      </Overlay>
      {setCover.isError && (
        <div className="alert-error" role="alert">
          Couldn&apos;t set the cover: {setCover.error.message}
        </div>
      )}
      {several && (
        <div ref={stripRef} className="strip" role="group" aria-label="Model media">
          {media.map((m) => {
            const on = m.id === active.id;
            const video = m.kind === "video";
            return (
              <button
                key={m.id}
                type="button"
                className={`strip-item${video ? " video" : ""}${on ? " on" : ""}`}
                aria-pressed={on}
                aria-label={`${video ? "Video" : "Image"} ${m.rel_path}`}
                onClick={() => setSelectedId(m.id)}
              >
                {video ? (
                  <>
                    <PlayGlyph />
                    <span className="strip-name">{baseName(m.rel_path)}</span>
                  </>
                ) : failedThumbs[m.id] ? (
                  <CubePlaceholder seed={m.id} />
                ) : (
                  <img
                    src={client.url(`/api/files/${m.id}/thumb`)}
                    alt=""
                    loading="lazy"
                    onError={() => setFailedThumbs((prev) => ({ ...prev, [m.id]: true }))}
                  />
                )}
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}
