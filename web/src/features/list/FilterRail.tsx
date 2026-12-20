import { useMemo, useState } from "react";
import { useFolders, useLibraries, useMissing, useTags } from "../../api/hooks";
import type { FolderNode, ListModelsQuery } from "../../api/types";

export interface FilterRailProps {
  query: ListModelsQuery;
  onChange: (patch: Partial<ListModelsQuery>) => void;
  loggedIn?: boolean;
}

// Which folders the user opened or closed, by "<library>:<path>". Folders
// not in the map use the default: library roots open, the rest closed.
type OpenState = Record<string, boolean>;

const OPEN_KEY = "modelshelf.folderTree";

function loadOpen(): OpenState {
  try {
    const parsed: unknown = JSON.parse(window.localStorage.getItem(OPEN_KEY) ?? "{}");
    return typeof parsed === "object" && parsed !== null && !Array.isArray(parsed)
      ? (parsed as OpenState)
      : {};
  } catch {
    return {};
  }
}

function saveOpen(state: OpenState): void {
  try {
    window.localStorage.setItem(OPEN_KEY, JSON.stringify(state));
  } catch {
    // Ignore storage errors.
  }
}

function FolderBranch({
  node,
  depth,
  activeLibrary,
  activeFolder,
  libraryLabels,
  open,
  onToggle,
  onSelect,
}: {
  node: FolderNode;
  depth: number;
  activeLibrary?: number;
  activeFolder?: string;
  libraryLabels: Map<number, string>;
  open: OpenState;
  onToggle: (key: string, open: boolean) => void;
  onSelect: (libraryId: number, folder: string) => void;
}) {
  const key = `${node.library_id}:${node.path}`;
  const inActiveLibrary = activeLibrary === node.library_id;
  const isSelected = inActiveLibrary && (activeFolder ?? "") === node.path;
  // Open the way to the selected folder unless the user closed it.
  const holdsActive =
    inActiveLibrary && node.path !== "" && (activeFolder ?? "").startsWith(`${node.path}/`);
  const isOpen = open[key] ?? (depth === 0 || holdsActive);
  const hasChildren = node.children.length > 0;
  const label = node.path
    ? node.path.split("/").pop() ?? node.path
    : libraryLabels.get(node.library_id) ?? `Library #${node.library_id}`;

  return (
    <>
      <li className="tree-row" style={{ paddingLeft: depth * 12 }}>
        {hasChildren ? (
          <button
            type="button"
            className="tree-chev"
            aria-expanded={isOpen}
            aria-label={`${isOpen ? "Collapse" : "Expand"} ${label}`}
            onClick={() => onToggle(key, !isOpen)}
          >
            <svg width="12" height="12" viewBox="0 0 24 24" aria-hidden="true">
              <path
                d="M9 6l6 6-6 6"
                fill="none"
                stroke="currentColor"
                strokeWidth="2.5"
                strokeLinecap="round"
                strokeLinejoin="round"
              />
            </svg>
          </button>
        ) : (
          <span className="tree-chev" aria-hidden="true" />
        )}
        <button
          type="button"
          className={`tree-btn${isSelected ? " on" : ""}`}
          aria-current={isSelected ? "true" : undefined}
          onClick={() => onSelect(node.library_id, node.path)}
        >
          <span className="tree-label">{label}</span>
          <span className="n">{node.count}</span>
        </button>
      </li>
      {isOpen &&
        node.children.map((child) => (
          <FolderBranch
            key={`${child.library_id}:${child.path}`}
            node={child}
            depth={depth + 1}
            activeLibrary={activeLibrary}
            activeFolder={activeFolder}
            libraryLabels={libraryLabels}
            open={open}
            onToggle={onToggle}
            onSelect={onSelect}
          />
        ))}
    </>
  );
}

