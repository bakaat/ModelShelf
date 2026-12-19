import * as THREE from "three";
import { OBJLoader } from "three/examples/jsm/loaders/OBJLoader.js";
import { STLLoader } from "three/examples/jsm/loaders/STLLoader.js";
import type { MeshKind } from "./meshKind";

export async function fetchMeshBuffer(
  url: string,
  signal: AbortSignal,
  onProgress?: (loaded: number, total: number | null) => void
): Promise<ArrayBuffer> {
  const res = await fetch(url, { signal, credentials: "include" });
  if (!res.ok) {
    throw new Error(`Could not download mesh (HTTP ${res.status})`);
  }
  const lenHeader = res.headers.get("Content-Length");
  const total = lenHeader ? Number.parseInt(lenHeader, 10) : null;
  const knownTotal = total !== null && Number.isFinite(total) && total > 0 ? total : null;

  if (!res.body) {
    const buf = await res.arrayBuffer();
    onProgress?.(buf.byteLength, knownTotal ?? buf.byteLength);
    return buf;
  }

  const reader = res.body.getReader();
  const chunks: Uint8Array[] = [];
  let loaded = 0;

  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      if (value) {
        chunks.push(value);
        loaded += value.byteLength;
        onProgress?.(loaded, knownTotal);
      }
    }
  } finally {
    reader.releaseLock();
  }

  const combined = new Uint8Array(loaded);
  let offset = 0;
  for (const chunk of chunks) {
    combined.set(chunk, offset);
    offset += chunk.byteLength;
  }
  return combined.buffer;
}

function disposeMaterial(mat: THREE.Material | THREE.Material[] | undefined): void {
  if (!mat) return;
  if (Array.isArray(mat)) {
    for (const m of mat) m.dispose();
  } else {
    mat.dispose();
  }
}

export function parseMesh(
  buffer: ArrayBuffer,
  kind: MeshKind
): { object: THREE.Object3D; radius: number } {
  const defaultMat = new THREE.MeshStandardMaterial({
    color: 0x3ba6b0,
    roughness: 0.45,
    metalness: 0.1,
  });

  let root: THREE.Object3D;
  if (kind === "stl") {
    const geometry = new STLLoader().parse(buffer);
    geometry.computeVertexNormals();
    root = new THREE.Mesh(geometry, defaultMat);
  } else {
    const text = new TextDecoder().decode(buffer);
    const group = new OBJLoader().parse(text);
    group.traverse((child) => {
      if (child instanceof THREE.Mesh) {
        if (!child.geometry.attributes.normal) {
          child.geometry.computeVertexNormals();
        }
        disposeMaterial(child.material);
        child.material = defaultMat;
      }
    });
    root = group;
  }

  const box = new THREE.Box3().setFromObject(root);
  if (!box.isEmpty()) {
    const center = box.getCenter(new THREE.Vector3());
    if (
      Number.isFinite(center.x) &&
      Number.isFinite(center.y) &&
      Number.isFinite(center.z)
    ) {
      root.position.sub(center);
    }
  }

  const sphere = box.getBoundingSphere(new THREE.Sphere());
  const radius = sphere.radius > 0 && Number.isFinite(sphere.radius) ? sphere.radius : 1;

  return { object: root, radius };
}

export function disposeObject(root: THREE.Object3D): void {
  const materials = new Set<THREE.Material>();
  root.traverse((child) => {
    if (
      child instanceof THREE.Mesh ||
      child instanceof THREE.Line ||
      child instanceof THREE.Points
    ) {
      child.geometry.dispose();
      if (Array.isArray(child.material)) {
        for (const m of child.material) materials.add(m);
      } else if (child.material) {
        materials.add(child.material);
      }
    }
  });
  for (const m of materials) {
    m.dispose();
  }
}
