import { useEffect, useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowLeft,
  CalendarDays,
  Edit3,
  Link2,
  Phone,
  Search,
  UserPlus,
  X,
} from "lucide-react";
import {
  ApiError,
  patientApi,
  type HospitalPatientChart,
  type UpsertHospitalPatientInput,
} from "../api/client";
import { useAuth } from "../features/auth/AuthContext";

const BLOOD_GROUPS = ["", "A+", "A-", "B+", "B-", "AB+", "AB-", "O+", "O-"];

function splitTags(raw: string): string[] {
  return raw
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);
}

export function PatientsPage() {
  const { user, activeHospitalId } = useAuth();
  const [search, setSearch] = useState("");
  const [selectedChartId, setSelectedChartId] = useState<string | null>(null);
  const [showRegister, setShowRegister] = useState(false);

  useEffect(() => {
    setSelectedChartId(null);
    setShowRegister(false);
  }, [activeHospitalId]);

  const roles =
    user?.memberships
      .filter((m) => m.hospital_id === activeHospitalId)
      .map((m) => m.role) ?? [];
  const canAccessRegistry = roles.some((r) =>
    ["hospital_admin", "receptionist", "nurse", "doctor"].includes(r)
  );

  const listQuery = useQuery({
    queryKey: ["staff", activeHospitalId, "patients", search],
    queryFn: () => patientApi.list(activeHospitalId!, search),
    enabled: Boolean(activeHospitalId && canAccessRegistry),
  });

  if (!activeHospitalId || !canAccessRegistry) {
    return (
      <div className="bg-white rounded-2xl border border-slate-200 p-6 text-sm text-slate-600">
        Patient registry access requires Receptionist, Nurse, Doctor, or
        Hospital Admin role. Use <strong>Lab</strong> or{" "}
        <strong>Pharmacy</strong> for order-scoped patient details.
      </div>
    );
  }

  if (selectedChartId) {
    return (
      <PatientChartDetail
        hospitalId={activeHospitalId}
        chartId={selectedChartId}
        onBack={() => setSelectedChartId(null)}
      />
    );
  }

  const patients = listQuery.data?.patients ?? [];

  return (
    <div className="space-y-5">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <h1 className="text-xl sm:text-2xl font-bold text-slate-900">
            Patients &amp; EMR
          </h1>
          <p className="text-sm text-slate-600">
            Hospital-scoped medical charts, demographics, and allergy alerts.
          </p>
        </div>

        <button
          type="button"
          onClick={() => setShowRegister((v) => !v)}
          className="min-h-[44px] px-4 rounded-xl bg-[#0f4c81] text-white text-sm font-semibold inline-flex items-center justify-center gap-2 hover:bg-[#0b3962] transition"
        >
          {showRegister ? (
            <>
              <X className="w-4 h-4" /> Close Form
            </>
          ) : (
            <>
              <UserPlus className="w-4 h-4" /> Register Patient
            </>
          )}
        </button>
      </div>

      {showRegister && (
        <PatientFormCard
          hospitalId={activeHospitalId}
          mode="create"
          onSaved={(created) => {
            setShowRegister(false);
            setSelectedChartId(created.id);
          }}
          onCancel={() => setShowRegister(false)}
        />
      )}

      {/* Search Bar */}
      <div className="relative">
        <Search className="w-4 h-4 text-slate-400 absolute left-3.5 top-1/2 -translate-y-1/2 pointer-events-none" />
        <input
          type="search"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder="Search by patient name, MRN, phone, or email..."
          className="w-full min-h-[46px] pl-10 pr-4 rounded-xl border border-slate-300 bg-white text-slate-900 focus:outline-none focus:ring-2 focus:ring-[#0f4c81]"
        />
      </div>

      {/* Patient Cards */}
      {listQuery.isLoading ? (
        <p className="text-sm text-slate-500">Loading patients...</p>
      ) : listQuery.isError ? (
        <div
          role="alert"
          className="rounded-2xl bg-red-50 border border-red-200 p-4 text-sm text-red-700"
        >
          {listQuery.error instanceof ApiError
            ? listQuery.error.message
            : "Unable to load patients."}
        </div>
      ) : patients.length === 0 ? (
        <div className="bg-white rounded-2xl border border-dashed border-slate-300 p-8 text-center text-sm text-slate-600">
          No patients match your search. Tap <strong>Register Patient</strong>{" "}
          to create a new hospital chart.
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
          {patients.map((p) => (
            <button
              key={p.id}
              type="button"
              onClick={() => setSelectedChartId(p.id)}
              className="text-left bg-white rounded-2xl border border-slate-200 p-4 sm:p-5 hover:border-[#0f4c81] transition shadow-2xs space-y-2.5"
            >
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <p className="font-semibold text-slate-900 truncate">
                    {p.full_name}
                  </p>
                  <p className="text-xs font-mono text-slate-500 mt-0.5">
                    {p.mrn}
                  </p>
                </div>
                <div className="flex items-center gap-1.5 shrink-0">
                  {p.blood_group && (
                    <span className="px-2 py-0.5 rounded-full bg-rose-50 text-rose-700 border border-rose-200 text-xs font-semibold">
                      {p.blood_group}
                    </span>
                  )}
                  {p.patient_id && (
                    <span
                      title="Linked to global Patient Portal account"
                      className="px-2 py-0.5 rounded-full bg-teal-50 text-[#0f766e] border border-teal-200 text-[11px] font-semibold inline-flex items-center gap-1"
                    >
                      <Link2 className="w-3 h-3" /> Portal
                    </span>
                  )}
                </div>
              </div>

              <div className="flex flex-wrap items-center gap-3 text-xs text-slate-600">
                {p.phone && (
                  <span className="inline-flex items-center gap-1">
                    <Phone className="w-3.5 h-3.5 text-slate-400" />
                    {p.phone}
                  </span>
                )}
                {p.date_of_birth && <span>DOB: {p.date_of_birth}</span>}
                {p.sex && <span className="capitalize">{p.sex}</span>}
              </div>

              {p.allergies.length > 0 && (
                <div className="flex flex-wrap items-center gap-1.5 pt-1">
                  <AlertTriangle className="w-3.5 h-3.5 text-red-600 shrink-0" />
                  {p.allergies.map((a) => (
                    <span
                      key={a}
                      className="px-2 py-0.5 rounded-md bg-red-50 text-red-700 border border-red-200 text-[11px] font-semibold"
                    >
                      Allergy: {a}
                    </span>
                  ))}
                </div>
              )}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

function PatientChartDetail({
  hospitalId,
  chartId,
  onBack,
}: {
  hospitalId: string;
  chartId: string;
  onBack: () => void;
}) {
  const [editing, setEditing] = useState(false);

  const chartQuery = useQuery({
    queryKey: ["staff", hospitalId, "patient-chart", chartId],
    queryFn: () => patientApi.getChart(hospitalId, chartId),
  });

  if (chartQuery.isLoading) {
    return <p className="text-sm text-slate-500">Loading patient chart...</p>;
  }

  const chart = chartQuery.data?.patient;
  const appointments = chartQuery.data?.appointments ?? [];

  if (chartQuery.isError || !chart) {
    return (
      <div className="space-y-3">
        <button
          type="button"
          onClick={onBack}
          className="inline-flex items-center gap-1.5 text-sm font-semibold text-[#0f4c81]"
        >
          <ArrowLeft className="w-4 h-4" /> Back to Patients
        </button>
        <div
          role="alert"
          className="rounded-2xl bg-red-50 border border-red-200 p-4 text-sm text-red-700"
        >
          {chartQuery.error instanceof ApiError
            ? chartQuery.error.message
            : "Patient chart not found."}
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between gap-3">
        <button
          type="button"
          onClick={onBack}
          className="min-h-[40px] inline-flex items-center gap-1.5 text-sm font-semibold text-[#0f4c81] hover:underline"
        >
          <ArrowLeft className="w-4 h-4" /> Back to Patients
        </button>

        <button
          type="button"
          onClick={() => setEditing((v) => !v)}
          className="min-h-[40px] px-3.5 rounded-xl border border-slate-300 bg-white text-xs font-semibold text-slate-800 inline-flex items-center gap-1.5 hover:bg-slate-50"
        >
          <Edit3 className="w-3.5 h-3.5" />
          {editing ? "Cancel Edit" : "Edit Chart"}
        </button>
      </div>

      {/* Prominent Allergy Alert Banner */}
      {chart.allergies.length > 0 && (
        <div className="rounded-2xl bg-red-50 border border-red-200 p-4 flex items-start gap-3">
          <AlertTriangle className="w-5 h-5 text-red-600 shrink-0 mt-0.5" />
          <div>
            <p className="text-sm font-bold text-red-800">Known Allergies</p>
            <div className="flex flex-wrap gap-1.5 mt-1.5">
              {chart.allergies.map((a) => (
                <span
                  key={a}
                  className="px-2.5 py-0.5 rounded-full bg-white text-red-700 border border-red-200 text-xs font-semibold"
                >
                  {a}
                </span>
              ))}
            </div>
          </div>
        </div>
      )}

      {editing ? (
        <PatientFormCard
          hospitalId={hospitalId}
          mode="edit"
          initial={chart}
          onSaved={() => setEditing(false)}
          onCancel={() => setEditing(false)}
        />
      ) : (
        <div className="bg-white rounded-2xl border border-slate-200 p-5 sm:p-6 space-y-5">
          <div className="flex flex-wrap items-start justify-between gap-3 border-b border-slate-100 pb-4">
            <div>
              <h1 className="text-xl font-bold text-slate-900">
                {chart.full_name}
              </h1>
              <p className="text-xs font-mono text-slate-500 mt-0.5">
                MRN: {chart.mrn}
              </p>
            </div>
            <div className="flex flex-wrap gap-2">
              {chart.blood_group && (
                <span className="px-3 py-1 rounded-full bg-rose-50 text-rose-700 border border-rose-200 text-xs font-bold">
                  Blood: {chart.blood_group}
                </span>
              )}
              {chart.patient_id ? (
                <span className="px-3 py-1 rounded-full bg-teal-50 text-[#0f766e] border border-teal-200 text-xs font-semibold">
                  Portal Linked
                </span>
              ) : (
                <span className="px-3 py-1 rounded-full bg-slate-100 text-slate-600 text-xs font-semibold">
                  Walk-In Chart
                </span>
              )}
            </div>
          </div>

          <dl className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4 text-sm">
            <div>
              <dt className="text-xs text-slate-500">Date of Birth</dt>
              <dd className="font-medium text-slate-900 mt-0.5">
                {chart.date_of_birth || "—"}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-slate-500">Sex</dt>
              <dd className="font-medium text-slate-900 mt-0.5 capitalize">
                {chart.sex || "—"}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-slate-500">Phone</dt>
              <dd className="font-medium text-slate-900 mt-0.5">
                {chart.phone || "—"}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-slate-500">Email</dt>
              <dd className="font-medium text-slate-900 mt-0.5">
                {chart.email || "—"}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-slate-500">Chronic Conditions</dt>
              <dd className="font-medium text-slate-900 mt-0.5">
                {chart.chronic_conditions.length > 0
                  ? chart.chronic_conditions.join(", ")
                  : "None recorded"}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-slate-500">Emergency Contact</dt>
              <dd className="font-medium text-slate-900 mt-0.5">
                {chart.emergency_contact?.name
                  ? `${chart.emergency_contact.name}${chart.emergency_contact.relationship ? ` (${chart.emergency_contact.relationship})` : ""} • ${chart.emergency_contact.phone}`
                  : "—"}
              </dd>
            </div>
          </dl>
        </div>
      )}

      {/* Visit / Appointment History at This Hospital */}
      <section className="bg-white rounded-2xl border border-slate-200 p-5 sm:p-6 space-y-3">
        <h2 className="font-semibold text-slate-900 flex items-center gap-2">
          <CalendarDays className="w-4 h-4 text-[#0f4c81]" />
          Appointments at This Hospital
        </h2>
        {appointments.length === 0 ? (
          <p className="text-sm text-slate-500">
            No appointments recorded for this chart yet.
          </p>
        ) : (
          <div className="divide-y divide-slate-100">
            {appointments.map((a) => (
              <div
                key={a.id}
                className="py-3 flex flex-col sm:flex-row sm:items-center justify-between gap-2"
              >
                <div>
                  <p className="text-sm font-semibold text-slate-900">
                    {new Date(a.scheduled_start).toLocaleString()} —{" "}
                    {a.doctor_name}
                  </p>
                  {a.reason_for_visit && (
                    <p className="text-xs text-slate-600">
                      {a.reason_for_visit}
                    </p>
                  )}
                </div>
                <span className="px-2.5 py-0.5 rounded-full bg-slate-100 text-slate-700 text-xs font-semibold capitalize self-start sm:self-center">
                  {a.status.replace("_", " ")}
                </span>
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}

function PatientFormCard({
  hospitalId,
  mode,
  initial,
  onSaved,
  onCancel,
}: {
  hospitalId: string;
  mode: "create" | "edit";
  initial?: HospitalPatientChart;
  onSaved: (chart: HospitalPatientChart) => void;
  onCancel: () => void;
}) {
  const qc = useQueryClient();
  const [fullName, setFullName] = useState(initial?.full_name ?? "");
  const [mrn, setMrn] = useState(initial?.mrn ?? "");
  const [dob, setDob] = useState(initial?.date_of_birth ?? "");
  const [sex, setSex] = useState(initial?.sex ?? "");
  const [bloodGroup, setBloodGroup] = useState(initial?.blood_group ?? "");
  const [phone, setPhone] = useState(initial?.phone ?? "");
  const [email, setEmail] = useState(initial?.email ?? "");
  const [allergiesText, setAllergiesText] = useState(
    (initial?.allergies ?? []).join(", ")
  );
  const [conditionsText, setConditionsText] = useState(
    (initial?.chronic_conditions ?? []).join(", ")
  );
  const [ecName, setEcName] = useState(initial?.emergency_contact?.name ?? "");
  const [ecPhone, setEcPhone] = useState(
    initial?.emergency_contact?.phone ?? ""
  );
  const [ecRel, setEcRel] = useState(
    initial?.emergency_contact?.relationship ?? ""
  );
  const [error, setError] = useState<string | null>(null);

  const mutation = useMutation({
    mutationFn: (payload: UpsertHospitalPatientInput) =>
      mode === "create"
        ? patientApi.create(hospitalId, payload)
        : patientApi.update(hospitalId, initial!.id, payload),
    onSuccess: (res) => {
      qc.invalidateQueries({ queryKey: ["staff", hospitalId, "patients"] });
      qc.invalidateQueries({
        queryKey: ["staff", hospitalId, "patient-chart"],
      });
      qc.invalidateQueries({ queryKey: ["hospital", hospitalId, "overview"] });
      onSaved(res.patient);
    },
    onError: (err) => {
      setError(
        err instanceof ApiError ? err.message : "Unable to save patient chart."
      );
    },
  });

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    mutation.mutate({
      mrn: mode === "create" ? mrn : undefined,
      full_name: fullName,
      date_of_birth: dob,
      sex,
      phone,
      email,
      blood_group: bloodGroup,
      allergies: splitTags(allergiesText),
      chronic_conditions: splitTags(conditionsText),
      emergency_contact: {
        name: ecName,
        phone: ecPhone,
        relationship: ecRel,
      },
    });
  };

  return (
    <form
      onSubmit={handleSubmit}
      className="bg-white rounded-2xl border border-slate-200 p-5 sm:p-6 space-y-4 shadow-xs"
    >
      <h2 className="font-semibold text-slate-900">
        {mode === "create" ? "Register New Patient Chart" : "Edit Patient Chart"}
      </h2>

      {error && (
        <div
          role="alert"
          className="rounded-xl bg-red-50 border border-red-200 px-4 py-3 text-sm text-red-700"
        >
          {error}
        </div>
      )}

      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3.5">
        <div>
          <label className="block text-xs font-semibold text-slate-700 mb-1">
            Full Name *
          </label>
          <input
            type="text"
            required
            value={fullName}
            onChange={(e) => setFullName(e.target.value)}
            placeholder="Chinedu Okeke"
            className="w-full min-h-[44px] px-3 rounded-xl border border-slate-300"
          />
        </div>

        {mode === "create" && (
          <div>
            <label className="block text-xs font-semibold text-slate-700 mb-1">
              MRN (leave blank to auto-generate)
            </label>
            <input
              type="text"
              value={mrn}
              onChange={(e) => setMrn(e.target.value)}
              placeholder="CGH-00002"
              className="w-full min-h-[44px] px-3 rounded-xl border border-slate-300"
            />
          </div>
        )}

        <div>
          <label className="block text-xs font-semibold text-slate-700 mb-1">
            Date of Birth
          </label>
          <input
            type="date"
            value={dob}
            onChange={(e) => setDob(e.target.value)}
            className="w-full min-h-[44px] px-3 rounded-xl border border-slate-300"
          />
        </div>

        <div>
          <label className="block text-xs font-semibold text-slate-700 mb-1">
            Sex
          </label>
          <select
            value={sex}
            onChange={(e) => setSex(e.target.value)}
            className="w-full min-h-[44px] px-3 rounded-xl border border-slate-300 bg-white"
          >
            <option value="">Select</option>
            <option value="female">Female</option>
            <option value="male">Male</option>
            <option value="other">Other</option>
          </select>
        </div>

        <div>
          <label className="block text-xs font-semibold text-slate-700 mb-1">
            Blood Group
          </label>
          <select
            value={bloodGroup}
            onChange={(e) => setBloodGroup(e.target.value)}
            className="w-full min-h-[44px] px-3 rounded-xl border border-slate-300 bg-white"
          >
            {BLOOD_GROUPS.map((bg) => (
              <option key={bg || "none"} value={bg}>
                {bg || "Unknown"}
              </option>
            ))}
          </select>
        </div>

        <div>
          <label className="block text-xs font-semibold text-slate-700 mb-1">
            Phone
          </label>
          <input
            type="tel"
            value={phone}
            onChange={(e) => setPhone(e.target.value)}
            placeholder="+234 800 000 0000"
            className="w-full min-h-[44px] px-3 rounded-xl border border-slate-300"
          />
        </div>

        <div>
          <label className="block text-xs font-semibold text-slate-700 mb-1">
            Email
          </label>
          <input
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder="patient@example.com"
            className="w-full min-h-[44px] px-3 rounded-xl border border-slate-300"
          />
        </div>
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
        <div>
          <label className="block text-xs font-semibold text-slate-700 mb-1">
            Allergies (comma-separated)
          </label>
          <input
            type="text"
            value={allergiesText}
            onChange={(e) => setAllergiesText(e.target.value)}
            placeholder="Penicillin, Peanuts"
            className="w-full min-h-[44px] px-3 rounded-xl border border-slate-300"
          />
        </div>

        <div>
          <label className="block text-xs font-semibold text-slate-700 mb-1">
            Chronic Conditions (comma-separated)
          </label>
          <input
            type="text"
            value={conditionsText}
            onChange={(e) => setConditionsText(e.target.value)}
            placeholder="Hypertension, Asthma"
            className="w-full min-h-[44px] px-3 rounded-xl border border-slate-300"
          />
        </div>
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3.5 pt-1">
        <div>
          <label className="block text-xs font-semibold text-slate-700 mb-1">
            Emergency Contact Name
          </label>
          <input
            type="text"
            value={ecName}
            onChange={(e) => setEcName(e.target.value)}
            className="w-full min-h-[44px] px-3 rounded-xl border border-slate-300"
          />
        </div>
        <div>
          <label className="block text-xs font-semibold text-slate-700 mb-1">
            Emergency Phone
          </label>
          <input
            type="tel"
            value={ecPhone}
            onChange={(e) => setEcPhone(e.target.value)}
            className="w-full min-h-[44px] px-3 rounded-xl border border-slate-300"
          />
        </div>
        <div>
          <label className="block text-xs font-semibold text-slate-700 mb-1">
            Relationship
          </label>
          <input
            type="text"
            value={ecRel}
            onChange={(e) => setEcRel(e.target.value)}
            placeholder="Spouse, Parent, Sibling"
            className="w-full min-h-[44px] px-3 rounded-xl border border-slate-300"
          />
        </div>
      </div>

      <div className="flex flex-wrap gap-2.5 pt-2">
        <button
          type="submit"
          disabled={mutation.isPending}
          className="min-h-[44px] px-5 rounded-xl bg-[#0f4c81] text-white text-sm font-semibold hover:bg-[#0b3962] disabled:opacity-50"
        >
          {mutation.isPending
            ? "Saving..."
            : mode === "create"
              ? "Save Patient Chart"
              : "Save Changes"}
        </button>
        <button
          type="button"
          onClick={onCancel}
          className="min-h-[44px] px-4 rounded-xl border border-slate-300 text-sm font-semibold text-slate-700 hover:bg-slate-50"
        >
          Cancel
        </button>
      </div>
    </form>
  );
}
