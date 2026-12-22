import { useApiClient } from "../../api/context";
import type { FileInfo } from "../../api/types";
import { CubePlaceholder } from "../list/ModelGrid";

/** One image or video, or its fallback once it failed to load. */
export function MediaView({
  modelId,
  file,
  failed,
  onError,
  onClick,
}: {
  modelId: number;
  file: FileInfo;
  failed: boolean;
  onError: () => void;
  /** Images only: a click on a video belongs to its player. */
  onClick?: () => void;
}) {
  const client = useApiClient();
  const url = client.url(`/api/files/${file.id}`, { inline: 1 });

  if (file.kind === "video") {
    if (failed) {
      return (
        <div className="stack stage-msg" style={{ gap: 8 }}>
          <span>This video can&apos;t be played in your browser.</span>
          <a href={client.url(`/api/files/${file.id}`)} download className="btn-link">
            Download
          </a>
        </div>
      );
    }
    return (
      <video
        key={file.id}
        controls
        playsInline
        preload="metadata"
        aria-label={file.rel_path}
        src={url}
        onError={onError}
      />
    );
  }
  if (failed) return <CubePlaceholder seed={modelId} />;
  return (
    <img
      src={url}
      alt={file.rel_path}
      style={{
        width: "100%",
        height: "100%",
        objectFit: "contain",
        display: "block",
        cursor: onClick ? "zoom-in" : undefined,
      }}
      onError={onError}
      onClick={onClick}
    />
  );
}
