import { useState } from "react";
import type { SettingsValues } from "../../api/types";

export interface SettingsFormProps {
  value: SettingsValues;
  locked: Record<string, boolean>;
  onChange: (next: SettingsValues) => void;
  section?: "all" | "scanning" | "access" | "signup";
  disabled?: boolean;
}

export function unlockedSettingsPatch(
  values: SettingsValues,
  locked: Record<string, boolean>
): Partial<SettingsValues> {
  const patch: Partial<SettingsValues> = {};
  if (!locked.scan_interval) patch.scan_interval = values.scan_interval;
  if (!locked.scan_on_start) patch.scan_on_start = values.scan_on_start;
  if (!locked.scan_workers) patch.scan_workers = values.scan_workers;
  if (!locked.preview_max_mb) patch.preview_max_mb = values.preview_max_mb;
  if (!locked.model_subdir_names) patch.model_subdir_names = values.model_subdir_names;
  if (!locked.model_subdir_contains && values.model_subdir_contains)
    patch.model_subdir_contains = values.model_subdir_contains;
  if (!locked.cors_origins) patch.cors_origins = values.cors_origins;
  return patch;
}

function parseList(raw: string, pattern: RegExp): string[] {
  return raw
    .split(pattern)
    .map((s) => s.trim())
    .filter(Boolean);
}

function sameList(a: string[], b: string[]): boolean {
  return a.length === b.length && a.every((v, i) => v === b[i]);
}

function LockedBadge({ isLocked }: { isLocked?: boolean }) {
  if (!isLocked) return null;
  return <span className="badge badge-neutral">Set by environment</span>;
}

