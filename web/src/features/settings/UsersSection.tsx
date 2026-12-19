import { useState, type FormEvent } from "react";
import {
  useCreateUser,
  useDeleteUser,
  useUpdateUser,
  useUserCounts,
  useUsers,
} from "../../api/hooks";
import type { User } from "../../api/types";
import {
  NAME_ERROR,
  PIN_ERROR,
  USERNAME_ERROR,
  validName,
  validPin,
  validUsername,
} from "./accountRules";

function DeleteConfirm({
  user,
  onDone,
  onError,
}: {
  user: User;
  onDone: () => void;
  onError: (msg: string) => void;
}) {
  const counts = useUserCounts(user.id);
  const del = useDeleteUser();
  return (
    <div className="alert-warn stack" role="alertdialog" aria-label="Confirm user deletion">
      <strong>
        {counts.data
          ? `Delete ${user.username} and ${counts.data.prints} printed records?`
          : "Counting printed records…"}
      </strong>
      <div className="row">
        <button
          type="button"
          className="danger"
          disabled={!counts.data || del.isPending}
          onClick={() =>
            void del.mutateAsync(user.id).then(onDone, (e: unknown) => {
              onError(e instanceof Error ? e.message : "Could not delete user");
              onDone();
            })
          }
        >
          Confirm delete
        </button>
        <button type="button" onClick={onDone}>
          Cancel
        </button>
      </div>
    </div>
  );
}

function PinEditor({
  user,
  onDone,
  onError,
}: {
  user: User;
  onDone: () => void;
  onError: (msg: string) => void;
}) {
  const update = useUpdateUser();
  const [pin, setPin] = useState("");
  const save = async () => {
    if (!validPin(pin)) return onError(PIN_ERROR);
    try {
      await update.mutateAsync({ id: user.id, pin });
      onDone();
    } catch (e) {
      onError(e instanceof Error ? e.message : "Could not set PIN");
    }
  };
  return (
    <div className="row">
      <input
        className="input"
        type="password"
        inputMode="numeric"
        maxLength={4}
        aria-label={`New PIN for ${user.username}`}
        value={pin}
        onChange={(e) => setPin(e.target.value)}
      />
      <button
        type="button"
        className="primary"
        disabled={update.isPending}
        onClick={() => void save()}
      >
        Save PIN
      </button>
      <button type="button" onClick={onDone}>
        Cancel
      </button>
    </div>
  );
}

export function UsersSection({ self }: { self: User }) {
  const users = useUsers();
  const update = useUpdateUser();
  const create = useCreateUser();
  const [error, setError] = useState<string | null>(null);
  const [pinFor, setPinFor] = useState<number | null>(null);
  const [deleting, setDeleting] = useState<User | null>(null);

  const [username, setUsername] = useState("");
  const [name, setName] = useState("");
  const [pin, setPin] = useState("");
  const [type, setType] = useState<"standard" | "admin">("standard");

  const setType_ = async (u: User) => {
    setError(null);
    try {
      await update.mutateAsync({ id: u.id, is_admin: !u.is_admin });
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not change type");
    }
  };

  const add = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!validUsername(username)) return setError(USERNAME_ERROR);
    if (!validName(name)) return setError(NAME_ERROR);
    if (!validPin(pin)) return setError(PIN_ERROR);
    try {
      await create.mutateAsync({
        username,
        name: name.trim() || undefined,
        pin,
        is_admin: type === "admin",
      });
      setUsername("");
      setName("");
      setPin("");
      setType("standard");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not add user");
    }
  };

  return (
    <div className="stack">
      <h2 style={{ margin: 0, fontSize: 16 }}>Users</h2>
      {error && (
        <div className="alert-error" role="alert">
          {error}
        </div>
      )}
      {users.isPending && <p className="muted">Loading users…</p>}
      {users.isError && (
        <div className="alert-error" role="alert">
          {users.error instanceof Error ? users.error.message : "Failed to load users"}
        </div>
      )}
      {deleting && (
        <DeleteConfirm
          key={deleting.id}
          user={deleting}
          onDone={() => setDeleting(null)}
          onError={setError}
        />
      )}
      {users.data && (
        <table style={{ width: "100%", textAlign: "left" }}>
          <thead>
            <tr>
              <th>Username</th>
              <th>Name</th>
              <th>Type</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {users.data.map((u) => (
              <tr key={u.id}>
                <td>
                  {u.username} {u.is_owner && <span className="badge badge-neutral">Owner</span>}
                </td>
                <td>{u.name}</td>
                <td>{u.is_admin ? "Admin" : "Standard"}</td>
                <td>
                  {pinFor === u.id ? (
                    <PinEditor user={u} onDone={() => setPinFor(null)} onError={setError} />
                  ) : (
                    <div className="row">
                      {!u.is_owner && (
                        <button
                          type="button"
                          disabled={update.isPending}
                          onClick={() => void setType_(u)}
                        >
                          {u.is_admin ? "Make standard" : "Make admin"}
                        </button>
                      )}
                      <button type="button" onClick={() => setPinFor(u.id)}>
                        Set PIN
                      </button>
                      {!u.is_owner && u.id !== self.id && (
                        <button type="button" className="danger" onClick={() => setDeleting(u)}>
                          Delete
                        </button>
                      )}
                    </div>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}

      <form className="stack" onSubmit={(e) => void add(e)}>
        <h3 style={{ margin: 0, fontSize: 14 }}>Add user</h3>
        <label className="stack" style={{ gap: 4 }}>
          Username
          <input
            className="input"
            maxLength={32}
            value={username}
            onChange={(e) => setUsername(e.target.value)}
          />
        </label>
        <label className="stack" style={{ gap: 4 }}>
          Name (optional)
          <input className="input" value={name} onChange={(e) => setName(e.target.value)} />
        </label>
        <label className="stack" style={{ gap: 4 }}>
          PIN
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
          Type
          <select
            className="input"
            value={type}
            onChange={(e) => setType(e.target.value as "standard" | "admin")}
          >
            <option value="standard">Standard</option>
            <option value="admin">Admin</option>
          </select>
        </label>
        <div className="row">
          <button type="submit" className="primary" disabled={create.isPending}>
            Add user
          </button>
        </div>
      </form>
    </div>
  );
}
