import type { PrintedBy } from "../../api/types";
import { formatIsoDate } from "../../ui/format";

export function PrintedPill({ printedBy }: { printedBy: PrintedBy[] }) {
  if (!printedBy || printedBy.length === 0) {
    return null;
  }
  const title =
    printedBy.length === 1
      ? `${printedBy[0].user} · ${formatIsoDate(printedBy[0].printed_at)}`
      : printedBy.map((p) => p.user).join(", ");

  return (
    <span className="badge badge-printed" title={title}>
      Printed
    </span>
  );
}
