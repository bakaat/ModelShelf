export function DbUnavailable({
  onRetry,
  isFetching,
}: {
  onRetry: () => void;
  isFetching?: boolean;
}) {
  return (
    <main className="gate-shell">
      <section className="gate-card" aria-live="polite">
        <h1>Can&apos;t reach the database</h1>
        <p className="muted">
          The Model Shelf API is running, but it cannot connect to PostgreSQL yet. Check that your
          database container is healthy and verify these environment variables on the API container:
        </p>
        <div className="alert-warn mono">
          DB_HOST, DB_PORT, DB_NAME, DB_USER, DB_PASSWORD, DB_SSLMODE / DATABASE_URL
        </div>
        <p className="muted">Retrying automatically every 5 seconds…</p>
        <div className="row">
          <button type="button" className="primary" onClick={onRetry} disabled={isFetching}>
            {isFetching ? "Checking…" : "Retry now"}
          </button>
        </div>
      </section>
    </main>
  );
}
