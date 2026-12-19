import { Brand } from "../../ui/Brand";
import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { ApiError } from "../../api/client";
import { queryKeys, useScanStatus, useSession, useStartScan } from "../../api/hooks";
import { AccountControl } from "../auth/AccountControl";

export interface TopBarProps {
  search: string;
  onSearchChange: (q: string) => void;
}

export function TopBar({ search, onSearchChange }: TopBarProps) {
  const qc = useQueryClient();
  const scanStatus = useScanStatus();
  const startScan = useStartScan();
  const isAdmin = Boolean(useSession().data?.user?.is_admin);
  const [scanMsg, setScanMsg] = useState<string | null>(null);
  const [draftSearch, setDraftSearch] = useState(search);
  const wasRunning = useRef(false);
  const lastCompletedScanId = useRef<number | null>(null);

  const running = Boolean(scanStatus.data?.running);
  const scanId = scanStatus.data?.id ?? null;

  // Sync local search input when URL changes externally (e.g. Clear filters or Back).
  const [syncedSearch, setSyncedSearch] = useState(search);
  if (search !== syncedSearch) {
    setSyncedSearch(search);
    setDraftSearch(search);
  }

  // Debounce search query updates to avoid API/history spam on every keystroke.
  useEffect(() => {
    if (draftSearch === search) return;
    const handle = window.setTimeout(() => {
      onSearchChange(draftSearch);
    }, 200);
    return () => window.clearTimeout(handle);
  }, [draftSearch, search, onSearchChange]);

  // Refresh catalogue lists whenever a running scan completes or a new completed scan ID appears.
  useEffect(() => {
    const finished = !running && scanId !== null;
    const sawNewCompletion =
      finished &&
      lastCompletedScanId.current !== null &&
      lastCompletedScanId.current !== scanId;
    if ((wasRunning.current && !running) || sawNewCompletion) {
      setScanMsg(null);
      void qc.invalidateQueries({ queryKey: ["models"] });
      void qc.invalidateQueries({ queryKey: queryKeys.folders() });
      void qc.invalidateQueries({ queryKey: queryKeys.tags() });
      void qc.invalidateQueries({ queryKey: queryKeys.missing() });
      void qc.invalidateQueries({ queryKey: queryKeys.libraries() });
    }
    if (finished) {
      lastCompletedScanId.current = scanId;
    }
    wasRunning.current = running;
  }, [running, scanId, qc]);

  const handleRescan = async () => {
    setScanMsg(null);
    try {
      await startScan.mutateAsync();
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        setScanMsg("A scan is already running");
        void qc.invalidateQueries({ queryKey: queryKeys.scanStatus() });
        return;
      }
      setScanMsg(err instanceof Error ? err.message : "Could not start scan");
    }
  };

  const summary = (() => {
    const data = scanStatus.data;
    if (!data) return "";
    if (data.running) {
      return `Scanning…${data.models_found ? ` (${data.models_found} found)` : ""}`;
    }
    if (data.status === "failed") {
      return data.error || "Last scan failed";
    }
    if (data.finished_at || data.models_found !== undefined) {
      let timePart = "last scan";
      if (data.finished_at) {
        const d = new Date(data.finished_at);
        if (!Number.isNaN(d.getTime())) {
          timePart = `last scan ${d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}`;
        }
      }
      const countPart =
        data.models_found !== undefined
          ? ` · ${data.models_found} ${data.models_found === 1 ? "model" : "models"}`
          : "";
      return `${timePart}${countPart}`;
    }
    return "No scan yet";
  })();

  const warningText =
    !running && scanStatus.data?.status === "ok" && scanStatus.data.error
      ? scanStatus.data.error
      : null;

  return (
    <header className="topbar">
      <Brand />
      <input
        type="search"
        className="search"
        placeholder="Search names, tags…"
        aria-label="Search models"
        value={draftSearch}
        onChange={(e) => {
          const val = e.target.value;
          setDraftSearch(val);
          if (val === "") {
            onSearchChange("");
          }
        }}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            onSearchChange(draftSearch);
          }
        }}
      />
      {summary && <span className="scan-summary">{summary}</span>}
      {warningText && (
        <span className="badge badge-missing" title={warningText}>
          Unreachable library
        </span>
      )}
      {scanMsg && (
        <span className="badge badge-missing" role="status">
          {scanMsg}
        </span>
      )}
      {isAdmin && (
        <button
          type="button"
          className="primary"
          disabled={running || startScan.isPending}
          onClick={() => void handleRescan()}
        >
          {running ? "Scanning…" : "Rescan"}
        </button>
      )}
      <AccountControl />
    </header>
  );
}
