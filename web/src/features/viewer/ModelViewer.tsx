import { useEffect, useRef, useState } from "react";
import * as THREE from "three";
import { OrbitControls } from "three/examples/jsm/controls/OrbitControls.js";
import { formatBytes } from "../../ui/format";
import { disposeObject, fetchMeshBuffer, parseMesh } from "./loadMesh";
import type { MeshKind } from "./meshKind";

export interface ModelViewerProps {
  url: string;
  kind: MeshKind;
  onError: (msg: string) => void;
}

export default function ModelViewer({ url, kind, onError }: ModelViewerProps) {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const onErrorRef = useRef(onError);
  useEffect(() => {
    onErrorRef.current = onError;
  });

  const [progress, setProgress] = useState<{ loaded: number; total: number | null } | null>({
    loaded: 0,
    total: null,
  });

  useEffect(() => {
    const host = hostRef.current;
    if (!host) return;

    const controller = new AbortController();
    let frameId = 0;
    let disposed = false;
    let renderer: THREE.WebGLRenderer | null = null;
    let controls: OrbitControls | null = null;
    let meshRoot: THREE.Object3D | null = null;
    let observer: ResizeObserver | null = null;

    const scene = new THREE.Scene();
    scene.add(new THREE.HemisphereLight(0xffffff, 0x3b4850, 1.1));
    const keyLight = new THREE.DirectionalLight(0xffffff, 0.9);
    keyLight.position.set(1, 2, 1.5);
    scene.add(keyLight);
    const fillLight = new THREE.DirectionalLight(0xffffff, 0.4);
    fillLight.position.set(-1.5, -1, -1);
    scene.add(fillLight);

    const width = Math.max(host.clientWidth, 300);
    const height = Math.max(host.clientHeight, 225);
    const camera = new THREE.PerspectiveCamera(45, width / height, 0.01, 10000);

    try {
      renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true });
      renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
      renderer.setSize(width, height);
      host.replaceChildren(renderer.domElement);
      controls = new OrbitControls(camera, renderer.domElement);
      controls.enableDamping = true;
    } catch (err) {
      controls?.dispose();
      renderer?.dispose();
      host.replaceChildren();
      // The parent swaps the viewer for the error message.
      onErrorRef.current(
        err instanceof Error ? err.message : "WebGL is unavailable in this browser"
      );
      return;
    }

    const activeRenderer = renderer;
    const activeControls = controls;

    const onContextLost = (e: Event) => {
      e.preventDefault();
      if (frameId) {
        window.cancelAnimationFrame(frameId);
        frameId = 0;
      }
      setProgress(null);
      onErrorRef.current("WebGL context lost while rendering 3D preview");
    };
    activeRenderer.domElement.addEventListener("webglcontextlost", onContextLost);

    const resize = () => {
      const w = Math.max(host.clientWidth, 1);
      const h = Math.max(host.clientHeight, 1);
      camera.aspect = w / h;
      camera.updateProjectionMatrix();
      activeRenderer.setSize(w, h);
    };

    if (typeof ResizeObserver !== "undefined") {
      observer = new ResizeObserver(resize);
      observer.observe(host);
    }

    const animate = () => {
      if (disposed) return;
      frameId = window.requestAnimationFrame(animate);
      activeControls.update();
      activeRenderer.render(scene, camera);
    };

    void fetchMeshBuffer(url, controller.signal, (loaded, total) => {
      if (!disposed) {
        setProgress({ loaded, total });
      }
    })
      .then((buffer) => {
        if (disposed) return;
        const { object, radius } = parseMesh(buffer, kind);
        meshRoot = object;
        scene.add(object);

        const fovRad = (camera.fov * Math.PI) / 180;
        const dist = (radius / Math.sin(fovRad / 2)) * 1.35;
        camera.near = Math.max(radius / 1000, 1e-6);
        camera.far = Math.max(radius * 100, 1000);
        camera.position.set(dist * 0.7, dist * 0.5, dist * 0.7);
        camera.updateProjectionMatrix();

        activeControls.target.set(0, 0, 0);
        activeControls.update();
        setProgress(null);
        animate();
      })
      .catch((err: unknown) => {
        if (disposed || controller.signal.aborted) return;
        setProgress(null);
        onErrorRef.current(err instanceof Error ? err.message : "Failed to load 3D model");
      });

    return () => {
      disposed = true;
      controller.abort();
      if (frameId) window.cancelAnimationFrame(frameId);
      observer?.disconnect();
      activeRenderer.domElement.removeEventListener("webglcontextlost", onContextLost);
      activeControls.dispose();
      if (meshRoot) {
        scene.remove(meshRoot);
        disposeObject(meshRoot);
      }
      activeRenderer.dispose();
      // dispose() keeps the WebGL context; browsers cap live contexts (~16).
      activeRenderer.forceContextLoss();
      if (activeRenderer.domElement.parentNode === host) {
        host.removeChild(activeRenderer.domElement);
      }
    };
  }, [url, kind]);

  const pct =
    progress && progress.total && progress.total > 0
      ? Math.min(100, Math.round((progress.loaded / progress.total) * 100))
      : null;

  return (
    <div style={{ position: "relative", width: "100%", height: "100%" }}>
      <div ref={hostRef} style={{ width: "100%", height: "100%" }} aria-label="3D model preview" />
      {progress && (
        <div className="viewer-overlay" role="status">
          <span className="mono">
            Loading 3D preview…{" "}
            {pct !== null ? `${pct}%` : formatBytes(progress.loaded)}
          </span>
        </div>
      )}
    </div>
  );
}
