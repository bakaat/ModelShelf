import { Link, Navigate } from "react-router-dom";
import { useSession } from "../../api/hooks";
import { Brand } from "../../ui/Brand";
import { AccountControl } from "../auth/AccountControl";
import { AccountSection } from "./AccountSection";

// The logged-in user's own settings, reached from the username in the header.
export function AccountPage() {
  const session = useSession();
  const me = session.data?.user ?? null;

  if (session.isPending || !session.data) return <p className="muted">Loading…</p>;
  if (!me) return <Navigate to="/" replace />;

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
          <span className="muted">/ Account</span>
        </div>
        <div className="row">
          <Link to="/">Catalogue</Link>
          <Link to="/missing">Missing</Link>
          <AccountControl />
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
        <AccountSection user={me} />
      </section>
    </div>
  );
}
