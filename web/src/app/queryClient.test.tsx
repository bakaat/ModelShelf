import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { ApiClientProvider } from "../api/context";
import { useModels, useSession } from "../api/hooks";
import { sessionJson, standardUser } from "../test/session";
import { createQueryClient } from "./queryClient";

function Probe() {
  useSession();
  const models = useModels({});
  return <p>{models.isError ? "models failed" : "models loading"}</p>;
}

afterEach(() => vi.unstubAllGlobals());

it("refetches the session when another request answers 401", async () => {
  let sessionCalls = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn().mockImplementation((url: string) => {
      if (url === "/api/session") {
        sessionCalls++;
        return Promise.resolve(sessionJson(standardUser));
      }
      return Promise.resolve(
        new Response(JSON.stringify({ error: { code: "unauthenticated", message: "Log in" } }), {
          status: 401,
          headers: { "Content-Type": "application/json" },
        })
      );
    })
  );
  const qc = createQueryClient();
  qc.setDefaultOptions({ queries: { retry: false } });
  render(
    <QueryClientProvider client={qc}>
      <ApiClientProvider initialBase="">
        <Probe />
      </ApiClientProvider>
    </QueryClientProvider>
  );
  expect(await screen.findByText("models failed")).toBeInTheDocument();
  await waitFor(() => expect(sessionCalls).toBe(2));
});
