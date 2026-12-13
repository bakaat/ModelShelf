import { useState, type FormEvent } from "react";
import { useRenameModel } from "../../api/hooks";

export function RenameField({
  modelId,
  name,
  dirName,
  displayName,
}: {
  modelId: number;
  name: string;
  dirName: string;
  displayName: string | null;
}) {
  const rename = useRenameModel(modelId);
  const [editing, setEditing] = useState(false);
  const [value, setValue] = useState(displayName ?? name);
  const [error, setError] = useState<string | null>(null);

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    const trimmed = value.trim();
    try {
      await rename.mutateAsync(trimmed ? trimmed : null);
      setEditing(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not rename model");
    }
  };

  const handleReset = async () => {
    setError(null);
    try {
      await rename.mutateAsync(null);
      setValue(dirName);
      setEditing(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not reset name");
    }
  };

  if (!editing) {
    return (
      <div className="dname">
        <h2>{name}</h2>
        <button
          type="button"
          className="edit-link"
          onClick={() => {
            setValue(displayName ?? name);
            setError(null);
            setEditing(true);
          }}
        >
          Rename
        </button>
      </div>
    );
  }

  return (
    <form onSubmit={(e) => void handleSave(e)} className="stack" style={{ gap: 8 }}>
      {error && (
        <div className="alert-error" role="alert">
          {error}
        </div>
      )}
      <div className="row">
        <input
          type="text"
          className="input"
          aria-label="Display name"
          value={value}
          disabled={rename.isPending}
          onChange={(e) => setValue(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Escape") setEditing(false);
          }}
        />
        <button type="submit" className="primary" disabled={rename.isPending}>
          Save
        </button>
        <button type="button" disabled={rename.isPending} onClick={() => setEditing(false)}>
          Cancel
        </button>
        {displayName !== null && (
          <button
            type="button"
            disabled={rename.isPending}
            onClick={() => void handleReset()}
          >
            Reset to folder name
          </button>
        )}
      </div>
    </form>
  );
}
