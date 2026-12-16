import { Link } from "react-router-dom";
import {
  CalendarDays,
  FileText,
  FlaskConical,
  Pill,
  ShieldCheck,
  Smartphone,
} from "lucide-react";

const features = [
  {
    icon: CalendarDays,
    title: "Date & Time Appointments",
    desc: "Book clinic slots from your phone without queues or double-booking.",
  },
  {
    icon: FileText,
    title: "Hospital-Scoped EMR",
    desc: "One patient login across participating hospitals while every facility's chart stays strictly isolated.",
  },
  {
    icon: FlaskConical,
    title: "Lab Orders & Results",
    desc: "Seamless handoff from doctor consultation to lab results and verified portal access.",
  },
  {
    icon: Pill,
    title: "Prescriptions & Pharmacy",
    desc: "Structured prescriptions synced straight to the hospital pharmacy queue.",
  },
];

export function LandingPage() {
  return (
    <div className="min-h-dvh flex flex-col bg-slate-50">
      {/* Sticky Top Header */}
      <header className="sticky top-0 z-20 bg-white/95 backdrop-blur border-b border-slate-200">
        <div className="max-w-5xl mx-auto px-4 h-15 flex items-center justify-between gap-3">
          <Link to="/" className="flex items-center gap-2.5">
            <div className="h-9 w-9 rounded-lg bg-[#0f4c81] flex items-center justify-center text-white font-bold">
              +
            </div>
            <span className="font-bold text-[#0f4c81] text-base sm:text-lg">
              CareFlow
            </span>
          </Link>

          <div className="flex items-center gap-2">
            <Link
              to="/login"
              className="min-h-[40px] px-3.5 inline-flex items-center justify-center rounded-lg text-sm font-medium text-slate-700 hover:bg-slate-100 transition"
            >
              Sign in
            </Link>
            <Link
              to="/register"
              className="min-h-[40px] px-4 inline-flex items-center justify-center rounded-lg text-sm font-semibold bg-[#0f4c81] text-white hover:bg-[#0b3962] transition"
            >
              Get started
            </Link>
          </div>
        </div>
      </header>

      {/* Hero */}
      <main className="flex-1">
        <section className="max-w-5xl mx-auto px-4 pt-10 pb-12 sm:pt-16 sm:pb-16">
          <div className="inline-flex items-center gap-2 px-3 py-1 rounded-full bg-teal-50 text-[#0f766e] text-xs font-semibold mb-4">
            <Smartphone className="w-3.5 h-3.5" />
            Works on any phone, tablet, or desktop browser
          </div>

          <h1 className="text-3xl sm:text-5xl font-bold tracking-tight text-slate-900 max-w-3xl leading-tight">
            Fast, secure care for{" "}
            <span className="text-[#0f4c81]">hospitals, clinics</span>, and{" "}
            <span className="text-[#0f766e]">patients</span>.
          </h1>

          <p className="mt-4 text-base sm:text-lg text-slate-600 max-w-2xl leading-relaxed">
            A lightweight multi-tenant healthcare web platform uniting patient
            registration, appointments, doctor SOAP notes, prescriptions, lab
            results, and pharmacy orders—accessible anywhere with internet.
          </p>

          <div className="mt-7 flex flex-col sm:flex-row gap-3">
            <Link
              to="/register"
              className="min-h-[48px] px-6 inline-flex items-center justify-center rounded-xl bg-[#0f4c81] text-white font-semibold text-base shadow-xs hover:bg-[#0b3962] transition"
            >
              Create Patient Account
            </Link>
            <Link
              to="/login"
              className="min-h-[48px] px-6 inline-flex items-center justify-center rounded-xl bg-white text-[#0f4c81] border border-slate-300 font-semibold text-base hover:bg-slate-50 transition"
            >
              Hospital Staff / Patient Sign In
            </Link>
          </div>

          <div className="mt-6 flex items-center gap-2 text-xs sm:text-sm text-slate-500">
            <ShieldCheck className="w-4 h-4 text-[#0f766e] shrink-0" />
            <span>
              Database-enforced tenant isolation (PostgreSQL RLS), Argon2id auth
              &amp; immutable clinical audit logs.
            </span>
          </div>
        </section>

        {/* Core Modules */}
        <section className="max-w-5xl mx-auto px-4 pb-16">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            {features.map((f) => {
              const Icon = f.icon;
              return (
                <div
                  key={f.title}
                  className="bg-white rounded-2xl border border-slate-200 p-5 shadow-2xs"
                >
                  <div className="h-10 w-10 rounded-xl bg-sky-50 text-[#0f4c81] flex items-center justify-center mb-3">
                    <Icon className="w-5 h-5" />
                  </div>
                  <h2 className="font-semibold text-slate-900 text-base">
                    {f.title}
                  </h2>
                  <p className="mt-1.5 text-sm text-slate-600 leading-relaxed">
                    {f.desc}
                  </p>
                </div>
              );
            })}
          </div>
        </section>
      </main>
    </div>
  );
}
