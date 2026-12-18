import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { BrowserRouter } from "react-router-dom";
import { ApiClientProvider } from "../api/context";
import { AppFooter } from "../ui/Brand";
import { AppRoutes } from "./routes";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 10_000,
      retry: 1,
    },
  },
});

export function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <ApiClientProvider>
        <BrowserRouter>
          <AppRoutes />
          <AppFooter />
        </BrowserRouter>
      </ApiClientProvider>
    </QueryClientProvider>
  );
}
