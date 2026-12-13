import { useState } from "react";
import { useApiClient } from "../../api/context";
import type { FileInfo } from "../../api/types";
import { CubePlaceholder } from "../list/ModelGrid";

export function Gallery({
  modelId,
  images,
  coverFileId,
}: {
  modelId: number;
  images: FileInfo[];
  coverFileId: number | null;
}) {
  const client = useApiClient();
  const initialId =
    images.find((i) => i.id === coverFileId)?.id ?? images[0]?.id ?? null;
  const [selectedId, setSelectedId] = useState<number | null>(initialId);
  const [failedMainUrl, setFailedMainUrl] = useState<string | null>(null);
  const [failedThumbs, setFailedThumbs] = useState<Record<number, boolean>>({});

  const active =
    images.find((i) => i.id === selectedId) ??
    images.find((i) => i.id === coverFileId) ??
    images[0] ??
    null;

  if (!active) {
    return (
      <div className="stage">
        <CubePlaceholder seed={modelId} />
      </div>
    );
  }

  const mainUrl = client.url(`/api/files/${active.id}`, { inline: 1 });

  return (
    <div className="stack" style={{ gap: 8 }}>
      <div className="stage">
        {failedMainUrl === mainUrl ? (
          <CubePlaceholder seed={modelId} />
        ) : (
          <img
            src={mainUrl}
            alt={active.rel_path}
            style={{ width: "100%", height: "100%", objectFit: "contain", display: "block" }}
            onError={() => setFailedMainUrl(mainUrl)}
          />
        )}
        <span className="stage-tag">{active.rel_path}</span>
      </div>
      {images.length > 1 && (
        <div className="strip" role="group" aria-label="Model images">
          {images.map((img) => {
            const on = img.id === active.id;
            return (
              <button
                key={img.id}
                type="button"
                className={`strip-item${on ? " on" : ""}`}
                aria-pressed={on}
                onClick={() => setSelectedId(img.id)}
              >
                {failedThumbs[img.id] ? (
                  <CubePlaceholder seed={img.id} />
                ) : (
                  <img
                    src={client.url(`/api/files/${img.id}/thumb`)}
                    alt={img.rel_path}
                    loading="lazy"
                    onError={() => setFailedThumbs((prev) => ({ ...prev, [img.id]: true }))}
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
