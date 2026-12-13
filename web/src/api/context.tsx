import { useQueryClient } from "@tanstack/react-query";
import { createContext, useContext, useMemo, useState, type ReactNode } from "react";
import { clearApiBase, resolveApiBase, saveApiBase } from "../config";
import { createClient, type ApiClient } from "./client";

interface ApiContextValue {
  base: string | null;
  client: ApiClient;
  setApiBase: (url: string) => string;
  resetApiBase: () => void;
}

const ApiContext = createContext<ApiContextValue | null>(null);

export function ApiClientProvider({
  children,
  initialBase,
}: {
  children: ReactNode;
  initialBase?: string | null;
}) {
  const queryClient = useQueryClient();
  const [base, setBase] = useState<string | null>(() =>
    initialBase !== undefined ? initialBase : resolveApiBase(window)
  );

  const value = useMemo<ApiContextValue>(() => {
    const client = createClient(base ?? "");
    return {
      base,
      client,
      setApiBase: (url: string) => {
        const saved = saveApiBase(url);
        if (saved !== base) {
          queryClient.clear();
          setBase(saved);
        }
        return saved;
      },
      resetApiBase: () => {
        clearApiBase();
        const next = resolveApiBase(window);
        if (next !== base) {
          queryClient.clear();
          setBase(next);
        }
      },
    };
  }, [base, queryClient]);

  return <ApiContext.Provider value={value}>{children}</ApiContext.Provider>;
}

export function useApi(): ApiContextValue {
  const ctx = useContext(ApiContext);
  if (!ctx) {
    throw new Error("useApi must be used within ApiClientProvider");
  }
  return ctx;
}

export function useApiClient(): ApiClient {
  return useApi().client;
}
