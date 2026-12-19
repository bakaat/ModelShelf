import { MutationCache, QueryCache, QueryClient } from "@tanstack/react-query";
import { ApiError } from "../api/client";
import { queryKeys } from "../api/hooks";

// Any 401 means the session is gone: refresh it so the UI reads as logged out.
// The session query itself and the login mutation are excluded (a wrong PIN is a 401).
export function createQueryClient(): QueryClient {
  const client: QueryClient = new QueryClient({
    queryCache: new QueryCache({
      onError: (error, query) => {
        if (error instanceof ApiError && error.status === 401 && query.queryKey[0] !== "session") {
          void client.invalidateQueries({ queryKey: queryKeys.session() });
        }
      },
    }),
    mutationCache: new MutationCache({
      onError: (error, _vars, _ctx, mutation) => {
        if (
          error instanceof ApiError &&
          error.status === 401 &&
          mutation.options.mutationKey?.[0] !== "login"
        ) {
          void client.invalidateQueries({ queryKey: queryKeys.session() });
        }
      },
    }),
    defaultOptions: {
      queries: {
        staleTime: 10_000,
        retry: 1,
      },
    },
  });
  return client;
}
