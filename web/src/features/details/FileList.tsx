import { useApiClient } from "../../api/context";
import type { FileInfo } from "../../api/types";
import { formatBytes } from "../../ui/format";
import { meshKindFor } from "../viewer/meshKind";
import { groupFiles } from "./variants";

export interface FileListProps {
  modelId: number;
  files: FileInfo[];
  previewMaxMb: number;
  activeFileId: number | null;
  onPreview: (file: FileInfo) => void;
}

function FileRow({
  file: f,
  label,
  previewMaxMb,
  activeFileId,
  onPreview,
}: { file: FileInfo; label: string } & Pick<FileListProps, "previewMaxMb" | "activeFileId" | "onPreview">) {
  const client = useApiClient();
  const meshKind = meshKindFor(f.rel_path);
  const canPreview = f.previewable && meshKind !== null;
  const isTooLarge = f.kind === "model" && !f.previewable;
  const isArchive = f.kind === "archive";
  const isActive = activeFileId === f.id;

  return (
    <div className="file-row">
      <span className="fn" title={f.rel_path}>
        {label}
      </span>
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
}

export function FileList({
  modelId,
  files,
  previewMaxMb,
  activeFileId,
  onPreview,
}: FileListProps) {
  const client = useApiClient();
  const groups = groupFiles(files);
  const count = groups.reduce((n, g) => n + g.files.length, 0);

  return (
    <div className="stack" style={{ gap: 10 }}>
      <div className="row" style={{ justifyContent: "space-between" }}>
        <h3 className="section-h">Files ({count})</h3>
        <a
          href={client.url(`/api/models/${modelId}/download`)}
          download
          className="btn-link primary"
        >
          Download all (.zip)
        </a>
      </div>

      {groups.map((g) =>
        g.name === null ? (
          <div key="" className="files">
            {g.files.map((r) => (
              <FileRow
                key={r.file.id}
                file={r.file}
                label={r.label}
                previewMaxMb={previewMaxMb}
                activeFileId={activeFileId}
                onPreview={onPreview}
              />
            ))}
          </div>
        ) : (
          <section key={g.name} aria-label={`Variant ${g.name}`} className="variant">
            <h4 className="variant-h">
              <span className="variant-name">{g.name}</span>
              <span className="variant-meta">
                {g.files.length} {g.files.length === 1 ? "file" : "files"} · {formatBytes(g.size)}
              </span>
            </h4>
            <div className="files">
              {g.files.map((r) => (
                <FileRow
                key={r.file.id}
                file={r.file}
                label={r.label}
                previewMaxMb={previewMaxMb}
                activeFileId={activeFileId}
                onPreview={onPreview}
              />
              ))}
            </div>
          </section>
        ),
      )}
    </div>
  );
}
