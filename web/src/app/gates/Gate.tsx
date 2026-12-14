import type { ReactNode } from "react";
import { Navigate } from "react-router-dom";
import { useApi } from "../../api/context";
import { useHealth } from "../../api/hooks";
import { DbUnavailable } from "./DbUnavailable";
import { ServerAddress } from "./ServerAddress";

export function Gate({
  children,
  allowSetup = false,
}: {
  children: ReactNode;
  allowSetup?: boolean;
}) {
  const { base } = useApi();
  const health = useHealth({ pollWhenDbDown: true });

  // A failed refetch keeps the last good data: don't tear down the page
  // (open viewer, unsaved settings) for one blip.
  if (base === null || (health.isError && !health.data)) {
    return (
      <ServerAddress
        onRetry={() => void health.refetch()}
        errorDetail={health.error instanceof Error ? health.error.message : undefined}
      />
    );
  }

  if (health.isPending || !health.data) {
    return (
      <main className="gate-shell">
        <section className="gate-card">
          <p className="muted">Connecting to Model Shelf…</p>
        </section>
      </main>
    );
  }

  if (!health.data.db) {
    return <DbUnavailable onRetry={() => void health.refetch()} isFetching={health.isFetching} />;
  }

  if (!health.data.setup_completed && !allowSetup) {
    return <Navigate to="/setup" replace />;
  }

  if (health.data.setup_completed && allowSetup) {
    return <Navigate to="/" replace />;
  }

  return <>{children}</>;
}