export function FilterRail({ query, onChange, loggedIn = false }: FilterRailProps) {
  const folders = useFolders();
  const libraries = useLibraries();
  const tags = useTags();
  const missing = useMissing();
  const [open, setOpen] = useState(loadOpen);

  const toggleFolder = (key: string, isOpen: boolean) => {
    const next = { ...open, [key]: isOpen };
    setOpen(next);
    saveOpen(next);
  };

  const libraryLabels = useMemo(() => {
    const map = new Map<number, string>();
    for (const lib of libraries.data ?? []) {
      map.set(lib.id, lib.label || lib.rel_path || lib.path);
    }
    return map;
  }, [libraries.data]);

  const selectedTags = useMemo(() => query.tags ?? [], [query.tags]);
  const selectedLower = useMemo(
    () => new Set(selectedTags.map((t) => t.toLowerCase())),
    [selectedTags]
  );
  const missingCount = missing.data?.length ?? 0;

  const toggleTag = (name: string) => {
    const lower = name.toLowerCase();
    const next = selectedLower.has(lower)
      ? selectedTags.filter((t) => t.toLowerCase() !== lower)
      : [...selectedTags, name];
    onChange({ tags: next.length > 0 ? next : undefined });
  };

  const allFoldersActive = !query.library && !query.folder;

  return (
    <aside className="rail" aria-label="Filters">
      <div>
        <h4>Folders</h4>
        <ul className="tree">
          <li className="tree-row">
            <span className="tree-chev" aria-hidden="true" />
            <button
              type="button"
              className={`tree-btn${allFoldersActive ? " on" : ""}`}
              aria-current={allFoldersActive ? "true" : undefined}
              onClick={() => onChange({ library: undefined, folder: undefined })}
            >
              <span className="tree-label">All folders</span>
            </button>
          </li>
          {(folders.data ?? []).map((node) => (
            <FolderBranch
              key={`${node.library_id}:${node.path}`}
              node={node}
              depth={0}
              activeLibrary={query.library}
              activeFolder={query.folder}
              libraryLabels={libraryLabels}
              open={open}
              onToggle={toggleFolder}
              onSelect={(library, folder) =>
                onChange({ library, folder: folder || undefined })
              }
            />
          ))}
        </ul>
      </div>

      <div>
        <h4>Printed</h4>
        <div className="seg" role="group" aria-label="Printed filter">
          <button
            type="button"
            className={query.printed === undefined ? "on" : ""}
            aria-pressed={query.printed === undefined}
            onClick={() => onChange({ printed: undefined })}
          >
            All
          </button>
          <button
            type="button"
            className={query.printed === true ? "on" : ""}
            aria-pressed={query.printed === true}
            onClick={() => onChange({ printed: true })}
          >
            Printed
          </button>
          <button
            type="button"
            className={query.printed === false ? "on" : ""}
            aria-pressed={query.printed === false}
            onClick={() => onChange({ printed: false })}
          >
            Not yet
          </button>
        </div>
        {loggedIn && query.printed !== undefined && (
          <div className="seg" role="group" aria-label="Printed by filter" style={{ marginTop: 6 }}>
            <button
              type="button"
              className={query.printed_by === "me" ? "on" : ""}
              aria-pressed={query.printed_by === "me"}
              onClick={() => onChange({ printed_by: "me" })}
            >
              By me
            </button>
            <button
              type="button"
              className={query.printed_by !== "me" ? "on" : ""}
              aria-pressed={query.printed_by !== "me"}
              onClick={() => onChange({ printed_by: undefined })}
            >
              By anyone
            </button>
          </div>
        )}
      </div>

      <div>
        <h4>Tags</h4>
        <div className="chips">
          {(tags.data ?? []).length === 0 && (
            <span className="muted" style={{ fontSize: 12 }}>
              No tags yet
            </span>
          )}
          {(tags.data ?? []).map((t) => {
            const on = selectedLower.has(t.name.toLowerCase());
            return (
              <button
                key={t.name}
                type="button"
                className={`chip${on ? " on" : ""}`}
                aria-pressed={on}
                onClick={() => toggleTag(t.name)}
              >
                {t.name}
              </button>
            );
          })}
        </div>
      </div>

      <div>
        <h4>Status</h4>
        <div className="seg" role="group" aria-label="Status filter">
          <button
            type="button"
            className={query.status !== "missing" ? "on" : ""}
            aria-pressed={query.status !== "missing"}
            onClick={() => onChange({ status: "present" })}
          >
            Present
          </button>
          <button
            type="button"
            className={query.status === "missing" ? "on" : ""}
            aria-pressed={query.status === "missing"}
            onClick={() => onChange({ status: "missing" })}
          >
            Missing{missingCount > 0 ? ` (${missingCount})` : ""}
          </button>
        </div>
      </div>
    </aside>
  );
}
