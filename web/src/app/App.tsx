import { QueryClientProvider } from "@tanstack/react-query";
import { BrowserRouter } from "react-router-dom";
import { ApiClientProvider } from "../api/context";
import { AppFooter } from "../ui/Brand";
import { createQueryClient } from "./queryClient";
import { AppRoutes } from "./routes";
import { ScrollKeeper } from "./ScrollKeeper";

const queryClient = createQueryClient();

export function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <ApiClientProvider>
        <BrowserRouter>
          <ScrollKeeper />
          <AppRoutes />
          <AppFooter />
        </BrowserRouter>
      </ApiClientProvider>
    </QueryClientProvider>
  );
}
