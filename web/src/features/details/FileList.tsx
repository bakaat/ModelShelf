import { useState } from "react";
import { useApiClient } from "../../api/context";
import type { FileInfo } from "../../api/types";
import { formatBytes } from "../../ui/format";
import { meshKindFor } from "../viewer/meshKind";
import { isModelFile, listFolder, parentFolder } from "./folders";

export interface FileListProps {
  modelId: number;
  files: FileInfo[];
  previewMaxMb: number;
  activeFileId: number | null;
  onPreview: (file: FileInfo) => void;
}

const ALL_FILES_HINT =
  "Downloads every model file, subfolders included. Images and videos are not included.";

function FileRow({
  file: f,
  label,
  inRoot,
  previewMaxMb,
  activeFileId,
  onPreview,
}: { file: FileInfo; label: string; inRoot: boolean } & Pick<
  FileListProps,
  "previewMaxMb" | "activeFileId" | "onPreview"
>) {
  const client = useApiClient();
  const meshKind = meshKindFor(f.rel_path);
  // Preview is offered for files directly in the model root only.
  const canPreview = inRoot && f.previewable && meshKind !== null;
  const isTooLarge = inRoot && f.kind === "model" && !f.previewable;
  const isArchive = inRoot && f.kind === "archive";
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

/**
 * A zip link, or a button marked aria-disabled when there is nothing to zip.
 * aria-disabled (not disabled) keeps it focusable, so keyboard and
 * screen-reader users still reach the reason.
 */
function ZipLink({
  href,
  label,
  title,
  primary,
  disabledReason = "No model files here",
}: {
  href: string | null;
  label: string;
  title?: string;
  primary?: boolean;
  disabledReason?: string;
}) {
  if (href === null) {
    return (
      <button type="button" aria-disabled="true" title={disabledReason}>
        {label}
      </button>
    );
  }
  return (
    <a href={href} download title={title} className={primary ? "btn-link primary" : "btn-link"}>
      {label}
    </a>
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
  // "" is the model root; the api names it "." because empty query values are dropped.
  const [folder, setFolder] = useState("");
  const view = listFolder(files, folder);
  const inRoot = folder === "";
  const zipPath = `/api/models/${modelId}/download`;
  const hasModelFiles = files.some(isModelFile);
  // The api refuses "\" in ?folder= (spec section 8), so say why instead of linking to a 400.
  const hasBackslash = folder.includes("\\");

  return (
    <div className="stack" style={{ gap: 10 }}>
      <div className="row" style={{ justifyContent: "space-between" }}>
        <h3 className="section-h">Files ({view.files.length})</h3>
        <div className="row">
          <ZipLink
            href={
              view.files.length > 0 && !hasBackslash
                ? client.url(zipPath, { folder: inRoot ? "." : folder })
                : null
            }
            label="Download current folder"
            disabledReason={
              hasBackslash
                ? "This folder can't be zipped: its path contains a backslash. Download its files one by one."
                : undefined
            }
          />
          <ZipLink
            href={hasModelFiles ? client.url(zipPath) : null}
            label="Download all files"
            title={ALL_FILES_HINT}
            primary
          />
        </div>
      </div>

      <div className="row">
        <span role="status" className="mono" style={{ fontSize: 12.5 }}>
          <span className="sr-only">Current folder: </span>/{folder}
        </span>
        {!inRoot && (
          <button
            type="button"
            aria-label={parentFolder(folder) === "" ? "Up to model root" : `Up to /${parentFolder(folder)}`}
            onClick={() => setFolder(parentFolder(folder))}
          >
            Up
          </button>
        )}
      </div>

      {(view.folders.length > 0 || view.files.length > 0) && (
        <div className="files">
          {view.folders.map((d) => (
            <div key={d.path} className="file-row folder-row">
              <button
                type="button"
                className="folder-name"
                aria-label={`Open folder ${d.name}`}
                onClick={() => setFolder(d.path)}
              >
                {d.name}
              </button>
              <span className="sz">
                {d.fileCount} {d.fileCount === 1 ? "file" : "files"} · {formatBytes(d.size)}
              </span>
              <span />
            </div>
          ))}
          {view.files.map((f) => (
            <FileRow
              key={f.id}
              file={f}
              label={f.rel_path.slice(f.rel_path.lastIndexOf("/") + 1)}
              inRoot={inRoot}
              previewMaxMb={previewMaxMb}
              activeFileId={activeFileId}
              onPreview={onPreview}
            />
          ))}
        </div>
      )}
    </div>
  );
}
