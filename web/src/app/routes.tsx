import { Navigate, Route, Routes } from "react-router-dom";
import { DetailsPage } from "../features/details/DetailsPage";
import { ListPage } from "../features/list/ListPage";
import { MissingPage } from "../features/missing/MissingPage";
import { AccountPage } from "../features/settings/AccountPage";
import { SettingsPage } from "../features/settings/SettingsPage";
import { SetupWizard } from "../features/setup/SetupWizard";
import { Gate } from "./gates/Gate";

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
        path="/account"
        element={
          <Gate>
            <AccountPage />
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
            <MissingPage />
          </Gate>
        }
      />
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}
