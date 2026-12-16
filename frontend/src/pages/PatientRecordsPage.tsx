import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Activity,
  Building2,
  FileText,
  FlaskConical,
  PackageCheck,
  Pill,
  Receipt,
  ShieldCheck,
} from "lucide-react";
import {
  ApiError,
  billingApi,
  encounterApi,
  type LabOrderStatus,
  type PharmacyOrderStatus,
  type VitalsData,
} from "../api/client";
import { useAuth } from "../features/auth/AuthContext";
import { formatMoney } from "./BillingPage";

type RecordsTab = "visits" | "prescriptions" | "labs" | "pharmacy" | "billing";

const LAB_STATUS_LABELS: Record<LabOrderStatus, string> = {
  ordered: "Ordered",
  sample_collected: "Sample Collected",
  in_progress: "Processing in Lab",
  completed: "Verified & Released",
  cancelled: "Cancelled",
};

const PHARMACY_STATUS_LABELS: Record<PharmacyOrderStatus, string> = {
  ordered: "Received by Pharmacy",
  preparing: "Preparing Medication",
  ready: "Ready for Pickup",
  dispensed: "Dispensed",
  cancelled: "Cancelled",
};

const PHARMACY_STATUS_STYLES: Record<PharmacyOrderStatus, string> = {
  ordered: "bg-amber-50 text-amber-800 border-amber-200",
  preparing: "bg-sky-50 text-[#0f4c81] border-sky-200",
  ready: "bg-teal-50 text-[#0f766e] border-teal-200",
  dispensed: "bg-emerald-50 text-emerald-800 border-emerald-200",
  cancelled: "bg-slate-100 text-slate-600 border-slate-200",
};

function formatVitalBadges(v: VitalsData): string[] {
  const badges: string[] = [];
  if (v.bp_systolic && v.bp_diastolic) {
    badges.push(`BP ${v.bp_systolic}/${v.bp_diastolic}`);
  }
  if (v.temp_c) badges.push(`Temp ${v.temp_c}°C`);
  if (v.pulse_bpm) badges.push(`Pulse ${v.pulse_bpm} bpm`);
  if (v.spo2_pct) badges.push(`SpO2 ${v.spo2_pct}%`);
  if (v.weight_kg) badges.push(`Wt ${v.weight_kg} kg`);
  return badges;
}

