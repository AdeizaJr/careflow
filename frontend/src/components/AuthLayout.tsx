import { Link } from "react-router-dom";
import { ShieldCheck, Sparkles, Stethoscope } from "lucide-react";
import { BrandLogo } from "./BrandLogo";

export function AuthLayout({
  title,
  subtitle,
  children,
}: {
  title: string;
  subtitle: string;
  children: React.ReactNode;
}) {
  return (
    <div className="min-h-dvh grid lg:grid-cols-12 bg-[#f6f8fb]">
      {/* Left Brand Panel (Desktop) */}
      <div className="hidden lg:flex lg:col-span-5 bg-gradient-to-br from-[#082d4f] via-[#0b3b66] to-[#0d7a6f] text-white p-10 flex-col justify-between relative overflow-hidden">
        <div className="absolute -top-24 -right-24 w-72 h-72 rounded-full bg-white/5 blur-2xl" />
        <div className="absolute -bottom-24 -left-24 w-80 h-80 rounded-full bg-teal-400/10 blur-2xl" />

        <div className="relative z-10">
          <Link to="/" className="inline-flex items-center gap-3">
            <div className="h-10 w-10 rounded-xl bg-white/15 backdrop-blur flex items-center justify-center border border-white/20">
              <span className="text-xl font-bold">+</span>
            </div>
            <span
              className="text-xl font-bold tracking-tight"
              style={{ fontFamily: "var(--font-display)" }}
            >
              CareFlow
            </span>
          </Link>
        </div>

        <div className="relative z-10 space-y-6 max-w-md">
          <div className="inline-flex items-center gap-2 px-3 py-1 rounded-full bg-white/10 border border-white/15 text-xs font-medium text-sky-100">
            <Sparkles className="w-3.5 h-3.5" />
            Unified Clinical Operations &amp; Patient Care
          </div>
          <h2 className="text-3xl font-bold leading-tight">
            Connected care from front desk to pharmacy.
          </h2>
          <p className="text-sm text-sky-100/85 leading-relaxed">
            Manage appointments, nurse triage, doctor notes, lab results,
            pharmacy dispensing, and billing in one secure, mobile-ready
            workspace.
          </p>

          <div className="space-y-3 pt-2">
            <div className="flex items-start gap-3 text-xs text-sky-100/90">
              <ShieldCheck className="w-4 h-4 text-teal-300 shrink-0 mt-0.5" />
              <span>
                Strict hospital-level privacy isolation with immutable audit
                trails
              </span>
            </div>
            <div className="flex items-start gap-3 text-xs text-sky-100/90">
              <Stethoscope className="w-4 h-4 text-teal-300 shrink-0 mt-0.5" />
              <span>
                One patient login across clinics—with zero cross-hospital data
                leakage
              </span>
            </div>
          </div>
        </div>

        <p className="relative z-10 text-xs text-sky-200/70">
          CareFlow Healthcare SaaS
        </p>
      </div>

      {/* Right Auth Form Column */}
      <div className="lg:col-span-7 flex flex-col justify-center px-4 py-10 sm:px-8">
        <div className="mx-auto w-full max-w-md space-y-6">
          <div className="lg:hidden flex justify-center">
            <Link to="/">
              <BrandLogo size="lg" />
            </Link>
          </div>

          <div className="bg-white rounded-2xl border border-slate-200/80 p-6 sm:p-8 shadow-sm space-y-6">
            <div>
              <h1 className="text-2xl font-bold text-slate-900">{title}</h1>
              <p className="text-sm text-slate-500 mt-1">{subtitle}</p>
            </div>
            {children}
          </div>
        </div>
      </div>
    </div>
  );
}
