import { useApiClient } from "../../api/context";
import type { FileInfo } from "../../api/types";
import { formatBytes } from "../../ui/format";
import { meshKindFor } from "../viewer/meshKind";

export interface FileListProps {
  modelId: number;
  files: FileInfo[];
  previewMaxMb: number;
  activeFileId: number | null;
  onPreview: (file: FileInfo) => void;
}

export function FileList({
  modelId,
  files,
  previewMaxMb,
  activeFileId,
  onPreview,
}: FileListProps) {
  const client = useApiClient();

  return (
    <div className="stack" style={{ gap: 10 }}>
      <div className="row" style={{ justifyContent: "space-between" }}>
        <h3 className="section-h">Files ({files.length})</h3>
        <a
          href={client.url(`/api/models/${modelId}/download`)}
          download
          className="btn-link primary"
        >
          Download all (.zip)
        </a>
      </div>

      <div className="files">
        {files.map((f) => {
          const meshKind = meshKindFor(f.rel_path);
          const canPreview = f.previewable && meshKind !== null;
          const isTooLarge = f.kind === "model" && !f.previewable;
          const isArchive = f.kind === "archive";
          const isActive = activeFileId === f.id;

          return (
            <div key={f.id} className="file-row">
              <span className="fn">{f.rel_path}</span>
              <span className="sz">{formatBytes(f.size)}</span>
              <div className="acts">
                {canPreview && (
                  <button
                    type="button"
                    className={isActive ? "primary" : ""}
                    onClick={() => onPreview(f)}
                  >
                    {isActive ? "Previewing" : "Preview"}
                  </button>
                )}
                {isTooLarge && (
                  <button
                    type="button"
                    disabled
                    title={`Larger than the ${previewMaxMb} MB preview limit`}
                  >
                    Too large
                  </button>
                )}
                {isArchive && (
                  <button type="button" disabled title="Archive files cannot be previewed in 3D">
                    No preview
                  </button>
                )}
                <a href={client.url(`/api/files/${f.id}`)} download className="btn-link">
                  Download
                </a>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}
