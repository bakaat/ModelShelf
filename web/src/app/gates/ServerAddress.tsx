import { useState, type FormEvent } from "react";
import { useApi } from "../../api/context";
import { SERVER_KEY } from "../../config";

export function ServerAddress({
  onRetry,
  errorDetail,
}: {
  onRetry: () => void;
  errorDetail?: string;
}) {
  const { base, setApiBase, resetApiBase } = useApi();
  const [input, setInput] = useState(base ?? "");
  const [error, setError] = useState<string | null>(null);

  const hasStoredBase = (() => {
    try {
      return Boolean(window.localStorage.getItem(SERVER_KEY));
    } catch {
      return false;
    }
  })();

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    try {
      const saved = setApiBase(input);
      if (saved === base) {
        onRetry();
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Invalid server address");
    }
  };

  return (
    <main className="gate-shell">
      <section className="gate-card">
        <h1>Enter server address</h1>
        <p className="muted">
          Could not reach the Model Shelf API{base ? ` at ${base}` : " on this origin"}. If you
          host the API at a separate URL (for example behind Nginx Proxy Manager), enter its base
          address below.
        </p>
        {errorDetail && <div className="alert-warn">{errorDetail}</div>}
        {error && (
          <div className="alert-error" role="alert">
            {error}
          </div>
        )}
        <form onSubmit={handleSubmit} className="stack" noValidate>
          <label className="stack" style={{ gap: 6 }}>
            <span>API URL</span>
            <input
              type="url"
              className="input mono"
              placeholder="https://models-api.example.lan"
              value={input}
              onChange={(e) => setInput(e.target.value)}
              required
            />
          </label>
          <div className="row">
            <button type="submit" className="primary">
              Save and connect
            </button>
            <button type="button" onClick={onRetry}>
              Retry
            </button>
            {hasStoredBase && (
              <button
                type="button"
                onClick={() => {
                  resetApiBase();
                  setInput("");
                  setError(null);
                }}
              >
                Use same origin
              </button>
            )}
          </div>
        </form>
      </section>
    </main>
  );
}
