import { useState, type FormEvent } from "react";
import { useUpdateMe } from "../../api/hooks";
import type { User } from "../../api/types";
import {
  NAME_ERROR,
  PIN_ERROR,
  PIN_MISMATCH,
  USERNAME_ERROR,
  validName,
  validPin,
  validUsername,
} from "./accountRules";

export function AccountSection({ user }: { user: User }) {
  const updateMe = useUpdateMe();
  const [name, setName] = useState(user.name);
  const [username, setUsername] = useState(user.username);
  const [pin, setPin] = useState("");
  const [pin2, setPin2] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setSaved(false);
    setError(null);
    if (!validUsername(username)) return setError(USERNAME_ERROR);
    if (!validName(name)) return setError(NAME_ERROR);
    if (pin !== "" || pin2 !== "") {
      if (!validPin(pin)) return setError(PIN_ERROR);
      if (pin !== pin2) return setError(PIN_MISMATCH);
    }
    const body: { name?: string; username?: string; pin?: string } = {};
    if (name.trim() !== user.name) body.name = name.trim();
    if (username !== user.username) body.username = username;
    if (pin) body.pin = pin;
    try {
      await updateMe.mutateAsync(body);
      setPin("");
      setPin2("");
      setSaved(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not save");
    }
  };

  return (
    <form className="stack" onSubmit={(e) => void submit(e)}>
      <h2 style={{ margin: 0, fontSize: 16 }}>Your account</h2>
      {error && (
        <div className="alert-error" role="alert">
          {error}
        </div>
      )}
      {saved && <div className="alert-ok">Saved.</div>}
      <label className="stack" style={{ gap: 4 }}>
        Name
        <input className="input" value={name} onChange={(e) => setName(e.target.value)} />
      </label>
      <label className="stack" style={{ gap: 4 }}>
        Username
        <input
          className="input"
          value={username}
          maxLength={32}
          autoComplete="username"
          onChange={(e) => setUsername(e.target.value)}
        />
      </label>
      <label className="stack" style={{ gap: 4 }}>
        New PIN
        <input
          className="input"
          type="password"
          inputMode="numeric"
          maxLength={4}
          autoComplete="new-password"
          value={pin}
          onChange={(e) => setPin(e.target.value)}
        />
      </label>
      <label className="stack" style={{ gap: 4 }}>
        Repeat new PIN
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
      <div className="row">
        <button type="submit" className="primary" disabled={updateMe.isPending}>
          Save
        </button>
      </div>
    </form>
  );
}
