import { useEffect, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { useApi } from "../../api/context";
import { useSettings, useUpdateSettings } from "../../api/hooks";
import type { SettingsValues } from "../../api/types";
import { SERVER_KEY } from "../../config";
import { LibraryManager } from "./LibraryManager";
import { SettingsForm, unlockedSettingsPatch } from "./SettingsForm";

export function SettingsPage() {
  const { base, resetApiBase } = useApi();
  const settingsQuery = useSettings();
  const updateSettings = useUpdateSettings();

  const [draft, setDraft] = useState<SettingsValues | null>(null);
  const [dirty, setDirty] = useState(false);
  const [savedMsg, setSavedMsg] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (settingsQuery.data && !dirty) {
      setDraft(settingsQuery.data.values);
    }
  }, [settingsQuery.data, dirty]);

  const hasStoredBase = (() => {
    try {
      return Boolean(window.localStorage.getItem(SERVER_KEY));
    } catch {
      return false;
    }
  })();

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    if (!draft || !settingsQuery.data) return;
    setError(null);
    setSavedMsg(null);
    const patch = unlockedSettingsPatch(draft, settingsQuery.data.locked);
    if (Object.keys(patch).length === 0) return;

    try {
      const updated = await updateSettings.mutateAsync(patch);
      setDraft(updated.values);
      setDirty(false);
      setSavedMsg("Settings saved.");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not save settings");
    }
  };

  const onDraftChange = (next: SettingsValues) => {
    setSavedMsg(null);
    setDirty(true);
    setDraft(next);
  };

  const allLocked =
    settingsQuery.data !== undefined &&
    Object.keys(unlockedSettingsPatch(settingsQuery.data.values, settingsQuery.data.locked))
      .length === 0;

  return (
    <div style={{ maxWidth: 920, margin: "0 auto", padding: "16px" }} className="stack">
      <header
        className="row"
        style={{
          justifyContent: "space-between",
          padding: "10px 14px",
          background: "var(--surface)",
          border: "1px solid var(--line)",
          borderRadius: 10,
        }}
      >
        <div className="row" style={{ gap: 14 }}>
          <Link
            to="/"
            style={{
              textDecoration: "none",
              color: "inherit",
              fontWeight: 700,
              fontFamily: "var(--f-display)",
              fontSize: 17,
            }}
          >
            Model Shelf
          </Link>
          <span className="muted">/ Settings</span>
        </div>
        <div className="row">
          <Link to="/">Catalogue</Link>
          <Link to="/missing">Missing</Link>
        </div>
      </header>

      <section
        className="stack"
        style={{
          padding: 18,
          background: "var(--surface)",
          border: "1px solid var(--line)",
          borderRadius: 10,
        }}
      >
        <LibraryManager mode="settings" />
      </section>

      <section
        className="stack"
        style={{
          padding: 18,
          background: "var(--surface)",
          border: "1px solid var(--line)",
          borderRadius: 10,
        }}
      >
        <h2 style={{ margin: 0, fontSize: 16 }}>Application settings</h2>
        {settingsQuery.isPending && <p className="muted">Loading settings…</p>}
        {settingsQuery.isError && (
          <div className="alert-error" role="alert">
            {settingsQuery.error instanceof Error
              ? settingsQuery.error.message
              : "Failed to load settings"}
          </div>
        )}
        {error && (
          <div className="alert-error" role="alert">
            {error}
          </div>
        )}
        {savedMsg && <div className="alert-ok">{savedMsg}</div>}
        {settingsQuery.data && draft && (
          <form onSubmit={(e) => void handleSave(e)} className="stack">
            <h3 style={{ margin: 0, fontSize: 14 }}>Scanning</h3>
            <SettingsForm
              value={draft}
              locked={settingsQuery.data.locked}
              onChange={onDraftChange}
              section="scanning"
            />
            <h3 style={{ margin: 0, fontSize: 14 }}>Access</h3>
            <SettingsForm
              value={draft}
              locked={settingsQuery.data.locked}
              onChange={onDraftChange}
              section="access"
            />
            <div className="row">
              <button
                type="submit"
                className="primary"
                disabled={updateSettings.isPending || allLocked}
              >
                {updateSettings.isPending ? "Saving…" : "Save settings"}
              </button>
              {allLocked && (
                <span className="muted" style={{ fontSize: 12 }}>
                  All settings are controlled by environment variables.
                </span>
              )}
            </div>
          </form>
        )}
      </section>

      {settingsQuery.data && (
        <section
          className="stack"
          style={{
            padding: 18,
            background: "var(--surface)",
            border: "1px solid var(--line)",
            borderRadius: 10,
          }}
        >
          <h2 style={{ margin: 0, fontSize: 16 }}>Environment (read-only)</h2>
          <dl
            style={{
              display: "grid",
              gridTemplateColumns: "auto minmax(0, 1fr)",
              gap: "6px 14px",
              margin: 0,
            }}
          >
            <dt className="muted">Database host</dt>
            <dd className="mono" style={{ margin: 0 }}>
              {settingsQuery.data.database.host}
            </dd>
            <dt className="muted">Database name</dt>
            <dd className="mono" style={{ margin: 0 }}>
              {settingsQuery.data.database.name}
            </dd>
            <dt className="muted">Mount base</dt>
            <dd className="mono" style={{ margin: 0 }}>
              {settingsQuery.data.mount_base}
            </dd>
            {base && (
              <>
                <dt className="muted">API address</dt>
                <dd className="mono row" style={{ margin: 0 }}>
                  <span>{base}</span>
                  {hasStoredBase && (
                    <button type="button" onClick={resetApiBase}>
                      Reset server address
                    </button>
                  )}
                </dd>
              </>
            )}
          </dl>
        </section>
      )}
    </div>
  );
}
