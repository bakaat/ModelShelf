export interface User {
  id: number;
  username: string;
  name: string;
  is_admin: boolean;
  is_owner: boolean;
}

export interface SessionInfo {
  user: User | null;
  allow_signup: boolean;
}

export interface Health {
  status: "ok" | "db_unavailable";
  db: boolean;
  setup_completed: boolean;
  preview_max_mb: number;
  version: string;
  upgrade?: boolean;
}

export interface SettingsValues {
  scan_interval: string;
  scan_on_start: boolean;
  scan_workers: number;
  preview_max_mb: number;
  model_subdir_names: string[];
  /** Absent when the api is older than 0.4.1; treat as empty. */
  model_subdir_contains?: string[];
  cors_origins: string[];
  allow_signup: boolean;
}

export interface Settings {
  values: SettingsValues;
  locked: Record<string, boolean>;
  database: {
    host: string;
    name: string;
  };
  mount_base: string;
}

export interface MountDir {
  name: string;
  path: string;
  is_library: boolean;
  inside_library?: boolean;
}

export interface MountsResponse {
  path: string;
  dirs: MountDir[];
}

export interface Library {
  id: number;
  path: string;
  rel_path: string;
  label: string;
  state: "active" | "removed";
  last_status: "ok" | "unreachable" | "never";
  last_scan_at: string | null;
  model_count: number;
  /** Bytes in present models. Absent when the api is older than 0.7.0. */
  total_size?: number;
  created_at: string;
  removed_at: string | null;
}

export interface DeleteCounts {
  models: number;
  tag_links: number;
  prints: number;
}

export interface ScanStatus {
  id?: number;
  status?: "running" | "ok" | "failed";
  started_at?: string;
  finished_at?: string | null;
  models_found?: number;
  models_new?: number;
  models_missing?: number;
  error?: string;
  running: boolean;
}

export interface PrintedBy {
  user: string;
  printed_at: string;
}

export interface ModelSummary {
  id: number;
  name: string;
  dir_name: string;
  folder: string;
  library_id: number;
  library_label: string;
  status: "present" | "missing";
  tags: string[];
  printed_by: PrintedBy[];
  cover_file_id: number | null;
  file_count: number;
  total_size: number;
  has_zip: boolean;
  created_at: string;
}

export interface FileInfo {
  id: number;
  rel_path: string;
  kind: "model" | "archive" | "image" | "video" | "other";
  size: number;
  mtime: string;
  previewable: boolean;
}

export interface ModelDetail extends ModelSummary {
  path: string;
  display_name: string | null;
  files: FileInfo[];
}

export interface Page<T> {
  items: T[];
  total: number;
  page: number;
  per_page: number;
}

export interface ListModelsQuery {
  q?: string;
  library?: number;
  folder?: string;
  tags?: string[];
  printed?: boolean;
  printed_by?: "me";
  status?: "present" | "missing";
  sort?: "name" | "-name" | "added" | "-added" | "size" | "-size";
  page?: number;
  per_page?: number;
}

export interface TagCount {
  name: string;
  count: number;
}

export interface FolderNode {
  library_id: number;
  path: string;
  count: number;
  children: FolderNode[];
}

export interface SuggestionInfo {
  model: ModelSummary;
  score: number;
  matched: number;
  total: number;
}

export interface MissingItem {
  model: ModelSummary;
  missing_since: string;
  suggestion: SuggestionInfo | null;
}

export interface SetupPayload {
  owner: { username: string; name?: string; pin: string };
  settings: Partial<SettingsValues>;
  libraries: Array<{ path: string; label?: string }>;
}
