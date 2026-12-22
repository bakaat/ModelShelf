import { useEffect, useRef } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useApi, useApiClient } from "./context";
import type {
  FolderNode,
  Health,
  Library,
  ListModelsQuery,
  MissingItem,
  ModelDetail,
  ModelSummary,
  MountsResponse,
  Page,
  ScanStatus,
  SessionInfo,
  Settings,
  SettingsValues,
  SetupPayload,
  TagCount,
  User,
} from "./types";

export const queryKeys = {
  health: (base: string) => ["health", base] as const,
  settings: () => ["settings"] as const,
  libraries: () => ["libraries"] as const,
  mounts: (path: string) => ["mounts", path] as const,
  scanStatus: () => ["scanStatus"] as const,
  models: (q: ListModelsQuery) => ["models", q] as const,
  model: (id: number) => ["model", id] as const,
  tags: () => ["tags"] as const,
  folders: () => ["folders"] as const,
  missing: () => ["missing"] as const,
  session: () => ["session"] as const,
  users: () => ["users"] as const,
};

export function useHealth(options?: { pollWhenDbDown?: boolean }) {
  const { base, client } = useApi();
  return useQuery({
    queryKey: queryKeys.health(client.base),
    queryFn: () => client.get<Health>("/api/health"),
    enabled: base !== null,
    retry: false,
    refetchInterval: options?.pollWhenDbDown
      ? (query) => (query.state.data && !query.state.data.db ? 5000 : false)
      : false,
  });
}

export function useSettings() {
  const client = useApiClient();
  return useQuery({
    queryKey: queryKeys.settings(),
    queryFn: () => client.get<Settings>("/api/settings"),
  });
}

export function useLibraries(enabled = true) {
  const client = useApiClient();
  return useQuery({
    queryKey: queryKeys.libraries(),
    queryFn: async () => {
      const res = await client.get<{ libraries: Library[] }>("/api/libraries");
      return res.libraries ?? [];
    },
    enabled,
  });
}

export function useMounts(path: string, enabled = true) {
  const client = useApiClient();
  return useQuery({
    queryKey: queryKeys.mounts(path),
    queryFn: () => client.get<MountsResponse>("/api/mounts", path ? { path } : undefined),
    enabled,
  });
}

export function useScanStatus(enabled = true) {
  const client = useApiClient();
  return useQuery({
    queryKey: queryKeys.scanStatus(),
    queryFn: () => client.get<ScanStatus>("/api/scan/status"),
    refetchInterval: (query) => (query.state.data?.running ? 2000 : false),
    enabled,
  });
}

/** onFinished must be stable between renders. */
export function useRefreshAfterScan(onFinished?: () => void, enabled = true): void {
  const qc = useQueryClient();
  const scanStatus = useScanStatus(enabled);
  const wasRunning = useRef(false);
  const lastCompletedScanId = useRef<number | null>(null);
  const running = Boolean(scanStatus.data?.running);
  const scanId = scanStatus.data?.id ?? null;

  // Refresh catalogue lists whenever a running scan completes or a new completed scan ID appears.
  useEffect(() => {
    const finished = !running && scanId !== null;
    const sawNewCompletion =
      finished &&
      lastCompletedScanId.current !== null &&
      lastCompletedScanId.current !== scanId;
    if ((wasRunning.current && !running) || sawNewCompletion) {
      onFinished?.();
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
  }, [running, scanId, qc, onFinished]);
}

export function useModels(q: ListModelsQuery, enabled = true) {
  const client = useApiClient();
  return useQuery({
    enabled,
    queryKey: queryKeys.models(q),
    queryFn: () => client.get<Page<ModelSummary>>("/api/models", { ...q }),
  });
}

export function useModel(id: number) {
  const client = useApiClient();
  return useQuery({
    queryKey: queryKeys.model(id),
    queryFn: () => client.get<ModelDetail>(`/api/models/${id}`),
    enabled: Number.isFinite(id) && id > 0,
  });
}

export function useTags() {
  const client = useApiClient();
  return useQuery({
    queryKey: queryKeys.tags(),
    queryFn: async () => {
      const res = await client.get<{ tags: TagCount[] }>("/api/tags");
      return res.tags;
    },
  });
}

export function useFolders() {
  const client = useApiClient();
  return useQuery({
    queryKey: queryKeys.folders(),
    queryFn: async () => {
      const res = await client.get<{ folders: FolderNode[] }>("/api/folders");
      return res.folders;
    },
  });
}

export function useMissing() {
  const client = useApiClient();
  return useQuery({
    queryKey: queryKeys.missing(),
    queryFn: async () => {
      const res = await client.get<{ items: MissingItem[] }>("/api/missing");
      return res.items;
    },
  });
}

export function useStartScan() {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => client.send<{ scan_id: number }>("POST", "/api/scan"),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.scanStatus() });
    },
  });
}

