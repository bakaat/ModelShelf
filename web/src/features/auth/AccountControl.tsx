import { useState } from "react";
import { Link, useLocation, useNavigate } from "react-router-dom";
import { useLogout, useSession } from "../../api/hooks";
import { LoginDialog } from "./LoginDialog";

// Login, or: Settings link (admins only), username (links to /account) · Logout.
export function AccountControl({ showSettings = true }: { showSettings?: boolean }) {
  const session = useSession();
  const logout = useLogout();
  const navigate = useNavigate();
  const location = useLocation();
  const [open, setOpen] = useState(false);

  if (!session.data) return null;
  const { user, allow_signup } = session.data;

  const handleLogout = async () => {
    try {
      await logout.mutateAsync();
    } catch {
      return;
    }
    if (location.pathname === "/settings" || location.pathname === "/account") navigate("/");
  };

  if (!user) {
    return (
      <>
        <button type="button" onClick={() => setOpen(true)}>
          Login
        </button>
        {open && <LoginDialog onClose={() => setOpen(false)} allowSignup={allow_signup} />}
      </>
    );
  }

  return (
    <>
      {showSettings && user.is_admin && (
        <Link to="/settings" style={{ fontSize: 13, fontWeight: 500 }}>
          Settings
        </Link>
      )}
      <span style={{ fontSize: 13 }}>
        <Link to="/account">{user.username}</Link> ·{" "}
        <button
          type="button"
          style={{ background: "none", border: 0, padding: 0, textDecoration: "underline", cursor: "pointer", font: "inherit" }}
          disabled={logout.isPending}
          onClick={() => void handleLogout()}
        >
          Logout
        </button>
      </span>
    </>
  );
}
