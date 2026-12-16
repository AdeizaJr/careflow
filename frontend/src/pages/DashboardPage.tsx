import { useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowRight,
  Building2,
  CalendarDays,
  CheckCircle2,
  FileText,
  FlaskConical,
  Pill,
  Plus,
  Receipt,
  Shield,
  ShieldCheck,
  Stethoscope,
  Users,
} from "lucide-react";
import { ApiError, hospitalApi } from "../api/client";
import { useAuth } from "../features/auth/AuthContext";

export function DashboardPage() {
  const { user, workspace, activeHospitalId } = useAuth();

  const publicHospitalsQuery = useQuery({
    queryKey: ["hospitals", "public"],
    queryFn: hospitalApi.listPublic,
    enabled: workspace === "patient",
  });

  const overviewQuery = useQuery({
    queryKey: ["hospital", activeHospitalId, "overview"],
    queryFn: () => hospitalApi.overview(activeHospitalId!),
    enabled: workspace === "staff" && Boolean(activeHospitalId),
  });

  if (!user) return null;

  // Platform Admin Console (when signed in as a global SaaS operator with no patient/staff workspace)
  if (
    user.is_platform_admin &&
    !user.patient_id &&
    user.memberships.length === 0
  ) {
    return <PlatformAdminDashboard />;
  }

  if (workspace === "staff" && activeHospitalId) {
    const activeMembership = user.memberships.find(
      (m) => m.hospital_id === activeHospitalId
    );
    const rawRoles = user.memberships
      .filter((m) => m.hospital_id === activeHospitalId)
      .map((m) => m.role);
    const roles = rawRoles.map((r) => r.replace("_", " "));
    const hasAny = (...wanted: string[]) =>
      wanted.some((r) => rawRoles.includes(r as (typeof rawRoles)[number]));

    const staffModules = [
      ...(hasAny("hospital_admin", "receptionist", "nurse", "doctor")
        ? [
            {
              title: "Patients & EMR",
              desc: "Register walk-in patients, search MRN, and review hospital-scoped charts.",
              to: "/app/patients",
              icon: Users,
            },
            {
              title: "Appointments Queue",
              desc: "Manage date/time bookings, doctor slots, and front-desk check-in.",
              to: "/app/appointments",
              icon: CalendarDays,
            },
          ]
        : []),
      ...(hasAny("nurse", "doctor")
        ? [
            {
              title: "Consultations & Notes",
              desc: "Capture triage vitals, sign SOAP notes, and issue prescriptions.",
              to: "/app/encounters",
              icon: Stethoscope,
            },
          ]
        : []),
      ...(hasAny("lab_tech", "doctor", "nurse")
        ? [
            {
              title: "Lab Orders",
              desc: "Track incoming lab requests, sample status, and verified results.",
              to: "/app/lab",
              icon: FlaskConical,
            },
          ]
        : []),
      ...(hasAny("pharmacist", "doctor", "nurse")
        ? [
            {
              title: "Pharmacy Orders",
              desc: "Verify prescriptions against allergies and record dispensing.",
              to: "/app/pharmacy",
              icon: Pill,
            },
          ]
        : []),
      ...(hasAny("hospital_admin", "receptionist")
        ? [
            {
              title: "Billing & Receipts",
              desc: "Generate visit invoices, collect payments, and manage service prices.",
              to: "/app/billing",
              icon: Receipt,
            },
          ]
        : []),
      ...(hasAny("hospital_admin")
        ? [
            {
              title: "Hospital Administration",
              desc: "Manage departments, staff roles, and immutable hospital audit logs.",
              to: "/app/admin",
              icon: Shield,
            },
          ]
        : []),
    ];

    return (
      <div className="space-y-6">
        <div className="bg-white rounded-2xl border border-slate-200/80 p-5 sm:p-6 shadow-2xs">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div>
              <p className="text-xs font-semibold uppercase tracking-wider text-[#0d7a6f]">
                {activeMembership?.hospital_name ?? "Hospital"}
              </p>
              <h1 className="text-xl sm:text-2xl font-bold text-slate-900 mt-0.5">
                Welcome back, {user.full_name}
              </h1>
            </div>
            <div className="flex flex-wrap gap-1.5">
              {roles.map((r) => (
                <span
                  key={r}
                  className="px-3 py-1 rounded-full bg-sky-50 border border-sky-100 text-[#0b3b66] text-xs font-semibold capitalize"
                >
                  {r}
                </span>
              ))}
            </div>
          </div>

          <div className="mt-5 grid grid-cols-2 sm:grid-cols-5 gap-3">
            <div className="rounded-xl bg-slate-50 border border-slate-200 p-3.5 sm:p-4">
              <p className="text-xs text-slate-500">Patients</p>
              <p className="text-xl sm:text-2xl font-bold text-slate-900 mt-1">
                {overviewQuery.isLoading
                  ? "—"
                  : (overviewQuery.data?.stats.registered_patients ?? 0)}
              </p>
            </div>
            <div className="rounded-xl bg-slate-50 border border-slate-200 p-3.5 sm:p-4">
              <p className="text-xs text-slate-500">Upcoming Visits</p>
              <p className="text-xl sm:text-2xl font-bold text-[#0f4c81] mt-1">
                {overviewQuery.isLoading
                  ? "—"
                  : (overviewQuery.data?.stats.upcoming_appointments ?? 0)}
              </p>
            </div>
            <div className="rounded-xl bg-slate-50 border border-slate-200 p-3.5 sm:p-4">
              <p className="text-xs text-slate-500">Active Lab Orders</p>
              <p className="text-xl sm:text-2xl font-bold text-[#0f766e] mt-1">
                {overviewQuery.isLoading
                  ? "—"
                  : (overviewQuery.data?.stats.pending_lab_orders ?? 0)}
              </p>
            </div>
            <div className="rounded-xl bg-slate-50 border border-slate-200 p-3.5 sm:p-4">
              <p className="text-xs text-slate-500">Pharmacy Queue</p>
              <p className="text-xl sm:text-2xl font-bold text-amber-700 mt-1">
                {overviewQuery.isLoading
                  ? "—"
                  : (overviewQuery.data?.stats.pending_pharmacy_orders ?? 0)}
              </p>
            </div>
            <div className="rounded-xl bg-slate-50 border border-slate-200 p-3.5 sm:p-4 col-span-2 sm:col-span-1">
              <p className="text-xs text-slate-500">Departments</p>
              <p className="text-xl sm:text-2xl font-bold text-slate-900 mt-1">
                {overviewQuery.isLoading
                  ? "—"
                  : (overviewQuery.data?.stats.active_departments ?? 0)}
              </p>
            </div>
          </div>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
          {staffModules.map((mod) => {
            const Icon = mod.icon;
            return (
              <Link
                key={mod.to}
                to={mod.to}
                className="group bg-white rounded-2xl border border-slate-200/80 p-5 hover:border-[#0b3b66]/40 hover:shadow-md hover:-translate-y-0.5 transition shadow-2xs flex flex-col justify-between"
              >
                <div>
                  <div className="flex items-center justify-between mb-3.5">
                    <div className="h-10 w-10 rounded-xl bg-sky-50 text-[#0b3b66] group-hover:bg-[#0b3b66] group-hover:text-white transition flex items-center justify-center">
                      <Icon className="w-5 h-5" />
                    </div>
                    <ArrowRight className="w-4 h-4 text-slate-300 group-hover:text-[#0b3b66] group-hover:translate-x-0.5 transition" />
                  </div>
                  <h2 className="font-bold text-slate-900">{mod.title}</h2>
                  <p className="mt-1 text-sm text-slate-600 leading-relaxed">{mod.desc}</p>
                </div>
              </Link>
            );
          })}
        </div>
      </div>
    );
  }

  // Patient Portal Home
  const hospitals = publicHospitalsQuery.data?.hospitals ?? [];

  return (
    <div className="space-y-6">
      <div className="bg-gradient-to-br from-[#0f4c81] to-[#0f766e] rounded-2xl p-5 sm:p-7 text-white">
        <p className="text-xs uppercase tracking-wider text-sky-100 font-semibold">
          Patient Portal
        </p>
        <h1 className="text-xl sm:text-2xl font-bold mt-1">
          Welcome, {user.full_name}
        </h1>
        <p className="mt-1.5 text-sm text-sky-50/90 max-w-xl">
          Book clinic appointments, view prescriptions, and track verified lab
          results from any device.
        </p>
        <div className="mt-4 flex flex-wrap gap-2.5">
          <Link
            to="/app/appointments"
            className="min-h-[44px] px-4 inline-flex items-center gap-2 rounded-xl bg-white text-[#0f4c81] font-semibold text-sm shadow-xs"
          >
            <CalendarDays className="w-4 h-4" />
            Book Appointment
          </Link>
          <Link
            to="/app/records"
            className="min-h-[44px] px-4 inline-flex items-center gap-2 rounded-xl bg-white/15 text-white font-semibold text-sm border border-white/25"
          >
            <FileText className="w-4 h-4" />
            My Records
          </Link>
        </div>
      </div>

      <section className="bg-white rounded-2xl border border-slate-200 p-5 sm:p-6">
        <div className="flex items-center justify-between gap-2 mb-4">
          <h2 className="font-semibold text-slate-900 flex items-center gap-2">
            <Building2 className="w-5 h-5 text-[#0f4c81]" />
            Participating Hospitals &amp; Clinics
          </h2>
        </div>

        {publicHospitalsQuery.isLoading ? (
          <p className="text-sm text-slate-500">Loading hospitals...</p>
        ) : hospitals.length === 0 ? (
          <div className="rounded-xl bg-slate-50 border border-dashed border-slate-300 p-5 text-sm text-slate-600">
            No hospitals have been onboarded yet. Once a hospital is onboarded,
            it will appear here for online booking.
          </div>
        ) : (
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            {hospitals.map((h) => (
              <div
                key={h.id}
                className="rounded-xl border border-slate-200 p-4 flex flex-col justify-between gap-2"
              >
                <div>
                  <p className="font-semibold text-slate-900">{h.name}</p>
                  {h.address && (
                    <p className="text-xs text-slate-500 mt-0.5">{h.address}</p>
                  )}
                </div>
                <Link
                  to={`/app/appointments?hospital=${h.id}`}
                  className="text-xs font-semibold text-[#0f766e] hover:underline"
                >
                  View available slots →
                </Link>
              </div>
            ))}
          </div>
        )}
      </section>

      <div className="flex items-center gap-2 text-xs text-slate-500 px-1">
        <ShieldCheck className="w-4 h-4 text-[#0f766e] shrink-0" />
        <span>
          Your medical records at each hospital are strictly isolated and only
          accessible to you and your care team at that facility.
        </span>
      </div>
    </div>
  );
}

