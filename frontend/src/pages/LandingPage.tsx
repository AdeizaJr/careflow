import { Link } from "react-router-dom";
import {
  ArrowRight,
  CalendarDays,
  CheckCircle2,
  FileText,
  FlaskConical,
  Pill,
  Receipt,
  ShieldCheck,
  Smartphone,
  Stethoscope,
} from "lucide-react";
import { BrandLogo } from "../components/BrandLogo";

const features = [
  {
    icon: CalendarDays,
    color: "bg-sky-50 text-[#0b3b66]",
    title: "Smart Appointments",
    desc: "Book clinic slots from your phone without queues or double-booking.",
  },
  {
    icon: Stethoscope,
    color: "bg-teal-50 text-[#0d7a6f]",
    title: "Triage & Clinical Notes",
    desc: "Nurses capture vitals in seconds; doctors sign structured notes and prescriptions.",
  },
  {
    icon: FlaskConical,
    color: "bg-indigo-50 text-indigo-700",
    title: "Lab & Pharmacy Handoff",
    desc: "Orders flow straight to lab and pharmacy queues with allergy alerts built in.",
  },
  {
    icon: Receipt,
    color: "bg-amber-50 text-amber-700",
    title: "Billing & Receipts",
    desc: "Auto-build visit invoices, collect full or partial payments, and print receipts.",
  },
];

const workflowSteps = [
  { step: "01", label: "Check-in", detail: "Front desk & online booking" },
  { step: "02", label: "Triage", detail: "Vitals & allergy check" },
  { step: "03", label: "Consult", detail: "Signed notes & orders" },
  { step: "04", label: "Lab & Rx", detail: "Results & dispensing" },
  { step: "05", label: "Billing", detail: "Invoices & receipts" },
];

