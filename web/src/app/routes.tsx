import { Route, Routes } from "react-router-dom";
import { Gate } from "./gates/Gate";

function Placeholder({ title }: { title: string }) {
  return (
    <main className="gate-shell">
      <section className="gate-card">
        <h1>{title}</h1>
      </section>
    </main>
  );
}

export function AppRoutes() {
  return (
    <Routes>
      <Route
        path="/setup"
        element={
          <Gate allowSetup>
            <Placeholder title="Setup Wizard" />
          </Gate>
        }
      />
      <Route
        path="/settings"
        element={
          <Gate>
            <Placeholder title="Settings" />
          </Gate>
        }
      />
      <Route
        path="/models/:id"
        element={
          <Gate>
            <Placeholder title="Model Details" />
          </Gate>
        }
      />
      <Route
        path="/missing"
        element={
          <Gate>
            <Placeholder title="Missing Models" />
          </Gate>
        }
      />
      <Route
        path="*"
        element={
          <Gate>
            <Placeholder title="Model Shelf" />
          </Gate>
        }
      />
    </Routes>
  );
}
