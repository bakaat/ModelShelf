import { useEffect, useState, type FormEvent } from "react";
import { useLogin, useSignup } from "../../api/hooks";

export interface LoginDialogProps {
  open: boolean;
  onClose: () => void;
  allowSignup: boolean;
}

export function LoginDialog({ open, onClose, allowSignup }: LoginDialogProps) {
  const login = useLogin();
  const signup = useSignup();
  const [mode, setMode] = useState<"login" | "signup">("login");
  const [username, setUsername] = useState("");
  const [name, setName] = useState("");
  const [pin, setPin] = useState("");
  const [pin2, setPin2] = useState("");
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);

  if (!open) return null;

  const signingUp = mode === "signup" && allowSignup;
  const busy = login.isPending || signup.isPending;

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    try {
      if (signingUp) {
        if (pin !== pin2) {
          setError("PINs do not match");
          return;
        }
        await signup.mutateAsync({ username, name: name.trim() || undefined, pin });
      } else {
        await login.mutateAsync({ username, pin });
      }
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not sign in");
    }
  };

  const title = signingUp ? "Create account" : "Log in";

  return (
    <div
      className="dialog-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label={title}
      onClick={(e) => {
        if (e.target === e.currentTarget && !busy) onClose();
      }}
    >
      <form className="gate-card stack" style={{ maxWidth: 360 }} onSubmit={(e) => void submit(e)}>
        <h2 style={{ margin: 0, fontSize: 18 }}>{title}</h2>
        {error && (
          <div className="alert-error" role="alert">
            {error}
          </div>
        )}
        <label className="stack" style={{ gap: 4 }}>
          Username
          <input
            className="input"
            value={username}
            maxLength={32}
            autoComplete="username"
            autoFocus
            onChange={(e) => setUsername(e.target.value)}
          />
        </label>
        {signingUp && (
          <label className="stack" style={{ gap: 4 }}>
            Name (optional)
            <input
              className="input"
              value={name}
              maxLength={64}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
        )}
        <label className="stack" style={{ gap: 4 }}>
          PIN
          <input
            className="input"
            type="password"
            inputMode="numeric"
            maxLength={4}
            autoComplete={signingUp ? "new-password" : "current-password"}
            value={pin}
            onChange={(e) => setPin(e.target.value)}
          />
        </label>
        {signingUp && (
          <label className="stack" style={{ gap: 4 }}>
            Repeat PIN
            <input
              className="input"
              type="password"
              inputMode="numeric"
              maxLength={4}
              autoComplete="new-password"
              value={pin2}
              onChange={(e) => setPin2(e.target.value)}
            />
          </label>
        )}
        <div className="row" style={{ justifyContent: "space-between" }}>
          <button type="button" onClick={onClose} disabled={busy}>
            Cancel
          </button>
          <button type="submit" className="primary" disabled={busy}>
            {title}
          </button>
        </div>
        {allowSignup && (
          <button
            type="button"
            className="link"
            style={{ background: "none", border: 0, padding: 0, color: "var(--accent, inherit)", textDecoration: "underline", cursor: "pointer", alignSelf: "flex-start" }}
            onClick={() => {
              setMode(signingUp ? "login" : "signup");
              setError(null);
            }}
          >
            {signingUp ? "Back to log in" : "Create account"}
          </button>
        )}
      </form>
    </div>
  );
}