export function LandingPage() {
  return (
    <div className="min-h-dvh flex flex-col bg-[#f6f8fb]">
      {/* Sticky Top Header */}
      <header className="sticky top-0 z-20 bg-white/90 backdrop-blur-md border-b border-slate-200/80">
        <div className="max-w-6xl mx-auto px-4 sm:px-6 h-16 flex items-center justify-between gap-3">
          <Link to="/">
            <BrandLogo size="md" />
          </Link>

          <div className="flex items-center gap-2.5">
            <Link
              to="/login"
              className="min-h-[40px] px-4 inline-flex items-center justify-center rounded-xl text-sm font-medium text-slate-700 hover:bg-slate-100 transition"
            >
              Sign in
            </Link>
            <Link
              to="/register"
              className="min-h-[40px] px-4 inline-flex items-center justify-center rounded-xl text-sm font-semibold bg-[#0b3b66] text-white shadow-xs hover:bg-[#082d4f] transition"
            >
              Get started
            </Link>
          </div>
        </div>
      </header>

      {/* Hero */}
      <main className="flex-1">
        <section className="relative overflow-hidden">
          <div className="absolute inset-x-0 -top-40 h-96 bg-gradient-to-b from-sky-100/60 via-teal-50/30 to-transparent pointer-events-none" />
          <div className="relative max-w-6xl mx-auto px-4 sm:px-6 pt-12 pb-14 sm:pt-20 sm:pb-20">
            <div className="max-w-3xl">
              <div className="inline-flex items-center gap-2 px-3.5 py-1.5 rounded-full bg-white border border-teal-200/80 text-[#0d7a6f] text-xs font-semibold shadow-2xs mb-5">
                <Smartphone className="w-3.5 h-3.5" />
                Built for phones, tablets, and clinic desktops
              </div>

              <h1 className="text-3xl sm:text-5xl lg:text-[54px] font-extrabold tracking-tight text-slate-900 leading-[1.12]">
                Modern care for{" "}
                <span className="text-[#0b3b66]">hospitals, clinics</span>, and{" "}
                <span className="text-[#0d7a6f]">patients</span>.
              </h1>

              <p className="mt-5 text-base sm:text-lg text-slate-600 max-w-2xl leading-relaxed">
                CareFlow replaces scattered paper charts and disconnected tools
                with one calm, fast workspace—uniting scheduling, triage,
                clinical notes, lab, pharmacy, billing, and a patient portal.
              </p>

              <div className="mt-8 flex flex-col sm:flex-row gap-3">
                <Link
                  to="/register"
                  className="min-h-[48px] px-6 inline-flex items-center justify-center gap-2 rounded-xl bg-[#0b3b66] text-white font-semibold text-base shadow-sm hover:bg-[#082d4f] transition"
                >
                  Create Patient Account
                  <ArrowRight className="w-4 h-4" />
                </Link>
                <Link
                  to="/login"
                  className="min-h-[48px] px-6 inline-flex items-center justify-center rounded-xl bg-white border border-slate-300 text-slate-800 font-semibold text-base hover:bg-slate-50 transition shadow-2xs"
                >
                  Staff &amp; Patient Sign In
                </Link>
              </div>
            </div>

            {/* Clinical Workflow Preview Strip */}
            <div className="mt-12 bg-white rounded-2xl border border-slate-200/90 p-5 sm:p-6 shadow-sm">
              <div className="flex items-center justify-between gap-2 pb-4 border-b border-slate-100">
                <span className="text-xs font-semibold uppercase tracking-wider text-slate-500">
                  End-to-End Clinic Flow
                </span>
                <span className="inline-flex items-center gap-1.5 text-xs font-medium text-[#0d7a6f]">
                  <CheckCircle2 className="w-3.5 h-3.5" />
                  Real-time handoffs
                </span>
              </div>
              <div className="mt-4 grid grid-cols-2 sm:grid-cols-5 gap-3">
                {workflowSteps.map((ws) => (
                  <div
                    key={ws.step}
                    className="rounded-xl bg-slate-50/80 border border-slate-200/70 p-3.5"
                  >
                    <span className="font-mono text-[11px] font-bold text-[#0d7a6f]">
                      {ws.step}
                    </span>
                    <p className="font-semibold text-sm text-slate-900 mt-0.5">
                      {ws.label}
                    </p>
                    <p className="text-xs text-slate-500 mt-0.5">{ws.detail}</p>
                  </div>
                ))}
              </div>
            </div>
          </div>
        </section>

        {/* Features Grid */}
        <section className="max-w-6xl mx-auto px-4 sm:px-6 pb-16">
          <div className="grid sm:grid-cols-2 lg:grid-cols-4 gap-4">
            {features.map((f) => {
              const Icon = f.icon;
              return (
                <div
                  key={f.title}
                  className="bg-white rounded-2xl border border-slate-200/80 p-5 shadow-2xs hover:shadow-md hover:-translate-y-0.5 transition"
                >
                  <div
                    className={`h-10 w-10 rounded-xl ${f.color} flex items-center justify-center mb-4`}
                  >
                    <Icon className="w-5 h-5" />
                  </div>
                  <h2 className="font-bold text-slate-900 text-base">
                    {f.title}
                  </h2>
                  <p className="text-sm text-slate-600 mt-1.5 leading-relaxed">
                    {f.desc}
                  </p>
                </div>
              );
            })}
          </div>

          {/* Privacy Trust Banner */}
          <div className="mt-8 bg-gradient-to-r from-[#0b3b66] to-[#0d7a6f] rounded-2xl p-6 sm:p-8 text-white flex flex-col sm:flex-row sm:items-center justify-between gap-4 shadow-sm">
            <div className="flex items-start gap-3.5 max-w-2xl">
              <div className="h-10 w-10 rounded-xl bg-white/15 flex items-center justify-center shrink-0">
                <ShieldCheck className="w-5 h-5 text-teal-200" />
              </div>
              <div>
                <h3 className="font-bold text-base sm:text-lg">
                  One patient account, strict hospital privacy
                </h3>
                <p className="text-xs sm:text-sm text-sky-100/90 mt-1 leading-relaxed">
                  Patients use a single login across participating clinics while
                  each hospital&apos;s medical charts, lab results, and bills
                  stay strictly isolated.
                </p>
              </div>
            </div>
            <div className="flex items-center gap-2 text-xs font-semibold shrink-0">
              <FileText className="w-4 h-4 text-teal-200" />
              <span>Full Audit Trail</span>
              <span className="opacity-40">•</span>
              <Pill className="w-4 h-4 text-teal-200" />
              <span>Allergy Safety</span>
            </div>
          </div>
        </section>
      </main>
    </div>
  );
}
