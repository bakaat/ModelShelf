import { Link } from "react-router-dom";
import { useMissing } from "../../api/hooks";

export function MissingBanner() {
  const missing = useMissing();
  const items = missing.data ?? [];
  if (items.length === 0) {
    return null;
  }
  const renameCount = items.filter((item) => item.suggestion != null).length;
  const missingText = `${items.length} ${items.length === 1 ? "model" : "models"} missing`;
  const renameText =
    renameCount > 0
      ? ` · ${renameCount} possible ${renameCount === 1 ? "rename" : "renames"}`
      : "";

  return (
    <div className="banner" role="status">
      <span>
        {missingText}
        {renameText}
      </span>
      <Link to="/missing">Review</Link>
    </div>
  );
}
