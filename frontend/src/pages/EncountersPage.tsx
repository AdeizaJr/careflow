import { useEffect, useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Activity,
  AlertTriangle,
  ArrowLeft,
  CheckCircle2,
  FileCheck2,
  FlaskConical,
  Lock,
  Pill,
  Plus,
  Stethoscope,
  Trash2,
} from "lucide-react";
import {
  ApiError,
  appointmentApi,
  encounterApi,
  labApi,
  type VitalsData,
} from "../api/client";
import { useAuth } from "../features/auth/AuthContext";

function todayISO(): string {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

export function EncountersPage() {
  const { user, activeHospitalId } = useAuth();
  const qc = useQueryClient();
  const [activeEncounterId, setActiveEncounterId] = useState<string | null>(
    null
  );

  useEffect(() => {
    setActiveEncounterId(null);
  }, [activeHospitalId]);
  const [statusFilter, setStatusFilter] = useState<"" | "draft" | "signed">("");
  const [walkinSearch, setWalkinSearch] = useState("");
  const [showNewWalkin, setShowNewWalkin] = useState(false);
  const [startError, setStartError] = useState<string | null>(null);

  const roles =
    user?.memberships
      .filter((m) => m.hospital_id === activeHospitalId)
      .map((m) => m.role) ?? [];
  const isClinical = roles.includes("doctor") || roles.includes("nurse");
  const isDoctor = roles.includes("doctor");

  const encountersQuery = useQuery({
    queryKey: ["staff", activeHospitalId, "encounters", statusFilter],
    queryFn: () => encounterApi.list(activeHospitalId!, statusFilter),
    enabled: Boolean(activeHospitalId && isClinical),
  });

  const todayQueueQuery = useQuery({
    queryKey: ["staff", activeHospitalId, "appointments", todayISO(), ""],
    queryFn: () => appointmentApi.listDailyQueue(activeHospitalId!, todayISO()),
    enabled: Boolean(activeHospitalId && isClinical),
  });

  const patientSearchQuery = useQuery({
    queryKey: ["staff", activeHospitalId, "walkin-search", walkinSearch],
    queryFn: () => appointmentApi.searchPatients(activeHospitalId!, walkinSearch),
    enabled: Boolean(activeHospitalId && showNewWalkin),
  });

  const startMutation = useMutation({
    mutationFn: (payload: {
      appointment_id?: string;
      hospital_patient_id?: string;
    }) => encounterApi.start(activeHospitalId!, payload),
    onSuccess: (res) => {
      setStartError(null);
      setShowNewWalkin(false);
      setActiveEncounterId(res.encounter_id);
      qc.invalidateQueries({ queryKey: ["staff", activeHospitalId, "encounters"] });
      qc.invalidateQueries({ queryKey: ["staff", activeHospitalId, "appointments"] });
    },
    onError: (err) => {
      setStartError(
        err instanceof ApiError
          ? err.message
          : "Unable to start clinical encounter."
      );
    },
  });

  if (!activeHospitalId || !isClinical) {
    return (
      <div className="bg-white rounded-2xl border border-slate-200 p-6 text-sm text-slate-600">
        Doctor or Nurse role is required to open Triage &amp; Clinical
        Encounters.
      </div>
    );
  }

  if (activeEncounterId) {
    return (
      <EncounterWorkspace
        hospitalId={activeHospitalId}
        encounterId={activeEncounterId}
        isDoctor={isDoctor}
        onBack={() => setActiveEncounterId(null)}
      />
    );
  }

  const encounters = encountersQuery.data?.encounters ?? [];
  const readyAppts = (todayQueueQuery.data?.appointments ?? []).filter(
    (a) => a.status === "checked_in" || a.status === "in_progress"
  );

  return (
    <div className="space-y-6">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <h1 className="text-xl sm:text-2xl font-bold text-slate-900">
            Triage &amp; Consultations
          </h1>
          <p className="text-sm text-slate-600">
            Capture triage vitals, sign immutable SOAP notes, and issue
            prescriptions.
          </p>
        </div>

        <button
          type="button"
          onClick={() => setShowNewWalkin((v) => !v)}
          className="min-h-[44px] px-4 rounded-xl bg-[#0f4c81] text-white text-sm font-semibold inline-flex items-center justify-center gap-2 hover:bg-[#0b3962]"
        >
          <Plus className="w-4 h-4" />
          Start Encounter
        </button>
      </div>

      {startError && (
        <div
          role="alert"
          className="rounded-xl bg-red-50 border border-red-200 px-4 py-3 text-sm text-red-700"
        >
          {startError}
        </div>
      )}

      {/* Quick Start Encounter for any Registered Patient */}
      {showNewWalkin && (
        <div className="bg-white rounded-2xl border border-slate-200 p-4 sm:p-5 space-y-3 shadow-xs">
          <p className="text-sm font-semibold text-slate-900">
            Select a patient chart to start a clinical visit
          </p>
          <input
            type="search"
            value={walkinSearch}
            onChange={(e) => setWalkinSearch(e.target.value)}
            placeholder="Search patient by name, MRN, or phone..."
            className="w-full min-h-[44px] px-3.5 rounded-xl border border-slate-300"
          />
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 max-h-52 overflow-y-auto">
            {(patientSearchQuery.data?.patients ?? []).map((p) => (
              <button
                key={p.id}
                type="button"
                disabled={startMutation.isPending}
                onClick={() =>
                  startMutation.mutate({ hospital_patient_id: p.id })
                }
                className="text-left p-3 rounded-xl border border-slate-200 bg-slate-50 hover:border-[#0f4c81] transition"
              >
                <p className="text-sm font-semibold text-slate-900">
                  {p.full_name}
                </p>
                <p className="text-xs text-slate-500">
                  {p.mrn} {p.phone ? `• ${p.phone}` : ""}
                </p>
              </button>
            ))}
          </div>
        </div>
      )}

      {/* Checked-In Appointments Ready for Triage / Consultation */}
      {readyAppts.length > 0 && (
        <section className="space-y-2.5">
          <h2 className="text-sm font-semibold text-[#0f766e] uppercase tracking-wide">
            Checked-In Today ({readyAppts.length})
          </h2>
          <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
            {readyAppts.map((a) => (
              <div
                key={a.id}
                className="bg-white rounded-2xl border border-teal-200 p-4 flex items-center justify-between gap-3"
              >
                <div className="min-w-0">
                  <p className="font-semibold text-slate-900 truncate">
                    {a.patient_name}
                  </p>
                  <p className="text-xs text-slate-500">
                    {a.patient_mrn} • {a.doctor_name}
                  </p>
                  {a.reason_for_visit && (
                    <p className="text-xs text-slate-600 mt-0.5 truncate">
                      {a.reason_for_visit}
                    </p>
                  )}
                </div>
                <button
                  type="button"
                  disabled={startMutation.isPending}
                  onClick={() => startMutation.mutate({ appointment_id: a.id })}
                  className="min-h-[42px] px-3.5 rounded-xl bg-[#0f766e] text-white text-xs font-semibold shrink-0 hover:bg-teal-800"
                >
                  Open Visit
                </button>
              </div>
            ))}
          </div>
        </section>
      )}

      {/* Filter + Encounters List */}
      <section className="space-y-3">
        <div className="flex items-center justify-between gap-2">
          <h2 className="font-semibold text-slate-900">Recent Encounters</h2>
          <div className="flex gap-1.5 text-xs font-semibold">
            {(
              [
                ["", "All"],
                ["draft", "Drafts"],
                ["signed", "Signed"],
              ] as const
            ).map(([val, label]) => (
              <button
                key={val || "all"}
                type="button"
                onClick={() => setStatusFilter(val)}
                className={`min-h-[36px] px-3 rounded-lg border ${
                  statusFilter === val
                    ? "bg-[#0f4c81] text-white border-[#0f4c81]"
                    : "bg-white text-slate-600 border-slate-200"
                }`}
              >
                {label}
              </button>
            ))}
          </div>
        </div>

        {encountersQuery.isLoading ? (
          <p className="text-sm text-slate-500">Loading encounters...</p>
        ) : encountersQuery.isError ? (
          <div
            role="alert"
            className="rounded-2xl bg-red-50 border border-red-200 p-4 text-sm text-red-700"
          >
            {encountersQuery.error instanceof ApiError
              ? encountersQuery.error.message
              : "Unable to load encounters."}
          </div>
        ) : encounters.length === 0 ? (
          <div className="bg-white rounded-2xl border border-dashed border-slate-300 p-8 text-center text-sm text-slate-600">
            No encounters recorded yet. Tap <strong>Start Encounter</strong>{" "}
            above or check in an appointment from the Schedule tab.
          </div>
        ) : (
          <div className="space-y-2.5">
            {encounters.map((enc) => (
              <button
                key={enc.id}
                type="button"
                onClick={() => setActiveEncounterId(enc.id)}
                className="w-full text-left bg-white rounded-2xl border border-slate-200 p-4 sm:p-5 hover:border-[#0f4c81] transition flex flex-col sm:flex-row sm:items-center justify-between gap-3"
              >
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span
                      className={`px-2.5 py-0.5 rounded-full text-xs font-semibold border inline-flex items-center gap-1 ${
                        enc.status === "signed"
                          ? "bg-emerald-50 text-emerald-800 border-emerald-200"
                          : "bg-amber-50 text-amber-800 border-amber-200"
                      }`}
                    >
                      {enc.status === "signed" ? (
                        <Lock className="w-3 h-3" />
                      ) : (
                        <Stethoscope className="w-3 h-3" />
                      )}
                      {enc.status === "signed" ? "Signed" : "Draft"}
                    </span>
                    <p className="font-semibold text-slate-900">
                      {enc.patient_name}
                    </p>
                    <span className="text-xs font-mono text-slate-500">
                      {enc.patient_mrn}
                    </span>
                  </div>
                  <p className="text-xs text-slate-600">
                    {enc.chief_complaint || "No chief complaint recorded"} •{" "}
                    {enc.prescription_count} Rx • {enc.lab_order_count} Labs
                    {enc.doctor_name ? ` • ${enc.doctor_name}` : ""}
                  </p>
                  {enc.patient_allergies.length > 0 && (
                    <p className="text-xs font-semibold text-red-700">
                      Allergies: {enc.patient_allergies.join(", ")}
                    </p>
                  )}
                </div>
                <span className="text-xs text-slate-400 shrink-0">
                  {new Date(enc.updated_at).toLocaleString()}
                </span>
              </button>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}

type EncounterTab = "vitals" | "soap" | "rx" | "labs";

function EncounterWorkspace({
  hospitalId,
  encounterId,
  isDoctor,
  onBack,
}: {
  hospitalId: string;
  encounterId: string;
  isDoctor: boolean;
  onBack: () => void;
}) {
  const qc = useQueryClient();
  const [tab, setTab] = useState<EncounterTab>(isDoctor ? "soap" : "vitals");
  const [banner, setBanner] = useState<{
    type: "ok" | "err";
    text: string;
  } | null>(null);

  // Vitals state
  const [chiefComplaint, setChiefComplaint] = useState("");
  const [vitals, setVitals] = useState<VitalsData>({});

  // SOAP state
  const [subjective, setSubjective] = useState("");
  const [objective, setObjective] = useState("");
  const [assessment, setAssessment] = useState("");
  const [plan, setPlan] = useState("");
  const [patientSummary, setPatientSummary] = useState("");

  // Addendum state
  const [addendumText, setAddendumText] = useState("");

  // Prescription builder state
  const templatesQuery = useQuery({
    queryKey: ["staff", hospitalId, "templates"],
    queryFn: () => encounterApi.listTemplates(hospitalId),
  });

  const [drugName, setDrugName] = useState("");
  const [dosage, setDosage] = useState("");
  const [frequency, setFrequency] = useState("");
  const [route, setRoute] = useState("Oral");
  const [duration, setDuration] = useState("");
  const [quantity, setQuantity] = useState("");
  const [instructions, setInstructions] = useState("");
  const [channel, setChannel] = useState<
    "internal_pharmacy" | "external_pharmacy"
  >("internal_pharmacy");

  // Lab order builder state
  const [labTestName, setLabTestName] = useState("");
  const [labTestCode, setLabTestCode] = useState("");
  const [labPriority, setLabPriority] = useState<"routine" | "urgent">(
    "routine"
  );
  const [labClinicalNotes, setLabClinicalNotes] = useState("");

  const detailQuery = useQuery({
    queryKey: ["staff", hospitalId, "encounter", encounterId],
    queryFn: () => encounterApi.get(hospitalId, encounterId),
  });

  const enc = detailQuery.data?.encounter;
  const [hydratedId, setHydratedId] = useState<string | null>(null);
  const [hydratedStatus, setHydratedStatus] = useState<string | null>(null);

  // Only hydrate SOAP/Vitals form state on initial encounter load or when status transitions
  // to signed — never wipe unsaved draft edits when adding/removing prescriptions or lab orders!
  useEffect(() => {
    if (!enc) return;
    if (hydratedId === enc.id && hydratedStatus === enc.status) return;
    setHydratedId(enc.id);
    setHydratedStatus(enc.status);
    setChiefComplaint(enc.chief_complaint || "");
    setVitals(enc.vitals || {});
    setSubjective(enc.subjective || "");
    setObjective(enc.objective || "");
    setAssessment(enc.assessment || "");
    setPlan(enc.plan || "");
    setPatientSummary(enc.patient_summary || "");
  }, [enc, hydratedId, hydratedStatus]);

  const refreshEncounter = () => {
    qc.invalidateQueries({
      queryKey: ["staff", hospitalId, "encounter", encounterId],
    });
    qc.invalidateQueries({ queryKey: ["staff", hospitalId, "encounters"] });
    qc.invalidateQueries({ queryKey: ["staff", hospitalId, "appointments"] });
    qc.invalidateQueries({ queryKey: ["staff", hospitalId, "lab-orders"] });
    qc.invalidateQueries({
      queryKey: ["staff", hospitalId, "pharmacy-orders"],
    });
    qc.invalidateQueries({ queryKey: ["hospital", hospitalId, "overview"] });
  };

  const vitalsMutation = useMutation({
    mutationFn: () =>
      encounterApi.updateVitals(hospitalId, encounterId, {
        chief_complaint: chiefComplaint,
        vitals,
      }),
    onSuccess: () => {
      setBanner({ type: "ok", text: "Triage vitals saved." });
      refreshEncounter();
    },
    onError: (err) =>
      setBanner({
        type: "err",
        text: err instanceof ApiError ? err.message : "Unable to save vitals.",
      }),
  });

  const notesMutation = useMutation({
    mutationFn: () =>
      encounterApi.updateNotes(hospitalId, encounterId, {
        chief_complaint: chiefComplaint,
        subjective,
        objective,
        assessment,
        plan,
        patient_summary: patientSummary,
      }),
    onSuccess: () => {
      setBanner({ type: "ok", text: "Clinical SOAP draft saved." });
      refreshEncounter();
    },
    onError: (err) =>
      setBanner({
        type: "err",
        text: err instanceof ApiError ? err.message : "Unable to save note.",
      }),
  });

  const signMutation = useMutation({
    mutationFn: async () => {
      // Save latest edits first, then sign & lock
      await encounterApi.updateNotes(hospitalId, encounterId, {
        chief_complaint: chiefComplaint,
        subjective,
        objective,
        assessment,
        plan,
        patient_summary: patientSummary,
      });
      return encounterApi.sign(hospitalId, encounterId);
    },
    onSuccess: (res) => {
      setBanner({
        type: "ok",
        text: res.pharmacy_order_created
          ? "Encounter signed & locked. Hospital pharmacy order queued automatically and released summary is visible in the Patient Portal."
          : "Encounter signed & locked. Released summary and prescriptions are now visible in the Patient Portal.",
      });
      refreshEncounter();
    },
    onError: (err) =>
      setBanner({
        type: "err",
        text: err instanceof ApiError ? err.message : "Unable to sign encounter.",
      }),
  });

  const addendumMutation = useMutation({
    mutationFn: () =>
      encounterApi.addAddendum(hospitalId, encounterId, addendumText),
    onSuccess: () => {
      setAddendumText("");
      setBanner({ type: "ok", text: "Addendum appended to signed record." });
      refreshEncounter();
    },
    onError: (err) =>
      setBanner({
        type: "err",
        text: err instanceof ApiError ? err.message : "Unable to add addendum.",
      }),
  });

  const addRxMutation = useMutation({
    mutationFn: () =>
      encounterApi.addPrescription(hospitalId, encounterId, {
        drug_name: drugName,
        dosage,
        frequency,
        route,
        duration,
        quantity,
        instructions,
        fulfillment_channel: channel,
      }),
    onSuccess: () => {
      setDrugName("");
      setDosage("");
      setFrequency("");
      setDuration("");
      setQuantity("");
      setInstructions("");
      setBanner({ type: "ok", text: "Prescription added." });
      refreshEncounter();
    },
    onError: (err) =>
      setBanner({
        type: "err",
        text:
          err instanceof ApiError ? err.message : "Unable to add prescription.",
      }),
  });

  const deleteRxMutation = useMutation({
    mutationFn: (rxId: string) =>
      encounterApi.deletePrescription(hospitalId, encounterId, rxId),
    onSuccess: () => {
      setBanner({ type: "ok", text: "Prescription removed." });
      refreshEncounter();
    },
    onError: (err) =>
      setBanner({
        type: "err",
        text:
          err instanceof ApiError
            ? err.message
            : "Unable to remove prescription.",
      }),
  });

  const addLabMutation = useMutation({
    mutationFn: () =>
      labApi.createOrder(hospitalId, encounterId, {
        test_name: labTestName,
        test_code: labTestCode,
        priority: labPriority,
        clinical_notes: labClinicalNotes,
      }),
    onSuccess: () => {
      setLabTestName("");
      setLabTestCode("");
      setLabPriority("routine");
      setLabClinicalNotes("");
      setBanner({
        type: "ok",
        text: "Lab order sent to the hospital laboratory queue.",
      });
      refreshEncounter();
    },
    onError: (err) =>
      setBanner({
        type: "err",
        text:
          err instanceof ApiError ? err.message : "Unable to create lab order.",
      }),
  });

  const cancelLabMutation = useMutation({
    mutationFn: (orderId: string) =>
      labApi.updateStatus(hospitalId, orderId, "cancelled"),
    onSuccess: () => {
      setBanner({ type: "ok", text: "Lab order cancelled." });
      refreshEncounter();
    },
    onError: (err) =>
      setBanner({
        type: "err",
        text:
          err instanceof ApiError ? err.message : "Unable to cancel lab order.",
      }),
  });

  if (detailQuery.isLoading) {
    return <p className="text-sm text-slate-500">Loading encounter...</p>;
  }

  if (detailQuery.isError || !enc) {
    return (
      <div className="space-y-3">
        <button
          type="button"
          onClick={onBack}
          className="min-h-[40px] inline-flex items-center gap-1.5 text-sm font-semibold text-[#0f4c81] hover:underline"
        >
          <ArrowLeft className="w-4 h-4" /> Back to Encounters
        </button>
        <div
          role="alert"
          className="rounded-2xl bg-red-50 border border-red-200 p-4 text-sm text-red-700"
        >
          {detailQuery.error instanceof ApiError
            ? detailQuery.error.message
            : "Unable to load encounter."}
        </div>
      </div>
    );
  }

  const isSigned = enc.status === "signed";

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between gap-2">
        <button
          type="button"
          onClick={onBack}
          className="min-h-[40px] inline-flex items-center gap-1.5 text-sm font-semibold text-[#0f4c81] hover:underline"
        >
          <ArrowLeft className="w-4 h-4" /> Back to Encounters
        </button>

        <span
          className={`px-3 py-1 rounded-full text-xs font-semibold border inline-flex items-center gap-1.5 ${
            isSigned
              ? "bg-emerald-50 text-emerald-800 border-emerald-200"
              : "bg-amber-50 text-amber-800 border-amber-200"
          }`}
        >
          {isSigned ? (
            <>
              <Lock className="w-3.5 h-3.5" /> Signed &amp; Locked
            </>
          ) : (
            "Draft Encounter"
          )}
        </span>
      </div>

      {/* Patient Clinical Header */}
      <div className="bg-white rounded-2xl border border-slate-200 p-4 sm:p-5 space-y-3">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div>
            <h1 className="text-lg sm:text-xl font-bold text-slate-900">
              {enc.patient.full_name}
            </h1>
            <p className="text-xs text-slate-500 mt-0.5">
              MRN: <span className="font-mono">{enc.patient.mrn}</span>
              {enc.patient.date_of_birth
                ? ` • DOB: ${enc.patient.date_of_birth}`
                : ""}
              {enc.patient.sex ? ` • ${enc.patient.sex}` : ""}
              {enc.patient.blood_group
                ? ` • Blood: ${enc.patient.blood_group}`
                : ""}
            </p>
          </div>
          {isSigned && enc.signed_at && (
            <p className="text-xs text-emerald-700 font-medium">
              Signed by {enc.signed_by_name} on{" "}
              {new Date(enc.signed_at).toLocaleString()}
            </p>
          )}
        </div>

        {enc.patient.allergies.length > 0 && (
          <div className="rounded-xl bg-red-50 border border-red-200 px-3.5 py-2.5 flex items-center gap-2 text-xs text-red-800 font-semibold">
            <AlertTriangle className="w-4 h-4 text-red-600 shrink-0" />
            Allergies: {enc.patient.allergies.join(", ")}
          </div>
        )}
      </div>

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

      {/* Section Tabs */}
      <div className="grid grid-cols-4 p-1 rounded-xl bg-slate-200/70 text-xs sm:text-sm font-semibold">
        <button
          type="button"
          onClick={() => setTab("vitals")}
          className={`min-h-[42px] rounded-lg inline-flex items-center justify-center gap-1.5 transition ${
            tab === "vitals"
              ? "bg-white text-[#0f4c81] shadow-xs"
              : "text-slate-600"
          }`}
        >
          <Activity className="w-4 h-4" />
          Vitals
        </button>
        <button
          type="button"
          onClick={() => setTab("soap")}
          className={`min-h-[42px] rounded-lg inline-flex items-center justify-center gap-1.5 transition ${
            tab === "soap"
              ? "bg-white text-[#0f4c81] shadow-xs"
              : "text-slate-600"
          }`}
        >
          <FileCheck2 className="w-4 h-4" />
          SOAP
        </button>
        <button
          type="button"
          onClick={() => setTab("rx")}
          className={`min-h-[42px] rounded-lg inline-flex items-center justify-center gap-1.5 transition ${
            tab === "rx"
              ? "bg-white text-[#0f4c81] shadow-xs"
              : "text-slate-600"
          }`}
        >
          <Pill className="w-4 h-4" />
          Rx ({enc.prescriptions.length})
        </button>
        <button
          type="button"
          onClick={() => setTab("labs")}
          className={`min-h-[42px] rounded-lg inline-flex items-center justify-center gap-1.5 transition ${
            tab === "labs"
              ? "bg-white text-[#0f4c81] shadow-xs"
              : "text-slate-600"
          }`}
        >
          <FlaskConical className="w-4 h-4" />
          Labs ({enc.lab_orders.length})
        </button>
      </div>

      {/* TAB 1: TRIAGE VITALS */}
      {tab === "vitals" && (
        <form
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            setBanner(null);
            vitalsMutation.mutate();
          }}
          className="bg-white rounded-2xl border border-slate-200 p-5 sm:p-6 space-y-4"
        >
          <div>
            <label className="block text-xs font-semibold text-slate-700 mb-1">
              Chief Complaint
            </label>
            <input
              type="text"
              disabled={isSigned}
              value={chiefComplaint}
              onChange={(e) => setChiefComplaint(e.target.value)}
              placeholder="e.g. Persistent headache and mild fever for 2 days"
              className="w-full min-h-[44px] px-3.5 rounded-xl border border-slate-300 disabled:bg-slate-50"
            />
          </div>

          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
            {(
              [
                ["bp_systolic", "BP Systolic (mmHg)", "120"],
                ["bp_diastolic", "BP Diastolic (mmHg)", "80"],
                ["temp_c", "Temp (°C)", "36.8"],
                ["pulse_bpm", "Pulse (bpm)", "76"],
                ["resp_rate", "Resp Rate (/min)", "16"],
                ["spo2_pct", "SpO2 (%)", "98"],
                ["weight_kg", "Weight (kg)", "70"],
                ["height_cm", "Height (cm)", "172"],
              ] as const
            ).map(([field, label, placeholder]) => (
              <div key={field}>
                <label className="block text-xs font-semibold text-slate-700 mb-1">
                  {label}
                </label>
                <input
                  type="text"
                  inputMode="decimal"
                  disabled={isSigned}
                  value={vitals[field] ?? ""}
                  onChange={(e) =>
                    setVitals((v) => ({ ...v, [field]: e.target.value }))
                  }
                  placeholder={placeholder}
                  className="w-full min-h-[44px] px-3 rounded-xl border border-slate-300 disabled:bg-slate-50"
                />
              </div>
            ))}
          </div>

          <div>
            <label className="block text-xs font-semibold text-slate-700 mb-1">
              Triage Notes
            </label>
            <textarea
              rows={2}
              disabled={isSigned}
              value={vitals.notes ?? ""}
              onChange={(e) =>
                setVitals((v) => ({ ...v, notes: e.target.value }))
              }
              placeholder="Optional triage observations..."
              className="w-full p-3 rounded-xl border border-slate-300 disabled:bg-slate-50"
            />
          </div>

          {!isSigned && (
            <button
              type="submit"
              disabled={vitalsMutation.isPending}
              className="w-full sm:w-auto min-h-[46px] px-6 rounded-xl bg-[#0f766e] text-white text-sm font-semibold hover:bg-teal-800 disabled:opacity-50"
            >
              {vitalsMutation.isPending ? "Saving..." : "Save Vitals"}
            </button>
          )}
        </form>
      )}

      {/* TAB 2: SOAP CLINICAL NOTE & ADDENDA */}
      {tab === "soap" && (
        <div className="space-y-5">
          <div className="bg-white rounded-2xl border border-slate-200 p-5 sm:p-6 space-y-4">
            {!isDoctor && !isSigned && (
              <div className="rounded-xl bg-sky-50 border border-sky-200 px-4 py-2.5 text-xs text-[#0f4c81]">
                Read-only view for Nurses. Only a Doctor can edit and sign SOAP
                clinical notes.
              </div>
            )}

            {isDoctor && !isSigned && (
              <div className="flex flex-wrap items-center justify-between gap-2 pb-2 border-b border-slate-100">
                <select
                  value=""
                  onChange={(e) => {
                    const tpl = (templatesQuery.data?.templates ?? []).find(
                      (t) => t.id === e.target.value
                    );
                    if (tpl) {
                      setSubjective(tpl.subjective);
                      setObjective(tpl.objective);
                      setAssessment(tpl.assessment);
                      setPlan(tpl.plan);
                    }
                  }}
                  className="rounded-lg border border-slate-300 px-3 py-1.5 text-xs bg-white"
                >
                  <option value="">Apply saved SOAP template...</option>
                  {(templatesQuery.data?.templates ?? []).map((t) => (
                    <option key={t.id} value={t.id}>
                      {t.name}
                    </option>
                  ))}
                </select>
                <button
                  type="button"
                  onClick={async () => {
                    const name = window.prompt("Template name (e.g. Malaria Workup):");
                    if (!name?.trim()) return;
                    await encounterApi.createTemplate(hospitalId, {
                      name: name.trim(),
                      subjective,
                      objective,
                      assessment,
                      plan,
                    });
                    qc.invalidateQueries({ queryKey: ["staff", hospitalId, "templates"] });
                  }}
                  className="text-xs font-semibold text-[#0b3b66] hover:underline"
                >
                  + Save current note as template
                </button>
              </div>
            )}

            {(
              [
                [
                  "Subjective (S)",
                  subjective,
                  setSubjective,
                  "Symptoms, history of present illness, patient's own words...",
                ],
                [
                  "Objective (O)",
                  objective,
                  setObjective,
                  "Physical examination findings, vitals review...",
                ],
                [
                  "Assessment / Diagnosis (A)",
                  assessment,
                  setAssessment,
                  "Primary diagnosis, differential, ICD-10 if applicable...",
                ],
                [
                  "Plan (P)",
                  plan,
                  setPlan,
                  "Treatment plan, labs/medications ordered, follow-up interval...",
                ],
                [
                  "Patient-Facing Summary (Released to Patient Portal upon signing)",
                  patientSummary,
                  setPatientSummary,
                  "Clear home-care instructions and warning signs for the patient...",
                ],
              ] as const
            ).map(([label, val, setter, placeholder]) => (
              <div key={label}>
                <label className="block text-xs font-semibold text-slate-700 mb-1">
                  {label}
                </label>
                <textarea
                  rows={3}
                  disabled={isSigned || !isDoctor}
                  value={val}
                  onChange={(e) => setter(e.target.value)}
                  placeholder={placeholder}
                  className="w-full p-3 rounded-xl border border-slate-300 disabled:bg-slate-50 text-sm"
                />
              </div>
            ))}

            {isDoctor && !isSigned && (
              <div className="flex flex-col sm:flex-row gap-3 pt-2">
                <button
                  type="button"
                  disabled={notesMutation.isPending}
                  onClick={() => {
                    setBanner(null);
                    notesMutation.mutate();
                  }}
                  className="min-h-[46px] px-5 rounded-xl border border-slate-300 bg-white text-slate-800 text-sm font-semibold hover:bg-slate-50 disabled:opacity-50"
                >
                  {notesMutation.isPending ? "Saving..." : "Save Draft"}
                </button>
                <button
                  type="button"
                  disabled={signMutation.isPending}
                  onClick={() => {
                    if (
                      window.confirm(
                        "Finalize and sign this clinical encounter? Once signed, the note and prescriptions are permanently locked and released to the Patient Portal."
                      )
                    ) {
                      setBanner(null);
                      signMutation.mutate();
                    }
                  }}
                  className="min-h-[46px] px-6 rounded-xl bg-[#0f4c81] text-white text-sm font-semibold inline-flex items-center justify-center gap-2 hover:bg-[#0b3962] disabled:opacity-50"
                >
                  <Lock className="w-4 h-4" />
                  {signMutation.isPending
                    ? "Signing..."
                    : "Finalize & Sign Note"}
                </button>
              </div>
            )}
          </div>

          {/* Append-Only Addenda (Once Signed) */}
          {isSigned && (
            <div className="bg-white rounded-2xl border border-slate-200 p-5 sm:p-6 space-y-4">
              <h2 className="font-semibold text-slate-900 text-sm">
                Addenda ({enc.addenda.length})
              </h2>

              {enc.addenda.length > 0 && (
                <div className="space-y-2.5">
                  {enc.addenda.map((a) => (
                    <div
                      key={a.id}
                      className="rounded-xl bg-slate-50 border border-slate-200 p-3.5 text-sm"
                    >
                      <p className="text-slate-800 whitespace-pre-wrap">
                        {a.content}
                      </p>
                      <p className="text-xs text-slate-500 mt-1.5">
                        — {a.author_name},{" "}
                        {new Date(a.created_at).toLocaleString()}
                      </p>
                    </div>
                  ))}
                </div>
              )}

              {isDoctor && (
                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    setBanner(null);
                    addendumMutation.mutate();
                  }}
                  className="space-y-2.5"
                >
                  <textarea
                    rows={2}
                    required
                    value={addendumText}
                    onChange={(e) => setAddendumText(e.target.value)}
                    placeholder="Append a timestamped clinical addendum..."
                    className="w-full p-3 rounded-xl border border-slate-300 text-sm"
                  />
                  <button
                    type="submit"
                    disabled={addendumMutation.isPending}
                    className="min-h-[42px] px-4 rounded-xl bg-[#0f4c81] text-white text-xs font-semibold hover:bg-[#0b3962] disabled:opacity-50"
                  >
                    {addendumMutation.isPending
                      ? "Appending..."
                      : "Append Addendum"}
                  </button>
                </form>
              )}
            </div>
          )}
        </div>
      )}

      {/* TAB 3: PRESCRIPTIONS */}
      {tab === "rx" && (
        <div className="space-y-4">
          {isDoctor && !isSigned && (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                setBanner(null);
                addRxMutation.mutate();
              }}
              className="bg-white rounded-2xl border border-slate-200 p-5 sm:p-6 space-y-3.5"
            >
              <h2 className="font-semibold text-slate-900 text-sm flex items-center gap-2">
                <Plus className="w-4 h-4 text-[#0f766e]" />
                Add Medication Prescription
              </h2>

              {(() => {
                const dn = drugName.trim().toLowerCase();
                const allergies = enc.patient.allergies ?? [];
                if (!dn || allergies.length === 0) return null;
                const conflicts = allergies.filter((raw) => {
                  const a = raw.toLowerCase();
                  if (dn.includes(a) || a.includes(dn)) return true;
                  if (
                    a.includes("penicillin") &&
                    ["amoxicillin", "ampicillin", "augmentin", "cloxacillin"].some((m) =>
                      dn.includes(m)
                    )
                  )
                    return true;
                  if (
                    a.includes("sulfa") &&
                    ["bactrim", "cotrimoxazole", "septrin", "sulfamethoxazole"].some((m) =>
                      dn.includes(m)
                    )
                  )
                    return true;
                  if (
                    a.includes("nsaid") &&
                    ["ibuprofen", "diclofenac", "naproxen", "aspirin"].some((m) =>
                      dn.includes(m)
                    )
                  )
                    return true;
                  return false;
                });
                if (conflicts.length === 0) return null;
                return (
                  <div
                    role="alert"
                    className="rounded-xl bg-red-50 border border-red-300 px-3.5 py-2.5 text-xs text-red-800 font-semibold"
                  >
                    Allergy Alert: "{drugName}" may conflict with patient&apos;s
                    recorded allergy ({conflicts.join(", ")}).
                  </div>
                );
              })()}

              <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                <input
                  type="text"
                  required
                  value={drugName}
                  onChange={(e) => setDrugName(e.target.value)}
                  placeholder="Drug Name * (e.g. Amlodipine)"
                  className="min-h-[44px] px-3.5 rounded-xl border border-slate-300"
                />
                <input
                  type="text"
                  required
                  value={dosage}
                  onChange={(e) => setDosage(e.target.value)}
                  placeholder="Dosage * (e.g. 5mg)"
                  className="min-h-[44px] px-3.5 rounded-xl border border-slate-300"
                />
                <input
                  type="text"
                  required
                  value={frequency}
                  onChange={(e) => setFrequency(e.target.value)}
                  placeholder="Frequency * (e.g. Once daily)"
                  className="min-h-[44px] px-3.5 rounded-xl border border-slate-300"
                />
                <input
                  type="text"
                  value={route}
                  onChange={(e) => setRoute(e.target.value)}
                  placeholder="Route (Oral, IV, Topical)"
                  className="min-h-[44px] px-3.5 rounded-xl border border-slate-300"
                />
                <input
                  type="text"
                  value={duration}
                  onChange={(e) => setDuration(e.target.value)}
                  placeholder="Duration (e.g. 30 days)"
                  className="min-h-[44px] px-3.5 rounded-xl border border-slate-300"
                />
                <input
                  type="text"
                  value={quantity}
                  onChange={(e) => setQuantity(e.target.value)}
                  placeholder="Quantity (e.g. 30 tablets)"
                  className="min-h-[44px] px-3.5 rounded-xl border border-slate-300"
                />
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <input
                  type="text"
                  value={instructions}
                  onChange={(e) => setInstructions(e.target.value)}
                  placeholder="Instructions (e.g. Take after breakfast)"
                  className="min-h-[44px] px-3.5 rounded-xl border border-slate-300"
                />
                <select
                  value={channel}
                  onChange={(e) =>
                    setChannel(
                      e.target.value as
                        | "internal_pharmacy"
                        | "external_pharmacy"
                    )
                  }
                  className="min-h-[44px] px-3 rounded-xl border border-slate-300 bg-white"
                >
                  <option value="internal_pharmacy">
                    Hospital Pharmacy (Internal Order)
                  </option>
                  <option value="external_pharmacy">External Pharmacy</option>
                </select>
              </div>

              <button
                type="submit"
                disabled={addRxMutation.isPending}
                className="min-h-[44px] px-5 rounded-xl bg-[#0f4c81] text-white text-sm font-semibold hover:bg-[#0b3962] disabled:opacity-50"
              >
                {addRxMutation.isPending ? "Adding..." : "Add Prescription"}
              </button>
            </form>
          )}

          {enc.pharmacy_order && (
            <div className="rounded-2xl bg-teal-50 border border-teal-200 p-4 flex flex-wrap items-center justify-between gap-2 text-xs sm:text-sm">
              <div>
                <p className="font-semibold text-[#0f766e]">
                  Hospital Pharmacy Order Status:{" "}
                  <span className="uppercase">
                    {enc.pharmacy_order.status.replace("_", " ")}
                  </span>
                </p>
                {enc.pharmacy_order.pharmacist_name && (
                  <p className="text-xs text-slate-600 mt-0.5">
                    Handled by {enc.pharmacy_order.pharmacist_name}
                  </p>
                )}
              </div>
              {enc.pharmacy_order.dispensed_at && (
                <span className="text-xs font-medium text-emerald-700">
                  Dispensed{" "}
                  {new Date(enc.pharmacy_order.dispensed_at).toLocaleString()}
                </span>
              )}
            </div>
          )}

          <div className="bg-white rounded-2xl border border-slate-200 divide-y divide-slate-100">
            {enc.prescriptions.length === 0 ? (
              <p className="p-5 text-sm text-slate-500">
                No prescriptions added to this encounter yet.
              </p>
            ) : (
              enc.prescriptions.map((rx) => (
                <div
                  key={rx.id}
                  className="p-4 flex items-start justify-between gap-3"
                >
                  <div className="space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <p className="font-semibold text-sm text-slate-900">
                        {rx.drug_name} — {rx.dosage}
                      </p>
                      <span className="px-2 py-0.5 rounded-full bg-teal-50 text-[#0f766e] text-[11px] font-semibold">
                        {rx.fulfillment_channel === "internal_pharmacy"
                          ? "Hospital Pharmacy"
                          : "External Pharmacy"}
                      </span>
                    </div>
                    <p className="text-xs text-slate-600">
                      {rx.frequency} • {rx.route}
                      {rx.duration ? ` • ${rx.duration}` : ""}
                      {rx.quantity ? ` • Qty: ${rx.quantity}` : ""}
                    </p>
                    {rx.instructions && (
                      <p className="text-xs text-slate-500">
                        {rx.instructions}
                      </p>
                    )}
                  </div>

                  {isDoctor && !isSigned && (
                    <button
                      type="button"
                      aria-label="Remove prescription"
                      onClick={() => deleteRxMutation.mutate(rx.id)}
                      className="min-h-[40px] min-w-[40px] flex items-center justify-center rounded-lg text-slate-400 hover:text-red-600 hover:bg-red-50"
                    >
                      <Trash2 className="w-4 h-4" />
                    </button>
                  )}
                </div>
              ))
            )}
          </div>
        </div>
      )}

      {/* TAB 4: LAB ORDERS & RESULTS */}
      {tab === "labs" && (
        <div className="space-y-4">
          {isDoctor && (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                setBanner(null);
                addLabMutation.mutate();
              }}
              className="bg-white rounded-2xl border border-slate-200 p-5 sm:p-6 space-y-3.5"
            >
              <h2 className="font-semibold text-slate-900 text-sm flex items-center gap-2">
                <Plus className="w-4 h-4 text-[#0f766e]" />
                Order Laboratory Test
              </h2>

              <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                <input
                  type="text"
                  required
                  value={labTestName}
                  onChange={(e) => setLabTestName(e.target.value)}
                  placeholder="Test Name * (e.g. Complete Blood Count)"
                  className="min-h-[44px] px-3.5 rounded-xl border border-slate-300"
                />
                <input
                  type="text"
                  value={labTestCode}
                  onChange={(e) => setLabTestCode(e.target.value)}
                  placeholder="Test Code (optional, e.g. CBC)"
                  className="min-h-[44px] px-3.5 rounded-xl border border-slate-300"
                />
                <select
                  value={labPriority}
                  onChange={(e) =>
                    setLabPriority(e.target.value as "routine" | "urgent")
                  }
                  className="min-h-[44px] px-3 rounded-xl border border-slate-300 bg-white"
                >
                  <option value="routine">Priority: Routine</option>
                  <option value="urgent">Priority: Urgent</option>
                </select>
              </div>

              <input
                type="text"
                value={labClinicalNotes}
                onChange={(e) => setLabClinicalNotes(e.target.value)}
                placeholder="Clinical indication / notes for Lab Tech..."
                className="w-full min-h-[44px] px-3.5 rounded-xl border border-slate-300"
              />

              <button
                type="submit"
                disabled={addLabMutation.isPending}
                className="min-h-[44px] px-5 rounded-xl bg-[#0f4c81] text-white text-sm font-semibold hover:bg-[#0b3962] disabled:opacity-50"
              >
                {addLabMutation.isPending ? "Ordering..." : "Submit Lab Order"}
              </button>
            </form>
          )}

          <div className="space-y-3">
            {enc.lab_orders.length === 0 ? (
              <div className="bg-white rounded-2xl border border-slate-200 p-5 text-sm text-slate-500">
                No lab tests ordered for this encounter yet.
              </div>
            ) : (
              enc.lab_orders.map((lo) => (
                <div
                  key={lo.id}
                  className="bg-white rounded-2xl border border-slate-200 p-4 sm:p-5 space-y-3"
                >
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div>
                      <div className="flex flex-wrap items-center gap-2">
                        {lo.priority === "urgent" && (
                          <span className="px-2 py-0.5 rounded-full bg-red-600 text-white text-[10px] font-bold uppercase">
                            Urgent
                          </span>
                        )}
                        <p className="font-semibold text-sm text-slate-900">
                          {lo.test_name}
                          {lo.test_code ? (
                            <span className="ml-1.5 text-xs font-mono text-slate-500">
                              ({lo.test_code})
                            </span>
                          ) : null}
                        </p>
                        <span className="px-2 py-0.5 rounded-full bg-sky-50 text-[#0f4c81] text-[11px] font-semibold capitalize">
                          {lo.status.replace("_", " ")}
                        </span>
                      </div>
                      {lo.clinical_notes && (
                        <p className="text-xs text-slate-500 mt-1">
                          {lo.clinical_notes}
                        </p>
                      )}
                    </div>

                    {isDoctor && lo.status === "ordered" && (
                      <button
                        type="button"
                        disabled={cancelLabMutation.isPending}
                        onClick={() => cancelLabMutation.mutate(lo.id)}
                        className="text-xs font-semibold text-red-700 hover:underline"
                      >
                        Cancel
                      </button>
                    )}
                  </div>

                  {lo.results.length > 0 && (
                    <div className="rounded-xl bg-slate-50 border border-slate-200 divide-y divide-slate-200/70">
                      {lo.results.map((res) => (
                        <div
                          key={res.id}
                          className="px-3.5 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs"
                        >
                          <div>
                            <span className="font-semibold text-slate-900">
                              {res.parameter_name}:
                            </span>{" "}
                            <span className="font-bold text-[#0f4c81]">
                              {res.result_value} {res.unit}
                            </span>
                            {res.reference_range && (
                              <span className="text-slate-500 ml-1.5">
                                (Ref: {res.reference_range})
                              </span>
                            )}
                          </div>
                          <span
                            className={`px-2 py-0.5 rounded-full text-[10px] font-bold uppercase ${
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
                      ))}
                    </div>
                  )}
                </div>
              ))
            )}
          </div>
        </div>
      )}
    </div>
  );
}
