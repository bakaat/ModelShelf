import { useId, useState, type KeyboardEvent } from "react";
import { useSetTags, useTags } from "../../api/hooks";

export function TagEditor({
  modelId,
  tags,
  canEdit,
}: {
  modelId: number;
  tags: string[];
  canEdit: boolean;
}) {
  const allTags = useTags();
  const setTags = useSetTags(modelId);
  const [input, setInput] = useState("");
  const [error, setError] = useState<string | null>(null);
  const listId = useId();

  const saveTags = async (next: string[]): Promise<boolean> => {
    setError(null);
    try {
      await setTags.mutateAsync(next);
      return true;
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not update tags");
      return false;
    }
  };

  const addTag = async (raw: string) => {
    const trimmed = raw.trim();
    if (!trimmed) return;
    // The tag filter sends tags comma-joined (?tags=a,b).
    if (trimmed.includes(",")) {
      setError("Tags can't contain commas.");
      return;
    }
    if (tags.some((t) => t.toLowerCase() === trimmed.toLowerCase())) {
      setInput("");
      return;
    }
    const ok = await saveTags([...tags, trimmed]);
    if (ok) {
      setInput("");
    }
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter") {
      e.preventDefault();
      void addTag(input);
    }
  };

  const suggestions = (allTags.data ?? []).filter(
    (t) => !tags.some((existing) => existing.toLowerCase() === t.name.toLowerCase())
  );

  return (
    <div className="stack" style={{ gap: 8 }}>
      <h3 className="section-h">Tags</h3>
      {error && (
        <div className="alert-error" role="alert">
          {error}
        </div>
      )}
      <div className="chips">
        {tags.length === 0 && (
          <span className="muted" style={{ fontSize: 12 }}>
            No tags yet
          </span>
        )}
        {tags.map((tag) => (
          <span key={tag} className="chip-static row" style={{ gap: 4 }}>
            <span>{tag}</span>
            {canEdit && (
              <button
                type="button"
                aria-label={`Remove tag ${tag}`}
                disabled={setTags.isPending}
                style={{ border: 0, background: "none", padding: "0 2px", fontSize: 12 }}
                onClick={() => void saveTags(tags.filter((t) => t !== tag))}
              >
                ×
              </button>
            )}
          </span>
        ))}
      </div>
      {canEdit && (
        <div className="row">
          <input
            type="text"
            className="input"
            aria-label="Add tag"
            list={listId}
            placeholder="Add a tag and press Enter…"
            value={input}
            disabled={setTags.isPending}
            onChange={(e) => setInput(e.target.value)}
            onKeyDown={handleKeyDown}
          />
          <datalist id={listId}>
            {suggestions.map((t) => (
              <option key={t.name} value={t.name} />
            ))}
          </datalist>
          <button
            type="button"
            disabled={setTags.isPending || !input.trim()}
            onClick={() => addTag(input)}
          >
            Add
          </button>
        </div>
      )}
    </div>
  );
}
