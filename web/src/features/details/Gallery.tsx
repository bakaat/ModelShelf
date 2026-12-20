import { useEffect, useRef, useState } from "react";
import { useApiClient } from "../../api/context";
import { useSetCover } from "../../api/hooks";
import type { FileInfo } from "../../api/types";
import { CubePlaceholder } from "../list/ModelGrid";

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

/** Arrow keys belong to the element when typing, seeking a video or inside a modal. */
function keyIsTaken(e: KeyboardEvent): boolean {
  if (e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return true;
  const t = e.target;
  if (t instanceof HTMLElement && (t.isContentEditable || t.closest("input, textarea, select, video, audio"))) {
    return true;
  }
  return document.querySelector('[aria-modal="true"], dialog[open]') !== null;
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
}: {
  modelId: number;
  media: FileInfo[];
  coverFileId: number | null;
  canSetCover: boolean;
}) {
  const client = useApiClient();
  const setCover = useSetCover(modelId);
  const initial =
    media.find((m) => m.id === coverFileId) ?? media.find((m) => m.kind === "image") ?? media[0] ?? null;
  const [selectedId, setSelectedId] = useState<number | null>(initial?.id ?? null);
  const [failedMainUrl, setFailedMainUrl] = useState<string | null>(null);
  const [failedThumbs, setFailedThumbs] = useState<Record<number, boolean>>({});

  const active = media.find((m) => m.id === selectedId) ?? initial;
  const stripRef = useRef<HTMLDivElement>(null);
  const activeIndex = active ? media.indexOf(active) : -1;

  useEffect(() => {
    if (media.length < 2) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.key !== "ArrowLeft" && e.key !== "ArrowRight") || keyIsTaken(e)) return;
      e.preventDefault();
      const next = (activeIndex + (e.key === "ArrowRight" ? 1 : -1) + media.length) % media.length;
      setSelectedId(media[next].id);
      stripRef.current?.children[next]?.scrollIntoView?.({ block: "nearest", inline: "nearest" });
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [media, activeIndex]);

  if (!active) {
    return (
      <div className="stage">
        <CubePlaceholder seed={modelId} />
      </div>
    );
  }

  const mainUrl = client.url(`/api/files/${active.id}`, { inline: 1 });
  const isVideo = active.kind === "video";

  let stage;
  if (failedMainUrl === mainUrl && isVideo) {
    stage = (
      <div className="stack stage-msg" style={{ gap: 8 }}>
        <span>This video can&apos;t be played in your browser.</span>
        <a href={client.url(`/api/files/${active.id}`)} download className="btn-link">
          Download
        </a>
      </div>
    );
  } else if (failedMainUrl === mainUrl) {
    stage = <CubePlaceholder seed={modelId} />;
  } else if (isVideo) {
    stage = (
      <video
        key={active.id}
        controls
        playsInline
        preload="metadata"
        aria-label={active.rel_path}
        src={mainUrl}
        onError={() => setFailedMainUrl(mainUrl)}
      />
    );
  } else {
    stage = (
      <img
        src={mainUrl}
        alt={active.rel_path}
        style={{ width: "100%", height: "100%", objectFit: "contain", display: "block" }}
        onError={() => setFailedMainUrl(mainUrl)}
      />
    );
  }

  return (
    <div className="stack" style={{ gap: 8 }}>
      <div className="stage">
        {stage}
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
      </div>
      {setCover.isError && (
        <div className="alert-error" role="alert">
          Couldn&apos;t set the cover: {setCover.error.message}
        </div>
      )}
      {media.length > 1 && (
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
