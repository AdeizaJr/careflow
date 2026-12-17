import { useState, type ReactNode } from "react";
import { Link, useLocation, useNavigate } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Bell,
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
import { authApi, notificationApi } from "../api/client";
import { useAuth } from "../features/auth/AuthContext";
import { BrandLogo } from "./BrandLogo";
import { useToast } from "./Toast";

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
  const queryClient = useQueryClient();
  const { showToast } = useToast();
  const [moreOpen, setMoreOpen] = useState(false);
  const [notifOpen, setNotifOpen] = useState(false);
  const [twoFAOpen, setTwoFAOpen] = useState(false);
  const [twoFASecret, setTwoFASecret] = useState("");
  const [twoFAUri, setTwoFAUri] = useState("");
  const [twoFACode, setTwoFACode] = useState("");

  const isStaffNotif = Boolean(user && workspace === "staff" && activeHospitalId);
  const isPatientNotif = Boolean(user && workspace === "patient" && user.patient_id);
  const showBell = isStaffNotif || isPatientNotif;

  const notificationsQuery = useQuery({
    queryKey: isStaffNotif
      ? ["staff", activeHospitalId, "notifications"]
      : ["patient", "notifications"],
    queryFn: () =>
      isStaffNotif
        ? notificationApi.list(activeHospitalId!)
        : notificationApi.listPatient(),
    enabled: showBell,
    refetchInterval: 15000,
  });

  const markReadMutation = useMutation({
    mutationFn: (id: string) =>
      isStaffNotif
        ? notificationApi.markRead(activeHospitalId!, id)
        : notificationApi.markPatientRead(id),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: isStaffNotif
          ? ["staff", activeHospitalId, "notifications"]
          : ["patient", "notifications"],
      });
    },
  });

  const markAllReadMutation = useMutation({
    mutationFn: () =>
      isStaffNotif
        ? notificationApi.markAllRead(activeHospitalId!)
        : notificationApi.markAllPatientRead(),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: isStaffNotif
          ? ["staff", activeHospitalId, "notifications"]
          : ["patient", "notifications"],
      });
    },
  });

  const unreadCount = notificationsQuery.data?.unread_count ?? 0;
  const notifications = notificationsQuery.data?.notifications ?? [];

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

  const initials = user.full_name
    .split(" ")
    .filter(Boolean)
    .slice(0, 2)
    .map((p) => p[0]?.toUpperCase() ?? "")
    .join("") || "CF";

  const workspaceSubtitle = isPlatformAdminOnly
    ? "Platform Admin"
    : workspace === "staff"
      ? "Staff Workspace"
      : "Patient Portal";

  return (
    <div className="min-h-dvh flex flex-col md:flex-row bg-[#f6f8fb]">
      {/* Desktop / Tablet Sidebar */}
      <aside className="hidden md:flex md:w-64 md:flex-col md:fixed md:inset-y-0 bg-white border-r border-slate-200/80 print:hidden">
        <div className="flex items-center justify-between gap-2 h-16 px-5 border-b border-slate-200/80">
          <BrandLogo size="md" showSubtitle subtitle={workspaceSubtitle} />
          {showBell && (
            <button
              type="button"
              onClick={() => setNotifOpen((v) => !v)}
              aria-label="Notifications"
              className="relative p-2 rounded-lg text-slate-500 hover:bg-slate-100 hover:text-[#0b3b66] transition"
            >
              <Bell className="w-5 h-5" />
              {unreadCount > 0 && (
                <span className="absolute -top-0.5 -right-0.5 min-w-[18px] h-[18px] px-1 rounded-full bg-red-600 text-white text-[10px] font-bold flex items-center justify-center">
                  {unreadCount > 9 ? "9+" : unreadCount}
                </span>
              )}
            </button>
          )}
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
                className={`flex items-center gap-3 px-3 py-2.5 rounded-xl text-sm font-medium transition ${
                  active
                    ? "bg-sky-50/90 text-[#0b3b66] shadow-2xs border border-sky-100"
                    : "text-slate-600 hover:bg-slate-100/70 hover:text-slate-900 border border-transparent"
                }`}
              >
                <Icon className="w-5 h-5 shrink-0" />
                <span>{item.label}</span>
              </Link>
            );
          })}
        </nav>

        <div className="p-4 border-t border-slate-200/80">
          <div className="flex items-center justify-between gap-2.5">
            <div className="flex items-center gap-2.5 min-w-0">
              <div className="h-9 w-9 rounded-full bg-gradient-to-br from-[#0b3b66] to-[#0d7a6f] text-white text-xs font-bold flex items-center justify-center shrink-0">
                {initials}
              </div>
              <div className="min-w-0">
                <p className="text-sm font-semibold text-slate-900 truncate">
                  {user.full_name}
                </p>
                <p className="text-xs text-slate-500 truncate">{user.email}</p>
              </div>
            </div>
            <div className="flex items-center gap-1 shrink-0">
              <button
                type="button"
                onClick={async () => {
                  setTwoFAOpen(true);
                  const res = await authApi.setup2FA();
                  setTwoFASecret(res.secret);
                  setTwoFAUri(res.otpauth_uri);
                }}
                title="Two-Factor Authentication (2FA)"
                className="p-2 rounded-lg text-slate-400 hover:text-[#0b3b66] hover:bg-sky-50 transition"
              >
                <Shield className="w-4 h-4" />
              </button>
              <button
                type="button"
                onClick={handleLogout}
                title="Sign out"
                className="p-2 rounded-lg text-slate-400 hover:text-red-600 hover:bg-red-50 transition"
              >
                <LogOut className="w-4 h-4" />
              </button>
            </div>
          </div>
        </div>
      </aside>

      {/* Main Content Column */}
      <div className="flex-1 flex flex-col md:pl-64 min-h-dvh print:pl-0">
        {/* Mobile Top Bar */}
        <header className="sticky top-0 z-30 md:hidden bg-white/95 backdrop-blur border-b border-slate-200/80 px-4 h-14 flex items-center justify-between gap-2 print:hidden">
          <BrandLogo size="sm" showSubtitle subtitle={workspaceSubtitle} />

          <div className="flex items-center gap-1.5">
            {showBell && (
              <button
                type="button"
                onClick={() => setNotifOpen((v) => !v)}
                aria-label="Notifications"
                className="relative min-h-[40px] min-w-[40px] flex items-center justify-center rounded-lg text-slate-500 hover:text-[#0b3b66] active:bg-slate-100"
              >
                <Bell className="w-5 h-5" />
                {unreadCount > 0 && (
                  <span className="absolute top-1 right-1 min-w-[16px] h-[16px] px-1 rounded-full bg-red-600 text-white text-[10px] font-bold flex items-center justify-center">
                    {unreadCount > 9 ? "9+" : unreadCount}
                  </span>
                )}
              </button>
            )}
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

        {/* Notifications Popover */}
        {notifOpen && showBell && (
          <div
            className="fixed inset-0 z-50 bg-slate-900/20 print:hidden"
            onClick={() => setNotifOpen(false)}
          >
            <div
              className="fixed top-16 right-4 md:left-68 md:right-auto w-[calc(100vw-2rem)] max-w-sm bg-white rounded-2xl border border-slate-200 shadow-xl overflow-hidden"
              onClick={(e) => e.stopPropagation()}
            >
              <div className="px-4 py-3 border-b border-slate-100 flex items-center justify-between">
                <span className="text-sm font-bold text-slate-900">
                  Notifications {unreadCount > 0 && `(${unreadCount})`}
                </span>
                <div className="flex items-center gap-2">
                  {unreadCount > 0 && (
                    <button
                      type="button"
                      onClick={() => markAllReadMutation.mutate()}
                      className="text-xs font-semibold text-[#0b3b66] hover:underline"
                    >
                      Mark all read
                    </button>
                  )}
                  <button
                    type="button"
                    onClick={() => setNotifOpen(false)}
                    className="p-1 text-slate-400 hover:text-slate-600"
                    aria-label="Close notifications"
                  >
                    <X className="w-4 h-4" />
                  </button>
                </div>
              </div>
              <div className="max-h-80 overflow-y-auto divide-y divide-slate-100">
                {notifications.length === 0 ? (
                  <p className="p-6 text-center text-xs text-slate-500">
                    You&apos;re all caught up — no notifications yet.
                  </p>
                ) : (
                  notifications.map((n) => (
                    <button
                      key={n.id}
                      type="button"
                      onClick={() => {
                        if (!n.read_at) {
                          markReadMutation.mutate(n.id);
                        }
                        setNotifOpen(false);
                        navigate(n.link_path || "/app");
                      }}
                      className={`w-full text-left px-4 py-3 hover:bg-slate-50 transition flex items-start gap-2.5 ${
                        !n.read_at ? "bg-sky-50/50" : ""
                      }`}
                    >
                      <span
                        className={`mt-1.5 h-2 w-2 rounded-full shrink-0 ${
                          !n.read_at ? "bg-[#0b3b66]" : "bg-transparent"
                        }`}
                      />
                      <div className="min-w-0 flex-1">
                        <p className="text-xs font-semibold text-slate-900">
                          {n.title}
                        </p>
                        {n.body && (
                          <p className="text-xs text-slate-600 mt-0.5">
                            {n.body}
                          </p>
                        )}
                        <p className="text-[10px] text-slate-400 mt-1">
                          {new Date(n.created_at).toLocaleString()}
                        </p>
                      </div>
                    </button>
                  ))
                )}
              </div>
            </div>
          </div>
        )}

        {/* 2FA Setup Modal */}
        {twoFAOpen && (
          <div
            className="fixed inset-0 z-50 bg-slate-900/40 flex items-center justify-center p-4 print:hidden"
            onClick={() => setTwoFAOpen(false)}
          >
            <div
              className="w-full max-w-md bg-white rounded-2xl border border-slate-200 p-6 space-y-4 shadow-xl"
              onClick={(e) => e.stopPropagation()}
            >
              <div className="flex items-center justify-between">
                <h2 className="text-base font-bold text-slate-900">
                  Two-Factor Authentication (TOTP)
                </h2>
                <button
                  type="button"
                  onClick={() => setTwoFAOpen(false)}
                  className="p-1 text-slate-400 hover:text-slate-600"
                >
                  <X className="w-4 h-4" />
                </button>
              </div>
              <p className="text-xs text-slate-600">
                Add this secret key to Google Authenticator or Authy, then enter
                the 6-digit code to enable 2FA on your account.
              </p>
              {twoFASecret && (
                <div className="rounded-xl bg-slate-50 border border-slate-200 p-3 space-y-1">
                  <p className="text-[11px] font-semibold text-slate-500">
                    Secret Key
                  </p>
                  <p className="font-mono text-xs font-bold text-[#0b3b66] break-all">
                    {twoFASecret}
                  </p>
                  <p className="text-[10px] text-slate-400 break-all">
                    {twoFAUri}
                  </p>
                </div>
              )}
              <div className="flex gap-2">
                <input
                  type="text"
                  maxLength={6}
                  inputMode="numeric"
                  placeholder="6-digit code"
                  value={twoFACode}
                  onChange={(e) => setTwoFACode(e.target.value)}
                  className="flex-1 rounded-xl border border-slate-300 px-3 py-2 text-sm font-mono"
                />
                <button
                  type="button"
                  onClick={async () => {
                    try {
                      await authApi.enable2FA(twoFACode);
                      showToast("Two-factor authentication enabled");
                      setTwoFACode("");
                      setTwoFAOpen(false);
                    } catch {
                      showToast("Invalid authenticator code", "error");
                    }
                  }}
                  className="px-4 py-2 rounded-xl bg-[#0b3b66] text-white text-xs font-semibold"
                >
                  Enable 2FA
                </button>
              </div>
              <button
                type="button"
                onClick={async () => {
                  await authApi.disable2FA();
                  showToast("Two-factor authentication disabled", "info");
                  setTwoFAOpen(false);
                }}
                className="text-xs text-red-600 hover:underline font-medium"
              >
                Disable 2FA on this account
              </button>
            </div>
          </div>
        )}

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
