import { Brand } from "../../ui/Brand";
import { AccountControl } from "../auth/AccountControl";
import {
  Component,
  Suspense,
  lazy,
  useState,
  type ComponentType,
  type LazyExoticComponent,
  type ReactNode,
} from "react";
import { Link, useLocation, useNavigate, useParams } from "react-router-dom";
import { useApiClient } from "../../api/context";
import { useHealth, useModel, useSession } from "../../api/hooks";
import type { FileInfo, ModelDetail } from "../../api/types";
import { formatBytes, formatIsoDate } from "../../ui/format";
import type { ModelViewerProps } from "../viewer/ModelViewer";
import { meshKindFor, type MeshKind } from "../viewer/meshKind";
import { FileList } from "./FileList";
import { Gallery } from "./Gallery";
import { orderMedia } from "./media";
import { PrintedSection } from "./PrintedSection";
import { RenameField } from "./RenameField";
import { TagEditor } from "./TagEditor";
import { useOverlay } from "./useOverlay";

type ViewerLoader = () => Promise<{ default: ComponentType<ModelViewerProps> }>;

const defaultViewerLoader: ViewerLoader = () => import("../viewer/ModelViewer");

// One lazy component per loader, created outside render so React keeps it
// mounted across renders.
const lazyViewers = new WeakMap<ViewerLoader, LazyExoticComponent<ComponentType<ModelViewerProps>>>();
function lazyViewer(loader: ViewerLoader) {
  let viewer = lazyViewers.get(loader);
  if (!viewer) {
    viewer = lazy(loader);
    lazyViewers.set(loader, viewer);
  }
  return viewer;
}

class ViewerErrorBoundary extends Component<
  { children: ReactNode; onError: (msg: string) => void },
  { hasError: boolean }
> {
  state = { hasError: false };

  static getDerivedStateFromError() {
    return { hasError: true };
  }

  componentDidCatch(error: Error) {
    this.props.onError(error.message || "Failed to load 3D viewer");
  }

  render() {
    if (this.state.hasError) return null;
    return this.props.children;
  }
}

function DetailsBody({
  model,
  previewMaxMb,
  loadViewer,
}: {
  model: ModelDetail;
  previewMaxMb: number;
  loadViewer: ViewerLoader;
}) {
  const client = useApiClient();
  const user = useSession().data?.user ?? null;
  const [previewFile, setPreviewFile] = useState<{ file: FileInfo; kind: MeshKind } | null>(
    null
  );
  const [viewerError, setViewerError] = useState<string | null>(null);
  const overlay = useOverlay();
  const LazyViewer = lazyViewer(loadViewer);

  const handlePreview = (file: FileInfo) => {
    const kind = meshKindFor(file.rel_path);
    if (!kind) return;
    setViewerError(null);
    setPreviewFile({ file, kind });
  };

  return (
    <div className="detail-layout">
      <div className="stack">
        {previewFile ? (
          <div className="stack" style={{ gap: 8 }}>
            <div className="stage">
              {viewerError ? (
                <div className="alert-error" role="alert" style={{ margin: 16 }}>
                  {viewerError}
                </div>
              ) : (
                <ViewerErrorBoundary onError={setViewerError}>
                  <Suspense
                    fallback={
                      <div className="viewer-overlay" role="status">
                        <span className="mono">Loading 3D viewer…</span>
                      </div>
                    }
                  >
                    {/* eslint-disable-next-line react-hooks/static-components -- lazyViewer caches one component per loader, so its identity is stable across renders */}
                    <LazyViewer
                      key={previewFile.file.id}
                      url={client.url(`/api/files/${previewFile.file.id}`, { inline: 1 })}
                      kind={previewFile.kind}
                      onError={setViewerError}
                    />
                  </Suspense>
                </ViewerErrorBoundary>
              )}
              <span className="stage-tag">{previewFile.file.rel_path}</span>
            </div>
            <div className="row">
              <button
                type="button"
                onClick={() => {
                  setPreviewFile(null);
                  setViewerError(null);
                }}
              >
                Close 3D preview
              </button>
            </div>
          </div>
        ) : (
          <Gallery
            modelId={model.id}
            media={orderMedia(model.files, model.cover_file_id)}
            coverFileId={model.cover_file_id}
            canSetCover={user?.is_admin === true}
            expanded={overlay.target?.kind === "media"}
            onExpand={() => overlay.show({ kind: "media" })}
            onCollapse={overlay.close}
          />
        )}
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
          activeFileId={previewFile?.file.id ?? null}
          onPreview={handlePreview}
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
