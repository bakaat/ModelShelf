import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useApiClient } from "../../api/context";
import { queryKeys } from "../../api/hooks";
import type { MissingItem } from "../../api/types";

export type BulkAction = "accept" | "dismiss" | "remove";

export interface BulkResult {
  succeeded: number[];
  failed: number[];
  firstError: string | null;
}

/** Runs call for each id in order, one at a time, and collects failures. */
export async function runBulk(
  ids: number[],
  call: (id: number) => Promise<unknown>,
  onProgress: (done: number, total: number) => void
): Promise<BulkResult> {
  const result: BulkResult = { succeeded: [], failed: [], firstError: null };
  onProgress(0, ids.length);
  for (const [i, id] of ids.entries()) {
    try {
      await call(id);
      result.succeeded.push(id);
    } catch (err) {
      result.failed.push(id);
      result.firstError ??= err instanceof Error ? err.message : "Request failed";
    }
    onProgress(i + 1, ids.length);
  }
  return result;
}

/**
 * Applies a bulk action to missing items through the per-item endpoints.
 * Callers pass only items the action fits: for accept and dismiss every item
 * has a suggestion.
 */
export function useBulkMissing() {
  const client = useApiClient();
  const qc = useQueryClient();
  const [progress, setProgress] = useState<{ done: number; total: number } | null>(null);

  const run = async (action: BulkAction, items: MissingItem[]): Promise<BulkResult> => {
    const byId = new Map(items.map((it) => [it.model.id, it]));
    const call = (id: number) => {
      const target = byId.get(id)?.suggestion?.model.id;
      switch (action) {
        case "accept":
          return client.send<void>("POST", `/api/missing/${id}/migrate`, { target_model_id: target });
        case "dismiss":
          return client.send<void>("POST", `/api/missing/${id}/dismiss`, {
            candidate_model_id: target,
          });
        case "remove":
          return client.send<void>("DELETE", `/api/missing/${id}`);
      }
    };
    try {
      return await runBulk([...byId.keys()], call, (done, total) => setProgress({ done, total }));
    } finally {
      setProgress(null);
      void qc.invalidateQueries({ queryKey: queryKeys.missing() });
      if (action !== "dismiss") {
        void qc.invalidateQueries({ queryKey: ["models"] });
        void qc.invalidateQueries({ queryKey: ["model"] });
      }
      if (action === "accept") {
        void qc.invalidateQueries({ queryKey: queryKeys.tags() });
      }
    }
  };

  return { run, progress };
}