export function useScanLibrary() {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => client.send<{ scan_id: number }>("POST", `/api/libraries/${id}/scan`),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.scanStatus() });
    },
  });
}

export function useCompleteSetup() {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (payload: SetupPayload) =>
      client.send<{ completed: boolean }>("POST", "/api/setup", payload),
    onSuccess: async () => {
      qc.setQueriesData<Health>({ queryKey: ["health"] }, (prev) =>
        prev ? { ...prev, setup_completed: true } : prev
      );
      await qc.invalidateQueries({ queryKey: ["health"] });
      void qc.invalidateQueries({ queryKey: queryKeys.session() });
      void qc.invalidateQueries({ queryKey: queryKeys.libraries() });
      void qc.invalidateQueries({ queryKey: queryKeys.settings() });
      void qc.invalidateQueries({ queryKey: queryKeys.scanStatus() });
    },
  });
}

export function useUpdateSettings() {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (patch: Partial<SettingsValues>) =>
      client.send<Settings>("PUT", "/api/settings", patch),
    onSuccess: (updated) => {
      qc.setQueryData(queryKeys.settings(), updated);
      void qc.invalidateQueries({ queryKey: ["health"] });
      void qc.invalidateQueries({ queryKey: ["model"] });
    },
  });
}

export function useAddLibrary() {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (payload: { path: string; label?: string }) =>
      client.send<Library>("POST", "/api/libraries", payload),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.libraries() });
      void qc.invalidateQueries({ queryKey: ["mounts"] });
      void qc.invalidateQueries({ queryKey: ["models"] });
      void qc.invalidateQueries({ queryKey: queryKeys.folders() });
      void qc.invalidateQueries({ queryKey: queryKeys.tags() });
      void qc.invalidateQueries({ queryKey: queryKeys.missing() });
    },
  });
}

export function useRenameLibrary() {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, label }: { id: number; label: string }) =>
      client.send<Library>("PATCH", `/api/libraries/${id}`, { label }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.libraries() });
      void qc.invalidateQueries({ queryKey: ["models"] });
      void qc.invalidateQueries({ queryKey: ["model"] });
    },
  });
}

export function useRemoveLibrary() {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => client.send<void>("POST", `/api/libraries/${id}/remove`),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.libraries() });
      void qc.invalidateQueries({ queryKey: ["mounts"] });
      void qc.invalidateQueries({ queryKey: ["models"] });
      void qc.invalidateQueries({ queryKey: queryKeys.folders() });
      void qc.invalidateQueries({ queryKey: queryKeys.tags() });
      void qc.invalidateQueries({ queryKey: queryKeys.missing() });
    },
  });
}

export function useDeleteLibraryData() {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, confirm }: { id: number; confirm?: number }) =>
      client.send<void>("DELETE", `/api/libraries/${id}`, undefined, {
        delete_data: true,
        confirm,
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.libraries() });
      void qc.invalidateQueries({ queryKey: ["mounts"] });
      void qc.invalidateQueries({ queryKey: ["models"] });
      void qc.invalidateQueries({ queryKey: queryKeys.folders() });
      void qc.invalidateQueries({ queryKey: queryKeys.tags() });
      void qc.invalidateQueries({ queryKey: queryKeys.missing() });
    },
  });
}

export function useRenameModel(id: number) {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (displayName: string | null) =>
      client.send<ModelDetail>("PATCH", `/api/models/${id}`, { display_name: displayName }),
    onSuccess: (detail) => {
      qc.setQueryData(queryKeys.model(id), detail);
      void qc.invalidateQueries({ queryKey: ["models"] });
      void qc.invalidateQueries({ queryKey: queryKeys.missing() });
    },
  });
}

export function useMarkPrinted(id: number) {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (printedAt?: string) =>
      client.send<void>(
        "PUT",
        `/api/models/${id}/printed`,
        printedAt ? { printed_at: printedAt } : undefined
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.model(id) });
      void qc.invalidateQueries({ queryKey: ["models"] });
    },
  });
}

export function useSetCover(id: number) {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (fileId: number) => client.send<void>("PUT", `/api/models/${id}/cover`, { file_id: fileId }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.model(id) });
      void qc.invalidateQueries({ queryKey: ["models"] });
    },
  });
}

export function useUnmarkPrinted(id: number) {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => client.send<void>("DELETE", `/api/models/${id}/printed`),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.model(id) });
      void qc.invalidateQueries({ queryKey: ["models"] });
    },
  });
}

