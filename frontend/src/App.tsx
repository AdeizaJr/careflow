import { lazy, Suspense } from "react";
import { Navigate, Route, Routes } from "react-router-dom";
import { AppShell } from "./components/AppShell";
import { ToastProvider } from "./components/Toast";
import { AuthProvider, useAuth } from "./features/auth/AuthContext";

// Route-level code splitting keeps initial 3G/mobile payload lean
const LandingPage = lazy(() =>
  import("./pages/LandingPage").then((m) => ({ default: m.LandingPage }))
);
const LoginPage = lazy(() =>
  import("./pages/LoginPage").then((m) => ({ default: m.LoginPage }))
);
const RegisterPage = lazy(() =>
  import("./pages/RegisterPage").then((m) => ({ default: m.RegisterPage }))
);
const ForgotPasswordPage = lazy(() =>
  import("./pages/ForgotPasswordPage").then((m) => ({
    default: m.ForgotPasswordPage,
  }))
);
const ResetPasswordPage = lazy(() =>
  import("./pages/ResetPasswordPage").then((m) => ({
    default: m.ResetPasswordPage,
  }))
);
const AcceptInvitePage = lazy(() =>
  import("./pages/AcceptInvitePage").then((m) => ({
    default: m.AcceptInvitePage,
  }))
);
const DashboardPage = lazy(() =>
  import("./pages/DashboardPage").then((m) => ({ default: m.DashboardPage }))
);
const PatientsPage = lazy(() =>
  import("./pages/PatientsPage").then((m) => ({ default: m.PatientsPage }))
);
const AppointmentsPage = lazy(() =>
  import("./pages/AppointmentsPage").then((m) => ({
    default: m.AppointmentsPage,
  }))
);
const HospitalAdminPage = lazy(() =>
  import("./pages/HospitalAdminPage").then((m) => ({
    default: m.HospitalAdminPage,
  }))
);
const EncountersPage = lazy(() =>
  import("./pages/EncountersPage").then((m) => ({ default: m.EncountersPage }))
);
const LabOrdersPage = lazy(() =>
  import("./pages/LabOrdersPage").then((m) => ({ default: m.LabOrdersPage }))
);
const PharmacyOrdersPage = lazy(() =>
  import("./pages/PharmacyOrdersPage").then((m) => ({
    default: m.PharmacyOrdersPage,
  }))
);
const BillingPage = lazy(() =>
  import("./pages/BillingPage").then((m) => ({
    default: m.BillingPage,
  }))
);
const PatientRecordsPage = lazy(() =>
  import("./pages/PatientRecordsPage").then((m) => ({
    default: m.PatientRecordsPage,
  }))
);
const PatientProfilePage = lazy(() =>
  import("./pages/PatientProfilePage").then((m) => ({
    default: m.PatientProfilePage,
  }))
);

function RouteLoadingFallback() {
  return (
    <div className="min-h-[40vh] flex items-center justify-center">
      <div className="text-sm font-medium text-slate-500">Loading...</div>
    </div>
  );
}

function ProtectedRoutes() {
  const { user, isLoading } = useAuth();

  if (isLoading) {
    return (
      <div className="min-h-dvh flex items-center justify-center bg-slate-50">
        <div className="text-sm font-medium text-slate-500">Loading...</div>
      </div>
    );
  }

  if (!user) {
    return <Navigate to="/login" replace />;
  }

  return (
    <AppShell>
      <Suspense fallback={<RouteLoadingFallback />}>
        <Routes>
          <Route index element={<DashboardPage />} />
          <Route path="patients" element={<PatientsPage />} />
          <Route path="appointments" element={<AppointmentsPage />} />
          <Route path="admin" element={<HospitalAdminPage />} />
          <Route path="encounters" element={<EncountersPage />} />
          <Route path="lab" element={<LabOrdersPage />} />
          <Route path="pharmacy" element={<PharmacyOrdersPage />} />
          <Route path="billing" element={<BillingPage />} />
          <Route path="records" element={<PatientRecordsPage />} />
          <Route path="profile" element={<PatientProfilePage />} />
          <Route path="*" element={<Navigate to="/app" replace />} />
        </Routes>
      </Suspense>
    </AppShell>
  );
}

export function App() {
  return (
    <ToastProvider>
      <AuthProvider>
        <Suspense
          fallback={
            <div className="min-h-dvh flex items-center justify-center bg-slate-50">
              <div className="text-sm font-medium text-slate-500">Loading...</div>
            </div>
          }
        >
          <Routes>
            <Route path="/" element={<LandingPage />} />
            <Route path="/login" element={<LoginPage />} />
            <Route path="/register" element={<RegisterPage />} />
            <Route path="/forgot-password" element={<ForgotPasswordPage />} />
            <Route path="/reset-password" element={<ResetPasswordPage />} />
            <Route path="/accept-invite" element={<AcceptInvitePage />} />
            <Route path="/app/*" element={<ProtectedRoutes />} />
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </Suspense>
      </AuthProvider>
    </ToastProvider>
  );
}
