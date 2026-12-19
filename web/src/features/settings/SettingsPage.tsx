import { Brand } from "../../ui/Brand";
import { AccountControl } from "../auth/AccountControl";
import { useState, type FormEvent } from "react";
import { Link, Navigate, useSearchParams } from "react-router-dom";
import { useApi } from "../../api/context";
import { useSession, useSettings, useUpdateSettings } from "../../api/hooks";
import type { SettingsValues, User } from "../../api/types";
import { SERVER_KEY } from "../../config";
import { AccountSection } from "./AccountSection";
import { UsersSection } from "./UsersSection";
import { LibraryManager } from "./LibraryManager";
import { SettingsForm, unlockedSettingsPatch } from "./SettingsForm";

type Tab = "general" | "account" | "users";

const TAB_LABELS: Record<Tab, string> = { general: "General", account: "Account", users: "Users" };

function UsersTab({ self }: { self: User }) {
  const settingsQuery = useSettings();
  // The sign-up switch saves on its own, apart from the Save settings form.
  const signupUpdate = useUpdateSettings();

  return (
    <>
      <section
        className="stack"
        style={{
          padding: 18,
          background: "var(--surface)",
          border: "1px solid var(--line)",
          borderRadius: 10,
        }}
      >
        <UsersSection self={self} />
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
          <SettingsForm
            value={settingsQuery.data.values}
            locked={settingsQuery.data.locked}
            section="signup"
            disabled={signupUpdate.isPending}
            onChange={(next) => signupUpdate.mutate({ allow_signup: next.allow_signup })}
          />
          {signupUpdate.isError && (
            <div className="alert-error" role="alert">
              {signupUpdate.error instanceof Error
                ? signupUpdate.error.message
                : "Could not save sign-up setting"}
            </div>
          )}
        </section>
      )}
    </>
  );
}

function GeneralTab() {
  const { base, resetApiBase } = useApi();
  const settingsQuery = useSettings();
  const updateSettings = useUpdateSettings();

  const [draft, setDraft] = useState<SettingsValues | null>(null);
  const [dirty, setDirty] = useState(false);
  const [savedMsg, setSavedMsg] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  if (settingsQuery.data && !dirty && draft !== settingsQuery.data.values) {
    setDraft(settingsQuery.data.values);
  }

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
    <>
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
    </>
  );
}

export function SettingsPage() {
  const session = useSession();
  const [params, setParams] = useSearchParams();
  const me = session.data?.user ?? null;

  if (session.isPending || !session.data) return <p className="muted">Loading…</p>;
  if (!me) return <Navigate to="/" replace />;

  const tabs: Tab[] = me.is_admin ? ["general", "account", "users"] : ["account"];
  const requested = params.get("tab") as Tab | null;
  const tab: Tab = requested && tabs.includes(requested) ? requested : tabs[0];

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
          <Brand />
          <span className="muted">/ Settings</span>
        </div>
        <div className="row">
          <Link to="/">Catalogue</Link>
          <Link to="/missing">Missing</Link>
          <AccountControl showSettings={false} />
        </div>
      </header>

      {tabs.length > 1 && (
        <div role="tablist" aria-label="Settings sections" className="row" style={{ gap: 6 }}>
          {tabs.map((t) => (
            <button
              key={t}
              type="button"
              role="tab"
              id={`settings-tab-${t}`}
              aria-selected={t === tab}
              aria-controls="settings-panel"
              className={t === tab ? "primary" : undefined}
              onClick={() => setParams({ tab: t }, { replace: true })}
            >
              {TAB_LABELS[t]}
            </button>
          ))}
        </div>
      )}

      <div
        id="settings-panel"
        className="stack"
        {...(tabs.length > 1 && { role: "tabpanel", "aria-labelledby": `settings-tab-${tab}` })}
      >
        {tab === "general" && <GeneralTab />}
        {tab === "account" && (
          <section
            className="stack"
            style={{
              padding: 18,
              background: "var(--surface)",
              border: "1px solid var(--line)",
              borderRadius: 10,
            }}
          >
            <AccountSection user={me} />
          </section>
        )}
        {tab === "users" && <UsersTab self={me} />}
      </div>
    </div>
  );
}
