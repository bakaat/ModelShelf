import { useState } from "react";
import { Link } from "react-router-dom";
import { useApiClient } from "../../api/context";
import type { ModelSummary } from "../../api/types";
import { formatBytes } from "../../ui/format";
import { PrintedPill } from "./PrintedPill";

const HUES = [186, 28, 140, 265, 350, 48, 205, 95];

export function CubePlaceholder({ seed }: { seed: number }) {
  const hue = HUES[Math.abs(seed) % HUES.length];
  return (
    <div
      className="thumb-fallback"
      style={{
        background: `linear-gradient(135deg, hsl(${hue} 45% 62% / 0.3), hsl(${hue} 40% 45% / 0.5))`,
        color: `hsl(${hue} 45% 32%)`,
      }}
      aria-hidden="true"
    >
      <svg viewBox="0 0 100 100">
        <path
          d="M50 8 90 30v40L50 92 10 70V30z"
          fill="none"
          stroke="currentColor"
          strokeWidth="4"
          strokeLinejoin="round"
        />
        <path
          d="M10 30 50 52 90 30M50 52v40"
          fill="none"
          stroke="currentColor"
          strokeWidth="4"
          strokeLinejoin="round"
        />
      </svg>
    </div>
  );
}

export function ModelThumb({ model }: { model: ModelSummary }) {
  const client = useApiClient();
  const [failedUrl, setFailedUrl] = useState<string | null>(null);

  const thumbUrl =
    model.cover_file_id !== null ? client.url(`/api/files/${model.cover_file_id}/thumb`) : null;

  if (!thumbUrl || failedUrl === thumbUrl) {
    return <CubePlaceholder seed={model.id} />;
  }

  return (
    <img
      src={thumbUrl}
      alt=""
      loading="lazy"
      className="thumb-img"
      onError={() => setFailedUrl(thumbUrl)}
    />
  );
}

export function formatModelLocation(m: ModelSummary): string {
  return [m.library_label, m.folder].filter(Boolean).join("/") || m.dir_name;
}

export function ModelGrid({ items }: { items: ModelSummary[] }) {
  return (
    <div className="grid">
      {items.map((m) => (
        <Link
          key={m.id}
          to={`/models/${m.id}`}
          className={`card${m.status === "missing" ? " missing" : ""}`}
        >
          <div className="thumb">
            <ModelThumb model={m} />
            <div className="thumb-badges">
              {m.status === "missing" && <span className="badge badge-missing">Missing</span>}
              <PrintedPill printedBy={m.printed_by} />
            </div>
          </div>
          <div className="meta">
            <span className="name" title={m.name}>
              {m.name}
            </span>
            <span className="path" title={formatModelLocation(m)}>
              {formatModelLocation(m)}
            </span>
            <div className="row muted" style={{ fontSize: 11.5, justifyContent: "space-between" }}>
              <span className="mono">
                {m.file_count} {m.file_count === 1 ? "file" : "files"} · {formatBytes(m.total_size)}
              </span>
              {m.has_zip && <span className="badge badge-neutral">ZIP</span>}
            </div>
            {m.tags.length > 0 && (
              <div className="chips">
                {m.tags.slice(0, 4).map((t) => (
                  <span key={t} className="chip-static">
                    {t}
                  </span>
                ))}
              </div>
            )}
          </div>
        </Link>
      ))}
    </div>
  );
}