export function SettingsForm({
  value,
  locked,
  onChange,
  section = "all",
  disabled = false,
}: SettingsFormProps) {
  const [workersText, setWorkersText] = useState(() => String(value.scan_workers));
  const [previewText, setPreviewText] = useState(() => String(value.preview_max_mb));
  const [subdirsText, setSubdirsText] = useState(() => value.model_subdir_names.join(", "));
  const contains = value.model_subdir_contains ?? [];
  const [containsText, setContainsText] = useState(() => contains.join(", "));
  const [originsText, setOriginsText] = useState(() => value.cors_origins.join("\n"));

  // When a value changes from outside (load, save, reset), resync its text
  // field unless the text already means the same thing.
  const [synced, setSynced] = useState(value);
  if (synced.scan_workers !== value.scan_workers) {
    setWorkersText((prev) =>
      Number.parseInt(prev, 10) === value.scan_workers ? prev : String(value.scan_workers)
    );
  }
  if (synced.preview_max_mb !== value.preview_max_mb) {
    setPreviewText((prev) =>
      Number.parseInt(prev, 10) === value.preview_max_mb ? prev : String(value.preview_max_mb)
    );
  }
  if (synced.model_subdir_names !== value.model_subdir_names) {
    setSubdirsText((prev) =>
      sameList(parseList(prev, /,/), value.model_subdir_names)
        ? prev
        : value.model_subdir_names.join(", ")
    );
  }
  if (synced.model_subdir_contains !== value.model_subdir_contains) {
    setContainsText((prev) =>
      sameList(parseList(prev, /,/), contains) ? prev : contains.join(", ")
    );
  }
  if (synced.cors_origins !== value.cors_origins) {
    setOriginsText((prev) =>
      sameList(parseList(prev, /[\n,]/), value.cors_origins)
        ? prev
        : value.cors_origins.join("\n")
    );
  }
  if (synced !== value) setSynced(value);

  const showScanning = section === "all" || section === "scanning";
  const showAccess = section === "all" || section === "access";
  const showSignup = section === "signup";

  return (
    <div className="stack" style={{ gap: 16 }}>
      {showScanning && (
        <div className="stack" style={{ gap: 12 }}>
          <label className="stack" style={{ gap: 4 }}>
            <span className="row">
              <span>Scan interval</span>
              <LockedBadge isLocked={locked.scan_interval} />
            </span>
            <input
              type="text"
              className="input mono"
              value={value.scan_interval}
              disabled={Boolean(locked.scan_interval)}
              onChange={(e) => onChange({ ...value, scan_interval: e.target.value })}
              placeholder="1h (0 disables)"
            />
            <span className="muted" style={{ fontSize: 12 }}>
              Go duration (e.g. 30m, 1h, 6h) or 0 to disable periodic scans.
            </span>
          </label>

          <label className="row">
            <input
              type="checkbox"
              checked={value.scan_on_start}
              disabled={Boolean(locked.scan_on_start)}
              onChange={(e) => onChange({ ...value, scan_on_start: e.target.checked })}
            />
            <span>Scan on start</span>
            <LockedBadge isLocked={locked.scan_on_start} />
          </label>

          <label className="stack" style={{ gap: 4 }}>
            <span className="row">
              <span>Thumbnail workers</span>
              <LockedBadge isLocked={locked.scan_workers} />
            </span>
            <input
              type="number"
              min={1}
              max={16}
              step={1}
              className="input mono"
              value={workersText}
              disabled={Boolean(locked.scan_workers)}
              onChange={(e) => {
                const raw = e.target.value;
                setWorkersText(raw);
                const parsed = Number.parseInt(raw, 10);
                if (Number.isInteger(parsed) && parsed >= 1) {
                  onChange({ ...value, scan_workers: parsed });
                }
              }}
              onBlur={() => {
                const parsed = Number.parseInt(workersText, 10);
                const clamped = Number.isInteger(parsed) ? Math.min(16, Math.max(1, parsed)) : value.scan_workers;
                setWorkersText(String(clamped));
                if (clamped !== value.scan_workers) {
                  onChange({ ...value, scan_workers: clamped });
                }
              }}
            />
          </label>

          <label className="stack" style={{ gap: 4 }}>
            <span className="row">
              <span>Preview max size (MB)</span>
              <LockedBadge isLocked={locked.preview_max_mb} />
            </span>
            <input
              type="number"
              min={1}
              max={10000}
              step={1}
              className="input mono"
              value={previewText}
              disabled={Boolean(locked.preview_max_mb)}
              onChange={(e) => {
                const raw = e.target.value;
                setPreviewText(raw);
                const parsed = Number.parseInt(raw, 10);
                if (Number.isInteger(parsed) && parsed >= 1) {
                  onChange({ ...value, preview_max_mb: parsed });
                }
              }}
              onBlur={() => {
                const parsed = Number.parseInt(previewText, 10);
                const clamped = Number.isInteger(parsed) ? Math.min(10000, Math.max(1, parsed)) : value.preview_max_mb;
                setPreviewText(String(clamped));
                if (clamped !== value.preview_max_mb) {
                  onChange({ ...value, preview_max_mb: clamped });
                }
              }}
            />
          </label>

          <label className="stack" style={{ gap: 4 }}>
            <span className="row">
              <span>Generic model subfolder names</span>
              <LockedBadge isLocked={locked.model_subdir_names} />
            </span>
            <input
              type="text"
              className="input mono"
              value={subdirsText}
              disabled={Boolean(locked.model_subdir_names)}
              onChange={(e) => {
                const raw = e.target.value;
                setSubdirsText(raw);
                onChange({ ...value, model_subdir_names: parseList(raw, /,/) });
              }}
            />
            <span className="muted" style={{ fontSize: 12 }}>
              Comma-separated folder names (e.g. stl, parts, supported) promoted to their parent
              model.
            </span>
          </label>

          {/* An api older than 0.4.1 omits this list and would reject it on save. */}
          {value.model_subdir_contains !== undefined && (
            <label className="stack" style={{ gap: 4 }}>
              <span className="row">
                <span>Generic subfolder name contains</span>
                <LockedBadge isLocked={locked.model_subdir_contains} />
              </span>
              <input
                type="text"
                className="input mono"
                value={containsText}
                disabled={Boolean(locked.model_subdir_contains)}
                onChange={(e) => {
                  const raw = e.target.value;
                  setContainsText(raw);
                  onChange({ ...value, model_subdir_contains: parseList(raw, /,/) });
                }}
              />
              <span className="muted" style={{ fontSize: 12 }}>
                Comma-separated text (e.g. support). A subfolder whose name contains any of these
                is promoted to its parent model, like the names above. It matches anywhere in the
                name: stl would also match Castle. Leave empty to turn off.
              </span>
            </label>
          )}
        </div>
      )}

      {showSignup && (
        <label className="row">
          <input
            type="checkbox"
            checked={value.allow_signup}
            disabled={disabled || Boolean(locked.allow_signup)}
            onChange={(e) => onChange({ ...value, allow_signup: e.target.checked })}
          />
          <span>Allow sign-up from the login popup</span>
          <LockedBadge isLocked={locked.allow_signup} />
        </label>
      )}

      {showAccess && (
        <div className="stack" style={{ gap: 12 }}>
          <label className="stack" style={{ gap: 4 }}>
            <span className="row">
              <span>Allowed CORS origins</span>
              <LockedBadge isLocked={locked.cors_origins} />
            </span>
            <textarea
              rows={3}
              className="input mono"
              value={originsText}
              disabled={Boolean(locked.cors_origins)}
              placeholder={"https://models.example.lan\n(leave empty for same-origin Docker mode)"}
              onChange={(e) => {
                const raw = e.target.value;
                setOriginsText(raw);
                onChange({ ...value, cors_origins: parseList(raw, /[\n,]/) });
              }}
            />
            <span className="muted" style={{ fontSize: 12 }}>
              Only needed when the web UI and API live on different origins (e.g. Nginx Proxy
              Manager). One origin per line.
            </span>
          </label>
        </div>
      )}
    </div>
  );
}
