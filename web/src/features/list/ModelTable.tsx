import { Link } from "react-router-dom";
import type { ModelSummary } from "../../api/types";
import { formatBytes } from "../../ui/format";
import { formatModelLocation, ModelThumb } from "./ModelGrid";
import { PrintedPill } from "./PrintedPill";

export function ModelTable({ items }: { items: ModelSummary[] }) {
  return (
    <div className="table-wrap">
      <table>
        <thead>
          <tr>
            <th style={{ width: 56 }}>Cover</th>
            <th>Name</th>
            <th>Folder</th>
            <th>Tags</th>
            <th>Status</th>
            <th className="num">Files</th>
            <th className="num">Size</th>
          </tr>
        </thead>
        <tbody>
          {items.map((m) => (
            <tr key={m.id}>
              <td>
                <div className="mini">
                  <ModelThumb model={m} />
                </div>
              </td>
              <td>
                <Link to={`/models/${m.id}`} style={{ fontWeight: 600, color: "inherit" }}>
                  {m.name}
                </Link>
              </td>
              <td className="mono muted" style={{ fontSize: 12 }}>
                {formatModelLocation(m)}
              </td>
              <td>
                <div className="chips">
                  {m.tags.map((t) => (
                    <span key={t} className="chip-static">
                      {t}
                    </span>
                  ))}
                </div>
              </td>
              <td>
                <div className="row" style={{ gap: 4 }}>
                  {m.status === "missing" && <span className="badge badge-missing">Missing</span>}
                  <PrintedPill printedBy={m.printed_by} />
                </div>
              </td>
              <td className="num">{m.file_count}</td>
              <td className="num">{formatBytes(m.total_size)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