export function useSetTags(id: number) {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (tags: string[]) =>
      client.send<{ tags: string[] }>("PUT", `/api/models/${id}/tags`, tags),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.model(id) });
      void qc.invalidateQueries({ queryKey: ["models"] });
      void qc.invalidateQueries({ queryKey: queryKeys.tags() });
    },
  });
}

export function useMigrateMissing() {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ missingId, targetId }: { missingId: number; targetId: number }) =>
      client.send<void>("POST", `/api/missing/${missingId}/migrate`, {
        target_model_id: targetId,
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.missing() });
      void qc.invalidateQueries({ queryKey: ["models"] });
      void qc.invalidateQueries({ queryKey: ["model"] });
      void qc.invalidateQueries({ queryKey: queryKeys.tags() });
    },
  });
}

export function useDismissMissing() {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ missingId, candidateId }: { missingId: number; candidateId: number }) =>
      client.send<void>("POST", `/api/missing/${missingId}/dismiss`, {
        candidate_model_id: candidateId,
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.missing() });
    },
  });
}

export function useDeleteMissing() {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (missingId: number) => client.send<void>("DELETE", `/api/missing/${missingId}`),
    onSuccess: (_data, missingId) => {
      void qc.invalidateQueries({ queryKey: queryKeys.missing() });
      void qc.invalidateQueries({ queryKey: ["models"] });
      void qc.invalidateQueries({ queryKey: queryKeys.model(missingId) });
    },
  });
}

const LOGGED_OUT: SessionInfo = { user: null, allow_signup: false };

export function useSession() {
  const client = useApiClient();
  const q = useQuery({
    queryKey: queryKeys.session(),
    queryFn: () => client.get<SessionInfo>("/api/session"),
    retry: false,
  });
  // A failed session lookup reads as logged out.
  return { ...q, data: q.data ?? (q.isError ? LOGGED_OUT : undefined) };
}

function invalidateAuthScoped(qc: ReturnType<typeof useQueryClient>) {
  void qc.invalidateQueries({ queryKey: queryKeys.session() });
  void qc.invalidateQueries({ queryKey: ["models"] });
  void qc.invalidateQueries({ queryKey: ["model"] });
}

export function useLogin() {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationKey: ["login"],
    mutationFn: (body: { username: string; pin: string }) =>
      client.send<{ user: User }>("POST", "/api/session", body),
    onSuccess: () => invalidateAuthScoped(qc),
  });
}

export function useLogout() {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => client.send<void>("DELETE", "/api/session"),
    onSuccess: () => invalidateAuthScoped(qc),
  });
}

export function useSignup() {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { username: string; name?: string; pin: string }) =>
      client.send<{ user: User }>("POST", "/api/signup", body),
    onSuccess: () => invalidateAuthScoped(qc),
  });
}

export function useUpdateMe() {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { name?: string; username?: string; pin?: string }) =>
      client.send<{ user: User }>("PATCH", "/api/me", body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.session() });
      void qc.invalidateQueries({ queryKey: queryKeys.users() });
      void qc.invalidateQueries({ queryKey: ["models"] });
      void qc.invalidateQueries({ queryKey: ["model"] });
    },
  });
}

export function useUsers(enabled = true) {
  const client = useApiClient();
  return useQuery({
    queryKey: queryKeys.users(),
    queryFn: async () => {
      const res = await client.get<{ users: User[] }>("/api/users");
      return res.users ?? [];
    },
    enabled,
  });
}

export function useCreateUser() {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { username: string; name?: string; pin: string; is_admin: boolean }) =>
      client.send<{ user: User }>("POST", "/api/users", body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.users() });
    },
  });
}

export function useUpdateUser() {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...body }: { id: number; is_admin?: boolean; pin?: string }) =>
      client.send<{ user: User }>("PATCH", `/api/users/${id}`, body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.users() });
      void qc.invalidateQueries({ queryKey: queryKeys.session() });
    },
  });
}

export function useUserCounts(id: number, enabled = true) {
  const client = useApiClient();
  return useQuery({
    queryKey: [...queryKeys.users(), id, "counts"] as const,
    queryFn: () => client.get<{ prints: number }>(`/api/users/${id}/counts`),
    enabled: enabled && Number.isFinite(id) && id > 0,
  });
}

export function useDeleteUser() {
  const client = useApiClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => client.send<void>("DELETE", `/api/users/${id}`),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.users() });
      void qc.invalidateQueries({ queryKey: ["models"] });
      void qc.invalidateQueries({ queryKey: ["model"] });
    },
  });
}
