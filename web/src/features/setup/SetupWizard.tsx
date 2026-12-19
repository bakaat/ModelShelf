import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { useApi } from "../../api/context";
import { useCompleteSetup, useHealth, useLibraries, useMounts, useSettings } from "../../api/hooks";
import type { SettingsValues } from "../../api/types";
import {
  formatLibraryError,
  LibraryManager,
  type WizardLibrary,
} from "../settings/LibraryManager";
import { SettingsForm, unlockedSettingsPatch } from "../settings/SettingsForm";
import { EMPTY_OWNER, OwnerStep, ownerValid, type OwnerDraft } from "./OwnerStep";

type StepName = "Check" | "Owner" | "Libraries" | "Scanning" | "Access";

export function SetupWizard() {
  const navigate = useNavigate();
  const { base } = useApi();
  const settingsQuery = useSettings();
  const rootMounts = useMounts("");
  const completeSetup = useCompleteSetup();
  const upgrade = useHealth().data?.upgrade === true;
  const existing = useLibraries(upgrade);
  const existingLibraries = (existing.data ?? []).filter((l) => l.state === "active");

  const [step, setStep] = useState(0);
  const [owner, setOwner] = useState<OwnerDraft>(EMPTY_OWNER);
  const [libraries, setLibraries] = useState<WizardLibrary[]>([]);
  const [draft, setDraft] = useState<SettingsValues | null>(null);
  const [error, setError] = useState<string | null>(null);

  const crossOrigin = (() => {
    if (!base) return false;
    try {
      return new URL(base, window.location.origin).origin !== window.location.origin;
    } catch {
      return false;
    }
  })();

  if (settingsQuery.data && !draft) {
    const vals = settingsQuery.data.values;
    if (
      crossOrigin &&
      !settingsQuery.data.locked.cors_origins &&
      vals.cors_origins.length === 0
    ) {
      setDraft({ ...vals, cors_origins: [window.location.origin] });
    } else {
      setDraft(vals);
    }
  }

  if (settingsQuery.isError) {
    return (
      <main className="gate-shell">
        <section className="gate-card">
          <h1>Setup</h1>
          <div className="alert-error" role="alert">
            {settingsQuery.error instanceof Error
              ? settingsQuery.error.message
              : "Failed to load settings"}
          </div>
        </section>
      </main>
    );
  }

  if (settingsQuery.isPending || !settingsQuery.data || !draft) {
    return (
      <main className="gate-shell">
        <section className="gate-card">
          <p className="muted">Loading setup…</p>
        </section>
      </main>
    );
  }

  const locked = settingsQuery.data.locked;
  // Upgrade setup keeps its libraries, so Scanning only matters for new ones.
  const steps: StepName[] =
    upgrade && libraries.length === 0
      ? ["Check", "Owner", "Libraries", "Access"]
      : ["Check", "Owner", "Libraries", "Scanning", "Access"];
  const current = steps[step];
  const librariesOk = upgrade || libraries.length > 0;
  const canAdvance =
    current === "Owner" ? ownerValid(owner) : current === "Libraries" ? librariesOk : true;

  const handleFinish = async () => {
    setError(null);
    try {
      await completeSetup.mutateAsync({
        settings: unlockedSettingsPatch(draft, locked),
        libraries: libraries.map((l) => ({ path: l.path, label: l.label })),
        owner: {
          username: owner.username,
          name: owner.name.trim() || undefined,
          pin: owner.pin,
        },
      });
      navigate("/", { replace: true });
    } catch (err) {
      setError(formatLibraryError(err));
    }
  };

  return (
    <main className="gate-shell">
      <section className="gate-card" style={{ maxWidth: 680 }}>
        <picture style={{ display: "block", textAlign: "center" }}>
          <source srcSet="/logo-horizontal-dark.svg" media="(prefers-color-scheme: dark)" />
          <img
            src="/logo-horizontal-light.svg"
            alt="Model Shelf"
            width={320}
            style={{ maxWidth: "100%", height: "auto" }}
          />
        </picture>
        <h1 style={{ fontSize: 18, textAlign: "center", margin: 0 }}>Setup</h1>

        <ol
          className="row"
          style={{ listStyle: "none", margin: 0, padding: 0, gap: 6 }}
          aria-label="Setup steps"
        >
          {steps.map((title, idx) => (
            <li
              key={title}
              className="badge"
              style={{
                background: idx === step ? "var(--accent)" : "var(--sunk)",
                color: idx === step ? "var(--bg)" : "var(--fg)",
                padding: "4px 10px",
              }}
              aria-current={idx === step ? "step" : undefined}
            >
              {title}
            </li>
          ))}
        </ol>

        {error && (
          <div className="alert-error" role="alert">
            {error}
          </div>
        )}

        {current === "Check" && (
          <div className="stack">
            <div className="alert-ok">Database connected and ready.</div>
            <dl
              style={{
                display: "grid",
                gridTemplateColumns: "auto minmax(0, 1fr)",
                gap: "6px 14px",
                margin: 0,
              }}
            >
              <dt className="muted">Database</dt>
              <dd className="mono" style={{ margin: 0 }}>
                {settingsQuery.data.database.host} / {settingsQuery.data.database.name}
              </dd>
              <dt className="muted">Mount base</dt>
              <dd className="mono" style={{ margin: 0 }}>
                {settingsQuery.data.mount_base}
              </dd>
              <dt className="muted">Mounted folders</dt>
              <dd className="mono" style={{ margin: 0 }}>
                {rootMounts.isPending
                  ? "Checking…"
                  : rootMounts.isError
                    ? "Could not inspect mount base"
                    : rootMounts.data.dirs.length > 0
                      ? rootMounts.data.dirs.map((d) => d.name).join(", ")
                      : "No subdirectories found"}
              </dd>
            </dl>
            <p className="muted">
              Model Shelf only reads files under your mount base; it never modifies or deletes your
              3D model folders.
            </p>
          </div>
        )}

        {current === "Owner" && <OwnerStep value={owner} onChange={setOwner} />}

        {current === "Libraries" && (
          <div className="stack">
            <p className="muted">
              {upgrade ? "Add more folders under" : "Choose at least one folder under"}{" "}
              <span className="mono">{settingsQuery.data.mount_base}</span> to scan as a library.
            </p>
            <LibraryManager
              mode="wizard"
              wizardLibraries={libraries}
              existingLibraries={existingLibraries}
              onWizardChange={setLibraries}
            />
          </div>
        )}

        {current === "Scanning" && (
          <SettingsForm value={draft} locked={locked} onChange={setDraft} section="scanning" />
        )}

        {current === "Access" && (
          <div className="stack">
            {crossOrigin &&
              !locked.cors_origins &&
              !draft.cors_origins.includes(window.location.origin) && (
                <div className="alert-warn" role="alert">
                  The API is on a different origin than this page ({window.location.origin}). Include{" "}
                  <span className="mono">{window.location.origin}</span> in Allowed CORS origins or
                  writes will be blocked after setup finishes.
                </div>
              )}
            <SettingsForm value={draft} locked={locked} onChange={setDraft} section="access" />
          </div>
        )}

        <div className="row" style={{ justifyContent: "space-between", marginTop: 8 }}>
          <button
            type="button"
            disabled={step === 0}
            onClick={() => {
              setError(null);
              setStep((s) => s - 1);
            }}
          >
            Back
          </button>
          {step < steps.length - 1 ? (
            <button
              type="button"
              className="primary"
              disabled={!canAdvance}
              onClick={() => {
                setError(null);
                setStep((s) => s + 1);
              }}
            >
              Next
            </button>
          ) : (
            <button
              type="button"
              className="primary"
              disabled={completeSetup.isPending || !librariesOk || !ownerValid(owner)}
              onClick={() => void handleFinish()}
            >
              {completeSetup.isPending ? "Saving…" : "Finish"}
            </button>
          )}
        </div>
      </section>
    </main>
  );
}
