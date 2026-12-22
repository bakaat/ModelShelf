import { Brand } from "../../ui/Brand";
import { AccountControl } from "../auth/AccountControl";
import { useEffect } from "react";
import { Link, useLocation, useNavigate, useParams } from "react-router-dom";
import { useHealth, useModel, useSession } from "../../api/hooks";
import type { ModelDetail } from "../../api/types";
import { Overlay } from "../../ui/Overlay";
import { formatBytes, formatIsoDate } from "../../ui/format";
import { meshKindFor } from "../viewer/meshKind";
import { FileList } from "./FileList";
import { Gallery } from "./Gallery";
import { orderMedia } from "./media";
import { MeshPreview, defaultViewerLoader, type ViewerLoader } from "./MeshPreview";
import { PrintedSection } from "./PrintedSection";
import { RenameField } from "./RenameField";
import { TagEditor } from "./TagEditor";
import { useOverlay } from "./useOverlay";

function DetailsBody({
  model,
  previewMaxMb,
  loadViewer,
}: {
  model: ModelDetail;
  previewMaxMb: number;
  loadViewer: ViewerLoader;
}) {
  const user = useSession().data?.user ?? null;
  const overlay = useOverlay();
  const { target, close } = overlay;
  const media = orderMedia(model.files, model.cover_file_id);

  const meshFile =
    target?.kind === "mesh" ? model.files.find((f) => f.id === target.fileId) : undefined;
  const meshKind = meshFile ? meshKindFor(meshFile.rel_path) : null;

  // A rescan can remove what the overlay shows; close it rather than stay blank.
  const nothingToShow =
    target !== null && (target.kind === "mesh" ? meshKind === null : media.length === 0);
  useEffect(() => {
    if (nothingToShow) close();
  }, [nothingToShow, close]);

  return (
    <div className="detail-layout">
      <div className="stack">
        <Gallery
          modelId={model.id}
          media={media}
          coverFileId={model.cover_file_id}
          canSetCover={user?.is_admin === true}
          expanded={target?.kind === "media"}
          onExpand={() => overlay.show({ kind: "media" })}
          onCollapse={close}
        />
        <Overlay open={meshKind !== null} title={meshFile?.rel_path ?? ""} onClose={close}>
          {meshFile && meshKind && (
            <MeshPreview
              key={meshFile.id}
              file={meshFile}
              kind={meshKind}
              loadViewer={loadViewer}
            />
          )}
        </Overlay>
      </div>

      <div className="stack" style={{ gap: 16 }}>
        <div className="row" style={{ justifyContent: "space-between" }}>
          {user?.is_admin ? (
            <RenameField
              modelId={model.id}
              name={model.name}
              dirName={model.dir_name}
              displayName={model.display_name}
            />
          ) : (
            <div className="dname">
              <h2>{model.name}</h2>
            </div>
          )}
          {model.status === "missing" && <span className="badge badge-missing">Missing</span>}
        </div>

        <dl className="meta-dl">
          <dt>Path</dt>
          <dd>{model.path}</dd>
          <dt>Library</dt>
          <dd>{model.library_label || `#${model.library_id}`}</dd>
          <dt>Added</dt>
          <dd>{formatIsoDate(model.created_at)}</dd>
          <dt>Size</dt>
          <dd>
            {formatBytes(model.total_size)} ({model.file_count}{" "}
            {model.file_count === 1 ? "file" : "files"})
          </dd>
        </dl>

        <PrintedSection
          modelId={model.id}
          username={user?.username ?? null}
          printedBy={model.printed_by}
        />

        <TagEditor modelId={model.id} tags={model.tags} canEdit={user !== null} />

        <FileList
          key={model.id}
          modelId={model.id}
          files={model.files}
          previewMaxMb={previewMaxMb}
          onPreview={(file) => overlay.show({ kind: "mesh", fileId: file.id })}
        />
      </div>
    </div>
  );
}

export function DetailsPage({
  loadViewer = defaultViewerLoader,
}: {
  loadViewer?: ViewerLoader;
}) {
  const { id: rawId } = useParams();
  const location = useLocation();
  const navigate = useNavigate();
  const parsedId = rawId && /^\d+$/.test(rawId) ? Number.parseInt(rawId, 10) : NaN;
  const validId = Number.isSafeInteger(parsedId) && parsedId > 0;
  const modelId = validId ? parsedId : NaN;

  const modelQuery = useModel(modelId);
  const healthQuery = useHealth();
  const previewMaxMb = healthQuery.data?.preview_max_mb ?? 150;

  return (
    <div className="app-shell">
      <div className="app-frame">
        <header className="topbar" style={{ justifyContent: "space-between" }}>
          <div className="row" style={{ gap: 12 }}>
            <Brand />
            <Link
              to="/"
              style={{ fontSize: 13 }}
              onClick={(e) => {
                // Same as browser Back when there is an in-app entry behind;
                // "default" is the first entry of a fresh tab (a direct link).
                const plain =
                  e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey;
                if (plain && location.key !== "default") {
                  e.preventDefault();
                  navigate(-1);
                }
              }}
            >
              ← Back to catalogue
            </Link>
          </div>
          <div className="row">
            <Link to="/missing" style={{ fontSize: 13 }}>
              Missing
            </Link>
            <AccountControl />
          </div>
        </header>

        <main className="main-pane">
          {!validId && (
            <div className="alert-error" role="alert">
              Invalid model ID.
            </div>
          )}

          {validId && modelQuery.isPending && (
            <p className="muted">Loading model details…</p>
          )}

          {validId && modelQuery.isError && (
            <div className="alert-error" role="alert">
              {modelQuery.error instanceof Error
                ? modelQuery.error.message
                : "Could not load model"}
            </div>
          )}

          {validId && modelQuery.data && (
            <DetailsBody
              key={modelQuery.data.id}
              model={modelQuery.data}
              previewMaxMb={previewMaxMb}
              loadViewer={loadViewer}
            />
          )}
        </main>
      </div>
    </div>
  );
}
