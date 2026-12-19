import {
  NAME_ERROR,
  PIN_ERROR,
  PIN_MISMATCH,
  USERNAME_ERROR,
  validName,
  validPin,
  validUsername,
} from "../settings/accountRules";

export interface OwnerDraft {
  username: string;
  name: string;
  pin: string;
  pin2: string;
}

export const EMPTY_OWNER: OwnerDraft = {
  username: "",
  name: "",
  pin: "",
  pin2: "",
};

export function ownerValid(o: OwnerDraft): boolean {
  return validUsername(o.username) && validName(o.name) && validPin(o.pin) && o.pin === o.pin2;
}

export function OwnerStep({
  value,
  onChange,
}: {
  value: OwnerDraft;
  onChange: (next: OwnerDraft) => void;
}) {
  const set = (patch: Partial<OwnerDraft>) => onChange({ ...value, ...patch });
  const errors = {
    username: value.username !== "" && !validUsername(value.username) ? USERNAME_ERROR : null,
    name: !validName(value.name) ? NAME_ERROR : null,
    pin: value.pin !== "" && !validPin(value.pin) ? PIN_ERROR : null,
    pin2:
      value.pin2 !== "" && validPin(value.pin) && value.pin !== value.pin2 ? PIN_MISMATCH : null,
  };
  return (
    <div className="stack">
      <p className="muted">Create the owner account. The owner is always an admin.</p>
      <label className="stack" style={{ gap: 4 }}>
        Username
        <input
          className="input"
          value={value.username}
          maxLength={32}
          autoComplete="username"
          onChange={(e) => set({ username: e.target.value })}
        />
      </label>
      {errors.username && <span className="muted">{errors.username}</span>}
      <label className="stack" style={{ gap: 4 }}>
        Name (optional)
        <input
          className="input"
          value={value.name}
          onChange={(e) => set({ name: e.target.value })}
        />
      </label>
      {errors.name && <span className="muted">{errors.name}</span>}
      <label className="stack" style={{ gap: 4 }}>
        PIN
        <input
          className="input"
          type="password"
          inputMode="numeric"
          maxLength={4}
          autoComplete="new-password"
          value={value.pin}
          onChange={(e) => set({ pin: e.target.value })}
        />
      </label>
      {errors.pin && <span className="muted">{errors.pin}</span>}
      <label className="stack" style={{ gap: 4 }}>
        Repeat PIN
        <input
          className="input"
          type="password"
          inputMode="numeric"
          maxLength={4}
          autoComplete="new-password"
          value={value.pin2}
          onChange={(e) => set({ pin2: e.target.value })}
        />
      </label>
      {errors.pin2 && <span className="muted">{errors.pin2}</span>}
    </div>
  );
}
