import { useState, type ReactNode } from "react";
import { Link, useLocation, useNavigate } from "react-router-dom";
import {
  Building2,
  CalendarDays,
  FileText,
  FlaskConical,
  Home,
  LogOut,
  Menu,
  Pill,
  Receipt,
  Shield,
  Stethoscope,
  UserRound,
  Users,
  X,
} from "lucide-react";
import { useAuth } from "../features/auth/AuthContext";

interface NavItem {
  label: string;
  to: string;
  icon: typeof Home;
}

const patientNav: NavItem[] = [
  { label: "Home", to: "/app", icon: Home },
  { label: "Appointments", to: "/app/appointments", icon: CalendarDays },
  { label: "Records", to: "/app/records", icon: FileText },
  { label: "Profile", to: "/app/profile", icon: UserRound },
];

const staffNav: NavItem[] = [
  { label: "Overview", to: "/app", icon: Home },
  { label: "Patients", to: "/app/patients", icon: Users },
  { label: "Schedule", to: "/app/appointments", icon: CalendarDays },
  { label: "Consults", to: "/app/encounters", icon: Stethoscope },
  { label: "Lab", to: "/app/lab", icon: FlaskConical },
  { label: "Pharmacy", to: "/app/pharmacy", icon: Pill },
];

export function AppShell({ children }: { children: ReactNode }) {
  const {
    user,
    workspace,
    activeHospitalId,
    setWorkspace,
    setActiveHospitalId,
    logout,
  } = useAuth();
  const location = useLocation();
  const navigate = useNavigate();
  const [moreOpen, setMoreOpen] = useState(false);

  if (!user) return null;

  const uniqueHospitals = Array.from(
    new Map(user.memberships.map((m) => [m.hospital_id, m])).values()
  );
  const canSwitch = uniqueHospitals.length > 0 && Boolean(user.patient_id);
  const activeRoles = activeHospitalId
    ? user.memberships
        .filter((m) => m.hospital_id === activeHospitalId)
        .map((m) => m.role)
    : [];
  const hasAnyRole = (...roles: string[]) =>
    roles.some((r) => activeRoles.includes(r as (typeof activeRoles)[number]));

  const roleFilteredStaffNav: NavItem[] = [
    staffNav[0], // Overview (all staff)
    ...(hasAnyRole("hospital_admin", "receptionist", "nurse", "doctor")
      ? [staffNav[1], staffNav[2]] // Patients, Schedule
      : []),
    ...(hasAnyRole("nurse", "doctor") ? [staffNav[3]] : []), // Consults
    ...(hasAnyRole("lab_tech", "doctor", "nurse") ? [staffNav[4]] : []), // Lab
    ...(hasAnyRole("pharmacist", "doctor", "nurse") ? [staffNav[5]] : []), // Pharmacy
    ...(hasAnyRole("hospital_admin", "receptionist")
      ? [{ label: "Billing", to: "/app/billing", icon: Receipt }]
      : []),
    ...(hasAnyRole("hospital_admin")
      ? [{ label: "Admin", to: "/app/admin", icon: Shield }]
      : []),
  ];

  const isPlatformAdminOnly =
    user.is_platform_admin && !user.patient_id && uniqueHospitals.length === 0;
  const navItems = isPlatformAdminOnly
    ? [{ label: "Platform", to: "/app", icon: Shield }]
    : workspace === "staff"
      ? roleFilteredStaffNav
      : patientNav;
  // Keep mobile bottom bar focused to max 5 crisp touch tabs; overflow into "More" sheet
  const hasOverflow = navItems.length > 5;
  const mobileNavItems = hasOverflow ? navItems.slice(0, 4) : navItems;
  const overflowNavItems = hasOverflow ? navItems.slice(4) : [];

  const handleSwitchWorkspace = (mode: "patient" | "staff") => {
    setWorkspace(mode);
    navigate("/app");
  };

  const handleLogout = async () => {
    await logout();
    navigate("/login");
  };

  return (
    <div className="min-h-dvh flex flex-col md:flex-row bg-slate-50">
      {/* Desktop / Tablet Sidebar */}
      <aside className="hidden md:flex md:w-64 md:flex-col md:fixed md:inset-y-0 bg-white border-r border-slate-200 print:hidden">
        <div className="flex items-center gap-2.5 h-16 px-5 border-b border-slate-200">
          <div className="h-9 w-9 rounded-lg bg-[#0f4c81] flex items-center justify-center text-white font-bold">
            +
          </div>
          <div className="min-w-0">
            <p className="font-semibold text-[#0f4c81] leading-tight truncate">
              CareFlow
            </p>
            <p className="text-xs text-slate-500">
              {isPlatformAdminOnly
                ? "Platform Admin"
                : workspace === "staff"
                  ? "Staff Workspace"
                  : "Patient Portal"}
            </p>
          </div>
        </div>

        {/* Workspace Switcher */}
        {canSwitch && (
          <div className="px-4 pt-4">
            <div className="grid grid-cols-2 p-1 rounded-lg bg-slate-100 text-xs font-medium">
              <button
                type="button"
                onClick={() => handleSwitchWorkspace("patient")}
                className={`py-2 rounded-md transition ${
                  workspace === "patient"
                    ? "bg-white text-[#0f4c81] shadow-xs"
                    : "text-slate-600 hover:text-slate-900"
                }`}
              >
                Patient
              </button>
              <button
                type="button"
                onClick={() => handleSwitchWorkspace("staff")}
                className={`py-2 rounded-md transition ${
                  workspace === "staff"
                    ? "bg-white text-[#0f4c81] shadow-xs"
                    : "text-slate-600 hover:text-slate-900"
                }`}
              >
                Staff
              </button>
            </div>
          </div>
        )}

        {/* Active Hospital Picker for Staff */}
        {workspace === "staff" && uniqueHospitals.length > 0 && (
          <div className="px-4 pt-3">
            <label className="block text-[11px] font-semibold uppercase tracking-wide text-slate-500 mb-1">
              Hospital
            </label>
            <div className="relative">
              <Building2 className="w-4 h-4 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
              <select
                value={activeHospitalId ?? ""}
                onChange={(e) => setActiveHospitalId(e.target.value)}
                className="w-full pl-9 pr-3 py-2 text-sm rounded-lg border border-slate-200 bg-slate-50 text-slate-900 focus:outline-none focus:ring-2 focus:ring-[#0f4c81]"
              >
                {uniqueHospitals.map((h) => (
                  <option key={h.hospital_id} value={h.hospital_id}>
                    {h.hospital_name}
                  </option>
                ))}
              </select>
            </div>
          </div>
        )}

        <nav className="flex-1 px-3 py-4 space-y-1 overflow-y-auto">
          {navItems.map((item) => {
            const Icon = item.icon;
            const active = location.pathname === item.to;
            return (
              <Link
                key={item.to}
                to={item.to}
                className={`flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm font-medium transition ${
                  active
                    ? "bg-sky-50 text-[#0f4c81]"
                    : "text-slate-600 hover:bg-slate-100 hover:text-slate-900"
                }`}
              >
                <Icon className="w-5 h-5 shrink-0" />
                <span>{item.label}</span>
              </Link>
            );
          })}
        </nav>

        <div className="p-4 border-t border-slate-200">
          <div className="flex items-center justify-between gap-2">
            <div className="min-w-0">
              <p className="text-sm font-medium text-slate-900 truncate">
                {user.full_name}
              </p>
              <p className="text-xs text-slate-500 truncate">{user.email}</p>
            </div>
            <button
              type="button"
              onClick={handleLogout}
              title="Sign out"
              className="p-2 rounded-lg text-slate-500 hover:text-red-600 hover:bg-red-50 transition"
            >
              <LogOut className="w-4 h-4" />
            </button>
          </div>
        </div>
      </aside>

      {/* Main Content Column */}
      <div className="flex-1 flex flex-col md:pl-64 min-h-dvh print:pl-0">
        {/* Mobile Top Bar */}
        <header className="sticky top-0 z-30 md:hidden bg-white/95 backdrop-blur border-b border-slate-200 px-4 h-14 flex items-center justify-between gap-2 print:hidden">
          <div className="flex items-center gap-2 min-w-0">
            <div className="h-8 w-8 rounded-lg bg-[#0f4c81] flex items-center justify-center text-white font-bold shrink-0">
              +
            </div>
            <div className="min-w-0">
              <p className="text-sm font-semibold text-[#0f4c81] truncate">
                CareFlow
              </p>
              <p className="text-[11px] text-slate-500 leading-none">
                {isPlatformAdminOnly
                  ? "Platform Admin"
                  : workspace === "staff"
                    ? "Staff Workspace"
                    : "Patient Portal"}
              </p>
            </div>
          </div>

          <div className="flex items-center gap-2">
            {canSwitch && (
              <button
                type="button"
                onClick={() =>
                  handleSwitchWorkspace(
                    workspace === "staff" ? "patient" : "staff"
                  )
                }
                className="px-2.5 py-1.5 rounded-lg border border-slate-200 text-xs font-medium text-[#0f4c81] bg-slate-50 active:bg-slate-100"
              >
                {workspace === "staff" ? "Patient View" : "Staff View"}
              </button>
            )}
            <button
              type="button"
              onClick={handleLogout}
              aria-label="Sign out"
              className="min-h-[40px] min-w-[40px] flex items-center justify-center rounded-lg text-slate-500 hover:text-red-600 active:bg-slate-100"
            >
              <LogOut className="w-4 h-4" />
            </button>
          </div>
        </header>

        {/* Mobile Hospital Selector Strip (Staff only, multiple hospitals) */}
        {workspace === "staff" && uniqueHospitals.length > 1 && (
          <div className="md:hidden bg-sky-50 border-b border-sky-100 px-4 py-2 print:hidden">
            <select
              aria-label="Active Hospital"
              value={activeHospitalId ?? ""}
              onChange={(e) => setActiveHospitalId(e.target.value)}
              className="w-full py-1.5 px-3 rounded-lg bg-white border border-sky-200 text-sm font-medium text-[#0f4c81]"
            >
              {uniqueHospitals.map((h) => (
                <option key={h.hospital_id} value={h.hospital_id}>
                  {h.hospital_name}
                </option>
              ))}
            </select>
          </div>
        )}

        <main className="flex-1 px-4 py-5 md:px-8 md:py-7 pb-24 md:pb-8 max-w-6xl w-full mx-auto print:px-0 print:py-0 print:pb-0">
          {children}
        </main>

        {/* Mobile Overflow Drawer */}
        {moreOpen && hasOverflow && (
          <div
            className="md:hidden fixed inset-0 z-40 bg-slate-900/40 backdrop-blur-xs flex items-end print:hidden"
            onClick={() => setMoreOpen(false)}
          >
            <div
              className="w-full bg-white rounded-t-2xl p-4 pb-[calc(1rem+env(safe-area-inset-bottom))] space-y-2 shadow-xl"
              onClick={(e) => e.stopPropagation()}
            >
              <div className="flex items-center justify-between pb-2 border-b border-slate-100">
                <span className="text-xs font-semibold uppercase tracking-wide text-slate-500">
                  More Workspaces
                </span>
                <button
                  type="button"
                  onClick={() => setMoreOpen(false)}
                  className="p-1 rounded-lg text-slate-400 hover:text-slate-600"
                  aria-label="Close menu"
                >
                  <X className="w-4 h-4" />
                </button>
              </div>
              <div className="grid grid-cols-2 gap-2 pt-1">
                {overflowNavItems.map((item) => {
                  const Icon = item.icon;
                  const active = location.pathname === item.to;
                  return (
                    <Link
                      key={item.to}
                      to={item.to}
                      onClick={() => setMoreOpen(false)}
                      className={`flex items-center gap-2.5 p-3 rounded-xl border text-sm font-medium transition ${
                        active
                          ? "bg-sky-50 border-sky-200 text-[#0f4c81]"
                          : "bg-slate-50 border-slate-200 text-slate-700"
                      }`}
                    >
                      <Icon className="w-4 h-4 shrink-0" />
                      <span>{item.label}</span>
                    </Link>
                  );
                })}
              </div>
            </div>
          </div>
        )}

        {/* Mobile Bottom Tab Bar */}
        <nav
          aria-label="Primary mobile navigation"
          className="md:hidden fixed bottom-0 inset-x-0 z-30 bg-white border-t border-slate-200 pb-[env(safe-area-inset-bottom)] print:hidden"
        >
          <div
            className="grid"
            style={{
              gridTemplateColumns: `repeat(${mobileNavItems.length + (hasOverflow ? 1 : 0)}, minmax(0, 1fr))`,
            }}
          >
            {mobileNavItems.map((item) => {
              const Icon = item.icon;
              const active = location.pathname === item.to;
              return (
                <Link
                  key={item.to}
                  to={item.to}
                  onClick={() => setMoreOpen(false)}
                  className={`min-h-[56px] flex flex-col items-center justify-center gap-0.5 text-[11px] font-medium transition ${
                    active ? "text-[#0f4c81]" : "text-slate-500"
                  }`}
                >
                  <Icon className="w-5 h-5" />
                  <span className="truncate max-w-full px-1">{item.label}</span>
                </Link>
              );
            })}
            {hasOverflow && (
              <button
                type="button"
                onClick={() => setMoreOpen((v) => !v)}
                className={`min-h-[56px] flex flex-col items-center justify-center gap-0.5 text-[11px] font-medium transition ${
                  moreOpen || overflowNavItems.some((i) => i.to === location.pathname)
                    ? "text-[#0f4c81]"
                    : "text-slate-500"
                }`}
              >
                <Menu className="w-5 h-5" />
                <span>More</span>
              </button>
            )}
          </div>
        </nav>
      </div>
    </div>
  );
}