function PlatformAdminDashboard() {
  const qc = useQueryClient();
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [address, setAddress] = useState("");
  const [phone, setPhone] = useState("");
  const [email, setEmail] = useState("");
  const [timezone, setTimezone] = useState("Africa/Lagos");
  const [banner, setBanner] = useState<{
    type: "ok" | "err";
    text: string;
  } | null>(null);

  const hospitalsQuery = useQuery({
    queryKey: ["hospitals", "public"],
    queryFn: hospitalApi.listPublic,
  });

  const createMutation = useMutation({
    mutationFn: () =>
      hospitalApi.createAsPlatformAdmin({
        name,
        slug,
        address,
        phone,
        email,
        timezone,
      }),
    onSuccess: (res) => {
      setBanner({
        type: "ok",
        text: `Provisioned "${res.hospital.name}" (${res.hospital.slug}).`,
      });
      setName("");
      setSlug("");
      setAddress("");
      setPhone("");
      setEmail("");
      qc.invalidateQueries({ queryKey: ["hospitals", "public"] });
    },
    onError: (err) =>
      setBanner({
        type: "err",
        text:
          err instanceof ApiError
            ? err.message
            : "Unable to provision hospital.",
      }),
  });

  const hospitals = hospitalsQuery.data?.hospitals ?? [];

  return (
    <div className="space-y-6">
      <div className="bg-white rounded-2xl border border-slate-200 p-5 sm:p-6">
        <p className="text-xs font-semibold uppercase tracking-wide text-[#0f766e]">
          Platform Admin Console
        </p>
        <h1 className="text-xl sm:text-2xl font-bold text-slate-900 mt-0.5">
          Provision &amp; Manage Tenant Hospitals
        </h1>
        <p className="text-sm text-slate-600 mt-1">
          Onboard new hospitals onto the SaaS platform. Clinical charts and
          patient records remain strictly isolated per hospital tenant.
        </p>
      </div>

      <form
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          setBanner(null);
          createMutation.mutate();
        }}
        className="bg-white rounded-2xl border border-slate-200 p-5 sm:p-6 space-y-4"
      >
        <h2 className="font-semibold text-slate-900 flex items-center gap-2 text-sm">
          <Plus className="w-4 h-4 text-[#0f4c81]" />
          Provision New Hospital
        </h2>

        {banner && (
          <div
            role="alert"
            className={`rounded-xl px-4 py-3 text-sm border flex items-center gap-2 ${
              banner.type === "ok"
                ? "bg-emerald-50 border-emerald-200 text-emerald-800"
                : "bg-red-50 border-red-200 text-red-700"
            }`}
          >
            {banner.type === "ok" && (
              <CheckCircle2 className="w-4 h-4 shrink-0" />
            )}
            {banner.text}
          </div>
        )}

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
          <input
            type="text"
            required
            value={name}
            onChange={(e) => {
              setName(e.target.value);
              if (!slug) {
                setSlug(
                  e.target.value
                    .toLowerCase()
                    .replace(/[^a-z0-9]+/g, "-")
                    .replace(/^-|-$/g, "")
                );
              }
            }}
            placeholder="Hospital Name * (e.g. Metro Care Hospital)"
            className="min-h-[44px] px-3.5 rounded-xl border border-slate-300 text-sm"
          />
          <input
            type="text"
            required
            value={slug}
            onChange={(e) => setSlug(e.target.value)}
            placeholder="Slug * (e.g. metro-care)"
            className="min-h-[44px] px-3.5 rounded-xl border border-slate-300 text-sm font-mono"
          />
          <input
            type="text"
            value={address}
            onChange={(e) => setAddress(e.target.value)}
            placeholder="Address (optional)"
            className="min-h-[44px] px-3.5 rounded-xl border border-slate-300 text-sm"
          />
          <input
            type="tel"
            value={phone}
            onChange={(e) => setPhone(e.target.value)}
            placeholder="Phone (optional)"
            className="min-h-[44px] px-3.5 rounded-xl border border-slate-300 text-sm"
          />
          <input
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder="Contact Email (optional)"
            className="min-h-[44px] px-3.5 rounded-xl border border-slate-300 text-sm"
          />
          <input
            type="text"
            value={timezone}
            onChange={(e) => setTimezone(e.target.value)}
            placeholder="IANA Timezone (e.g. Africa/Lagos, UTC)"
            className="min-h-[44px] px-3.5 rounded-xl border border-slate-300 text-sm"
          />
        </div>

        <button
          type="submit"
          disabled={createMutation.isPending}
          className="min-h-[44px] px-5 rounded-xl bg-[#0f4c81] text-white text-sm font-semibold hover:bg-[#0b3962] disabled:opacity-50"
        >
          {createMutation.isPending ? "Provisioning..." : "Provision Hospital"}
        </button>
      </form>

      <section className="bg-white rounded-2xl border border-slate-200 p-5 sm:p-6 space-y-3">
        <h2 className="font-semibold text-slate-900 flex items-center gap-2 text-sm">
          <Building2 className="w-4 h-4 text-[#0f766e]" />
          Active Tenant Hospitals ({hospitals.length})
        </h2>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          {hospitals.map((h) => (
            <div
              key={h.id}
              className="rounded-xl border border-slate-200 p-4 space-y-1"
            >
              <p className="font-semibold text-slate-900">{h.name}</p>
              <p className="text-xs font-mono text-[#0f766e]">
                {h.slug} • {h.timezone}
              </p>
              {h.address && (
                <p className="text-xs text-slate-500">{h.address}</p>
              )}
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}