export function PatientRecordsPage() {
  const { user } = useAuth();
  const [tab, setTab] = useState<RecordsTab>("visits");

  const recordsQuery = useQuery({
    queryKey: ["patient", "records"],
    queryFn: encounterApi.getPatientRecords,
    enabled: Boolean(user?.patient_id),
  });

  const invoicesQuery = useQuery({
    queryKey: ["patient", "invoices"],
    queryFn: billingApi.getPatientInvoices,
    enabled: Boolean(user?.patient_id),
  });

  if (!user?.patient_id) {
    return (
      <div className="bg-white rounded-2xl border border-slate-200 p-6 text-sm text-slate-600">
        This account is configured for Hospital Staff access only and does not
        have personal Patient Portal records.
      </div>
    );
  }

  const visits = recordsQuery.data?.visits ?? [];
  const prescriptions = recordsQuery.data?.prescriptions ?? [];
  const labOrders = recordsQuery.data?.lab_orders ?? [];
  const pharmacyOrders = recordsQuery.data?.pharmacy_orders ?? [];
  const invoices = invoicesQuery.data?.invoices ?? [];

  return (
    <div className="space-y-5">
      <div className="space-y-3">
        <div>
          <h1 className="text-xl sm:text-2xl font-bold text-slate-900">
            My Medical Records
          </h1>
          <p className="text-sm text-slate-600">
            Signed visit summaries, prescriptions, verified lab results, and
            hospital pharmacy pickup status.
          </p>
        </div>

        <div className="grid grid-cols-2 sm:grid-cols-4 p-1 gap-1 rounded-xl bg-slate-200/70 text-xs sm:text-sm font-semibold">
          <button
            type="button"
            onClick={() => setTab("visits")}
            className={`min-h-[42px] px-3 rounded-lg inline-flex items-center justify-center gap-1.5 transition ${
              tab === "visits"
                ? "bg-white text-[#0f4c81] shadow-xs"
                : "text-slate-600"
            }`}
          >
            <FileText className="w-4 h-4 shrink-0" />
            Visits ({visits.length})
          </button>
          <button
            type="button"
            onClick={() => setTab("prescriptions")}
            className={`min-h-[42px] px-3 rounded-lg inline-flex items-center justify-center gap-1.5 transition ${
              tab === "prescriptions"
                ? "bg-white text-[#0f4c81] shadow-xs"
                : "text-slate-600"
            }`}
          >
            <Pill className="w-4 h-4 shrink-0" />
            Rx ({prescriptions.length})
          </button>
          <button
            type="button"
            onClick={() => setTab("labs")}
            className={`min-h-[42px] px-3 rounded-lg inline-flex items-center justify-center gap-1.5 transition ${
              tab === "labs"
                ? "bg-white text-[#0f4c81] shadow-xs"
                : "text-slate-600"
            }`}
          >
            <FlaskConical className="w-4 h-4 shrink-0" />
            Labs ({labOrders.length})
          </button>
          <button
            type="button"
            onClick={() => setTab("pharmacy")}
            className={`min-h-[42px] px-3 rounded-lg inline-flex items-center justify-center gap-1.5 transition ${
              tab === "pharmacy"
                ? "bg-white text-[#0f4c81] shadow-xs"
                : "text-slate-600"
            }`}
          >
            <PackageCheck className="w-4 h-4 shrink-0" />
            Pharmacy ({pharmacyOrders.length})
          </button>
          <button
            type="button"
            onClick={() => setTab("billing")}
            className={`min-h-[42px] px-3 rounded-lg inline-flex items-center justify-center gap-1.5 transition ${
              tab === "billing"
                ? "bg-white text-[#0f4c81] shadow-xs"
                : "text-slate-600"
            }`}
          >
            <Receipt className="w-4 h-4 shrink-0" />
            Bills ({invoices.length})
          </button>
        </div>
      </div>

      {recordsQuery.isLoading ? (
        <p className="text-sm text-slate-500">Loading your medical records...</p>
      ) : recordsQuery.isError ? (
        <div
          role="alert"
          className="rounded-2xl bg-red-50 border border-red-200 p-4 text-sm text-red-700"
        >
          {recordsQuery.error instanceof ApiError
            ? recordsQuery.error.message
            : "Unable to load your medical records."}
        </div>
      ) : tab === "visits" ? (
        visits.length === 0 ? (
          <div className="bg-white rounded-2xl border border-dashed border-slate-300 p-8 text-center text-sm text-slate-600">
            No signed visit summaries yet. Once a doctor finalizes and signs a
            consultation, your summary will appear here automatically.
          </div>
        ) : (
          <div className="space-y-4">
            {visits.map((visit) => {
              const vitalsList = formatVitalBadges(visit.vitals || {});
              return (
                <article
                  key={visit.encounter_id}
                  className="bg-white rounded-2xl border border-slate-200 p-5 sm:p-6 space-y-3.5"
                >
                  <div className="flex flex-wrap items-start justify-between gap-2 border-b border-slate-100 pb-3">
                    <div>
                      <div className="flex items-center gap-1.5 text-xs font-semibold text-[#0f766e]">
                        <Building2 className="w-3.5 h-3.5" />
                        {visit.hospital_name} • MRN {visit.patient_mrn}
                      </div>
                      <h2 className="font-bold text-slate-900 text-base mt-1">
                        {visit.assessment ||
                          visit.chief_complaint ||
                          "Clinical Consultation"}
                      </h2>
                      <p className="text-xs text-slate-500 mt-0.5">
                        {visit.doctor_name}
                      </p>
                    </div>
                    {visit.signed_at && (
                      <span className="text-xs text-slate-500">
                        {new Date(visit.signed_at).toLocaleDateString()}
                      </span>
                    )}
                  </div>

                  {vitalsList.length > 0 && (
                    <div className="flex flex-wrap items-center gap-1.5">
                      <Activity className="w-3.5 h-3.5 text-[#0f4c81] mr-0.5" />
                      {vitalsList.map((b) => (
                        <span
                          key={b}
                          className="px-2.5 py-0.5 rounded-full bg-slate-100 text-slate-700 text-xs font-medium"
                        >
                          {b}
                        </span>
                      ))}
                    </div>
                  )}

                  {visit.patient_summary && (
                    <div className="rounded-xl bg-sky-50/70 border border-sky-100 p-3.5">
                      <p className="text-xs font-semibold text-[#0f4c81] mb-1">
                        Doctor&apos;s Instructions
                      </p>
                      <p className="text-sm text-slate-800 whitespace-pre-wrap">
                        {visit.patient_summary}
                      </p>
                    </div>
                  )}

                  {visit.addenda.length > 0 && (
                    <div className="space-y-2 pt-1">
                      <p className="text-xs font-semibold text-slate-500 uppercase tracking-wide">
                        Follow-up Addenda
                      </p>
                      {visit.addenda.map((ad) => (
                        <div
                          key={ad.id}
                          className="rounded-xl bg-slate-50 border border-slate-200 p-3 text-xs text-slate-700"
                        >
                          <p>{ad.content}</p>
                          <p className="text-slate-400 mt-1">
                            — {ad.author_name},{" "}
                            {new Date(ad.created_at).toLocaleDateString()}
                          </p>
                        </div>
                      ))}
                    </div>
                  )}
                </article>
              );
            })}
          </div>
        )
      ) : tab === "prescriptions" ? (
        prescriptions.length === 0 ? (
          <div className="bg-white rounded-2xl border border-dashed border-slate-300 p-8 text-center text-sm text-slate-600">
            No released prescriptions yet.
          </div>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 gap-3.5">
            {prescriptions.map((rx) => (
              <div
                key={rx.id}
                className="bg-white rounded-2xl border border-slate-200 p-5 space-y-2"
              >
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <p className="font-bold text-slate-900">
                      {rx.drug_name} — {rx.dosage}
                    </p>
                    <p className="text-xs text-[#0f766e] font-medium mt-0.5">
                      {rx.hospital_name} • {rx.doctor_name}
                    </p>
                  </div>
                  <span className="px-2.5 py-0.5 rounded-full bg-teal-50 text-[#0f766e] text-[11px] font-semibold shrink-0">
                    {rx.fulfillment_channel === "internal_pharmacy"
                      ? "Hospital Pharmacy"
                      : "External Rx"}
                  </span>
                </div>
                <p className="text-sm text-slate-700">
                  {rx.frequency} • {rx.route}
                  {rx.duration ? ` • ${rx.duration}` : ""}
                  {rx.quantity ? ` • Qty: ${rx.quantity}` : ""}
                </p>
                {rx.instructions && (
                  <p className="text-xs text-slate-600 bg-slate-50 rounded-lg p-2.5">
                    {rx.instructions}
                  </p>
                )}
                <p className="text-[11px] text-slate-400">
                  Prescribed {new Date(rx.created_at).toLocaleDateString()}
                </p>
              </div>
            ))}
          </div>
        )
      ) : tab === "labs" ? (
        labOrders.length === 0 ? (
          <div className="bg-white rounded-2xl border border-dashed border-slate-300 p-8 text-center text-sm text-slate-600">
            No laboratory orders or verified results yet.
          </div>
        ) : (
          <div className="space-y-4">
            {labOrders.map((lo) => (
              <article
                key={lo.id}
                className="bg-white rounded-2xl border border-slate-200 p-5 space-y-3"
              >
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div>
                    <div className="flex items-center gap-1.5 text-xs font-semibold text-[#0f766e]">
                      <Building2 className="w-3.5 h-3.5" />
                      {lo.hospital_name} • Ordered by {lo.ordered_by_name}
                    </div>
                    <h2 className="font-bold text-slate-900 text-base mt-1">
                      {lo.test_name}
                      {lo.test_code ? (
                        <span className="ml-1.5 text-xs font-mono font-normal text-slate-500">
                          ({lo.test_code})
                        </span>
                      ) : null}
                    </h2>
                  </div>
                  <span
                    className={`px-2.5 py-1 rounded-full text-xs font-semibold border ${
                      lo.released_to_patient_at
                        ? "bg-emerald-50 text-emerald-800 border-emerald-200"
                        : "bg-sky-50 text-[#0f4c81] border-sky-200"
                    }`}
                  >
                    {LAB_STATUS_LABELS[lo.status]}
                  </span>
                </div>

                {lo.released_to_patient_at && lo.results.length > 0 ? (
                  <div className="rounded-xl border border-slate-200 divide-y divide-slate-100 overflow-hidden">
                    {lo.results.map((res) => (
                      <div
                        key={res.id}
                        className="px-4 py-3 flex flex-wrap items-center justify-between gap-2 text-sm bg-slate-50/60"
                      >
                        <div>
                          <p className="font-semibold text-slate-900">
                            {res.parameter_name}
                          </p>
                          {res.reference_range && (
                            <p className="text-xs text-slate-500">
                              Reference: {res.reference_range}
                            </p>
                          )}
                          {res.technician_notes && (
                            <p className="text-xs text-slate-600 mt-0.5">
                              {res.technician_notes}
                            </p>
                          )}
                        </div>
                        <div className="flex items-center gap-2">
                          <span className="font-bold text-[#0f4c81]">
                            {res.result_value} {res.unit}
                          </span>
                          <span
                            className={`px-2 py-0.5 rounded-full text-[11px] font-semibold uppercase ${
                              res.flag === "critical"
                                ? "bg-red-100 text-red-800"
                                : res.flag === "abnormal"
                                  ? "bg-amber-100 text-amber-800"
                                  : "bg-emerald-100 text-emerald-800"
                            }`}
                          >
                            {res.flag}
                          </span>
                        </div>
                      </div>
                    ))}
                  </div>
                ) : (
                  <p className="text-xs text-slate-500 bg-slate-50 rounded-xl p-3">
                    {lo.status === "cancelled"
                      ? "This lab order was cancelled."
                      : "Results are currently being processed and will appear here as soon as they are verified by the laboratory."}
                  </p>
                )}

                <p className="text-[11px] text-slate-400">
                  Ordered {new Date(lo.created_at).toLocaleDateString()}
                  {lo.released_to_patient_at
                    ? ` • Released ${new Date(lo.released_to_patient_at).toLocaleString()}`
                    : ""}
                </p>
              </article>
            ))}
          </div>
        )
      ) : tab === "pharmacy" ? (
        pharmacyOrders.length === 0 ? (
        <div className="bg-white rounded-2xl border border-dashed border-slate-300 p-8 text-center text-sm text-slate-600">
          No hospital pharmacy orders yet. Internal prescriptions appear here
          with live pickup status once your doctor signs the visit.
        </div>
      ) : (
        <div className="space-y-4">
          {pharmacyOrders.map((po) => (
            <article
              key={po.id}
              className="bg-white rounded-2xl border border-slate-200 p-5 space-y-3"
            >
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div>
                  <div className="flex items-center gap-1.5 text-xs font-semibold text-[#0f766e]">
                    <Building2 className="w-3.5 h-3.5" />
                    {po.hospital_name} • Prescribed by {po.doctor_name}
                  </div>
                  <p className="text-xs text-slate-500 mt-1">
                    Created {new Date(po.created_at).toLocaleString()}
                    {po.dispensed_at
                      ? ` • Dispensed ${new Date(po.dispensed_at).toLocaleString()}`
                      : ""}
                  </p>
                </div>
                <span
                  className={`px-3 py-1 rounded-full text-xs font-semibold border ${PHARMACY_STATUS_STYLES[po.status]}`}
                >
                  {PHARMACY_STATUS_LABELS[po.status]}
                </span>
              </div>

              {po.notes && (
                <p className="text-xs text-slate-700 bg-sky-50 border border-sky-100 rounded-xl p-3">
                  <span className="font-semibold text-[#0f4c81]">
                    Pharmacy Note:
                  </span>{" "}
                  {po.notes}
                </p>
              )}

              <div className="divide-y divide-slate-100 rounded-xl border border-slate-200 overflow-hidden">
                {po.items.map((item) => (
                  <div
                    key={item.id}
                    className="p-3.5 flex flex-col sm:flex-row sm:items-start justify-between gap-2"
                  >
                    <div className="space-y-0.5">
                      <p className="font-semibold text-sm text-slate-900">
                        {item.drug_name} — {item.dosage}
                      </p>
                      <p className="text-xs text-slate-600">
                        {item.frequency} • {item.route}
                        {item.dispensed_quantity
                          ? ` • Qty: ${item.dispensed_quantity}`
                          : item.prescribed_quantity
                            ? ` • Qty: ${item.prescribed_quantity}`
                            : ""}
                      </p>
                      {item.counseling_notes && (
                        <p className="text-xs text-[#0f766e] bg-teal-50/70 rounded-lg px-2.5 py-1.5 mt-1">
                          Pharmacist counseling: {item.counseling_notes}
                        </p>
                      )}
                      {item.status === "unavailable" && (
                        <p className="text-xs text-red-700 font-medium mt-1">
                          Out of stock at hospital pharmacy — you may fill this
                          item at an external pharmacy using your prescription.
                        </p>
                      )}
                    </div>
                    <span
                      className={`px-2.5 py-0.5 rounded-full text-[11px] font-semibold capitalize self-start ${
                        item.status === "dispensed"
                          ? "bg-emerald-50 text-emerald-800"
                          : item.status === "unavailable"
                            ? "bg-red-50 text-red-800"
                            : "bg-amber-50 text-amber-800"
                      }`}
                    >
                      {item.status}
                    </span>
                  </div>
                ))}
              </div>
            </article>
          ))}
        </div>
      )) : invoicesQuery.isLoading ? (
        <p className="text-sm text-slate-500">Loading your bills and receipts...</p>
      ) : invoices.length === 0 ? (
        <div className="bg-white rounded-2xl border border-slate-200 p-6 text-sm text-slate-600">
          No bills or receipts have been issued for your account yet.
        </div>
      ) : (
        <div className="space-y-4">
          {invoices.map((inv) => (
            <article
              key={inv.id}
              className="bg-white rounded-2xl border border-slate-200 p-5 space-y-3"
            >
              <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2">
                <div>
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="font-mono text-xs font-semibold text-[#0f4c81]">
                      {inv.invoice_number}
                    </span>
                    <span className="inline-flex items-center gap-1 text-xs text-slate-500">
                      <Building2 className="w-3.5 h-3.5" />
                      {inv.hospital_name || "Hospital"}
                    </span>
                  </div>
                  <p className="text-xs text-slate-500 mt-0.5">
                    Issued {new Date(inv.issued_at || inv.created_at).toLocaleDateString()}
                  </p>
                </div>
                <div className="sm:text-right">
                  <p className="text-base font-bold text-slate-900">
                    {formatMoney(inv.total_cents, inv.currency)}
                  </p>
                  <p className="text-xs font-medium text-slate-600 capitalize">
                    {inv.status.replace("_", " ")} • Paid{" "}
                    {formatMoney(inv.paid_cents, inv.currency)}
                  </p>
                </div>
              </div>

              <div className="border-t border-slate-100 pt-2 space-y-1">
                {inv.items.map((it) => (
                  <div
                    key={it.id}
                    className="flex justify-between text-xs text-slate-700"
                  >
                    <span>
                      {it.description} × {it.quantity}
                    </span>
                    <span className="font-medium">
                      {formatMoney(it.line_total_cents, inv.currency)}
                    </span>
                  </div>
                ))}
              </div>

              {inv.payments.length > 0 && (
                <div className="bg-emerald-50/70 rounded-xl p-3 space-y-1">
                  <p className="text-[11px] font-semibold text-emerald-900 uppercase tracking-wide">
                    Payment Receipts
                  </p>
                  {inv.payments.map((p) => (
                    <div
                      key={p.id}
                      className="flex justify-between text-xs text-emerald-900"
                    >
                      <span>
                        {p.receipt_number} ({p.method})
                      </span>
                      <span className="font-semibold">
                        {formatMoney(p.amount_cents, inv.currency)}
                      </span>
                    </div>
                  ))}
                </div>
              )}
            </article>
          ))}
        </div>
      )}

      <div className="flex items-center gap-2 text-xs text-slate-500 px-1">
        <ShieldCheck className="w-4 h-4 text-[#0f766e] shrink-0" />
        <span>
          Only signed visit summaries and laboratory-verified results are
          released here; draft clinical notes and unverified lab entries remain
          private.
        </span>
      </div>
    </div>
  );
}
