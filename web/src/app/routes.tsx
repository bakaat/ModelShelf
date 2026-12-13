import { Navigate, Route, Routes } from "react-router-dom";
import { DetailsPage } from "../features/details/DetailsPage";
import { ListPage } from "../features/list/ListPage";
import { SettingsPage } from "../features/settings/SettingsPage";
import { SetupWizard } from "../features/setup/SetupWizard";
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
        path="/"
        element={
          <Gate>
            <ListPage />
          </Gate>
        }
      />
      <Route
        path="/setup"
        element={
          <Gate allowSetup>
            <SetupWizard />
          </Gate>
        }
      />
      <Route
        path="/settings"
        element={
          <Gate>
            <SettingsPage />
          </Gate>
        }
      />
      <Route
        path="/models/:id"
        element={
          <Gate>
            <DetailsPage />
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
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}
