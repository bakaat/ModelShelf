import {
  Component,
  Suspense,
  lazy,
  useState,
  type ComponentType,
  type LazyExoticComponent,
  type ReactNode,
} from "react";
import { useApiClient } from "../../api/context";
import type { FileInfo } from "../../api/types";
import type { ModelViewerProps } from "../viewer/ModelViewer";
import type { MeshKind } from "../viewer/meshKind";

export type ViewerLoader = () => Promise<{ default: ComponentType<ModelViewerProps> }>;

export const defaultViewerLoader: ViewerLoader = () => import("../viewer/ModelViewer");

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

/** The 3D viewer for one file; fills its positioned parent. */
export function MeshPreview({
  file,
  kind,
  loadViewer,
}: {
  file: FileInfo;
  kind: MeshKind;
  loadViewer: ViewerLoader;
}) {
  const client = useApiClient();
  const [error, setError] = useState<string | null>(null);
  const LazyViewer = lazyViewer(loadViewer);

  if (error) {
    return (
      <div className="alert-error" role="alert" style={{ margin: 16 }}>
        {error}
      </div>
    );
  }
  return (
    <div className="mesh-preview">
      <ViewerErrorBoundary onError={setError}>
        <Suspense
          fallback={
            <div className="viewer-overlay" role="status">
              <span className="mono">Loading 3D viewer…</span>
            </div>
          }
        >
          {/* eslint-disable-next-line react-hooks/static-components -- lazyViewer caches one component per loader, so its identity is stable across renders */}
          <LazyViewer
            url={client.url(`/api/files/${file.id}`, { inline: 1 })}
            kind={kind}
            onError={setError}
          />
        </Suspense>
      </ViewerErrorBoundary>
    </div>
  );
}
