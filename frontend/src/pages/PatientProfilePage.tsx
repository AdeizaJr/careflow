import { useEffect, useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Building2, CheckCircle2, Link2, ShieldCheck, UserRound } from "lucide-react";
import { ApiError, hospitalApi, patientApi } from "../api/client";
import { useAuth } from "../features/auth/AuthContext";
import { useToast } from "../components/Toast";

const BLOOD_GROUPS = ["", "A+", "A-", "B+", "B-", "AB+", "AB-", "O+", "O-"];

export function PatientProfilePage() {
  const { user } = useAuth();
  const { showToast } = useToast();
  const qc = useQueryClient();
  const [fullName, setFullName] = useState("");
  const [phone, setPhone] = useState("");
  const [dob, setDob] = useState("");
  const [sex, setSex] = useState("");
  const [bloodGroup, setBloodGroup] = useState("");
  const [ecName, setEcName] = useState("");
  const [ecPhone, setEcPhone] = useState("");
  const [statusMsg, setStatusMsg] = useState<{
    type: "ok" | "err";
    text: string;
  } | null>(null);

  const profileQuery = useQuery({
    queryKey: ["patient", "profile"],
    queryFn: patientApi.getMyProfile,
    enabled: Boolean(user?.patient_id),
  });

  const hospitalsQuery = useQuery({
    queryKey: ["hospitals", "public"],
    queryFn: hospitalApi.listPublic,
    enabled: Boolean(user?.patient_id),
  });

  const [claimHospitalId, setClaimHospitalId] = useState("");
  const [claimMrn, setClaimMrn] = useState("");
  const [claimVerify, setClaimVerify] = useState("");
  const [claimError, setClaimError] = useState("");

  const claimMutation = useMutation({
    mutationFn: patientApi.claimChart,
    onSuccess: (res) => {
      setClaimMrn("");
      setClaimVerify("");
      setClaimError("");
      showToast(`Linked chart for ${res.full_name}`);
      qc.invalidateQueries({ queryKey: ["patient", "profile"] });
      qc.invalidateQueries({ queryKey: ["patient", "records"] });
      qc.invalidateQueries({ queryKey: ["patient", "invoices"] });
    },
    onError: (err) => {
      setClaimError(
        err instanceof ApiError
          ? err.message
          : "Unable to link hospital chart."
      );
    },
  });

  useEffect(() => {
    const p = profileQuery.data?.profile;
    if (!p) return;
    setFullName(p.full_name);
    setPhone(p.phone || "");
    setDob(p.date_of_birth || "");
    setSex(p.sex || "");
    setBloodGroup(p.blood_group || "");
    setEcName(p.emergency_contact_name || "");
    setEcPhone(p.emergency_contact_phone || "");
  }, [profileQuery.data]);

  const saveMutation = useMutation({
    mutationFn: patientApi.updateMyProfile,
    onSuccess: () => {
      setStatusMsg({ type: "ok", text: "Profile updated successfully." });
      qc.invalidateQueries({ queryKey: ["patient", "profile"] });
      qc.invalidateQueries({ queryKey: ["auth", "me"] });
    },
    onError: (err) => {
      setStatusMsg({
        type: "err",
        text:
          err instanceof ApiError ? err.message : "Could not save profile.",
      });
    },
  });

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    setStatusMsg(null);
    saveMutation.mutate({
      full_name: fullName,
      phone,
      date_of_birth: dob,
      sex,
      blood_group: bloodGroup,
      emergency_contact_name: ecName,
      emergency_contact_phone: ecPhone,
    });
  };

  if (!user?.patient_id) {
    return (
      <div className="bg-white rounded-2xl border border-slate-200 p-6 text-sm text-slate-600">
        This account is configured for Hospital Staff access only and does not
        have a personal Patient Portal profile.
      </div>
    );
  }

  if (profileQuery.isLoading) {
    return <p className="text-sm text-slate-500">Loading your profile...</p>;
  }

  if (profileQuery.isError) {
    return (
      <div
        role="alert"
        className="rounded-2xl bg-red-50 border border-red-200 p-4 text-sm text-red-700"
      >
        {profileQuery.error instanceof ApiError
          ? profileQuery.error.message
          : "Unable to load your profile."}
      </div>
    );
  }

  const profile = profileQuery.data?.profile;
  const linkedCharts = profileQuery.data?.linked_charts ?? [];

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl sm:text-2xl font-bold text-slate-900">
          My Profile
        </h1>
        <p className="text-sm text-slate-600">
          Manage your global patient profile and see every hospital where you
          have a linked medical chart.
        </p>
      </div>

      <form
        onSubmit={handleSubmit}
        className="bg-white rounded-2xl border border-slate-200 p-5 sm:p-6 space-y-4"
      >
        <h2 className="font-semibold text-slate-900 flex items-center gap-2">
          <UserRound className="w-4 h-4 text-[#0f4c81]" />
          Personal Details
        </h2>

        {statusMsg && (
          <div
            role="alert"
            className={`rounded-xl px-4 py-3 text-sm border flex items-center gap-2 ${
              statusMsg.type === "ok"
                ? "bg-emerald-50 border-emerald-200 text-emerald-800"
                : "bg-red-50 border-red-200 text-red-700"
            }`}
          >
            {statusMsg.type === "ok" && (
              <CheckCircle2 className="w-4 h-4 shrink-0" />
            )}
            {statusMsg.text}
          </div>
        )}

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <label className="block text-xs font-semibold text-slate-700 mb-1">
              Full Name
            </label>
            <input
              type="text"
              required
              value={fullName}
              onChange={(e) => setFullName(e.target.value)}
              className="w-full min-h-[44px] px-3.5 rounded-xl border border-slate-300"
            />
          </div>

          <div>
            <label className="block text-xs font-semibold text-slate-700 mb-1">
              Email (login identifier)
            </label>
            <input
              type="email"
              disabled
              value={profile?.email ?? ""}
              className="w-full min-h-[44px] px-3.5 rounded-xl border border-slate-200 bg-slate-50 text-slate-500"
            />
          </div>

          <div>
            <label className="block text-xs font-semibold text-slate-700 mb-1">
              Phone Number
            </label>
            <input
              type="tel"
              value={phone}
              onChange={(e) => setPhone(e.target.value)}
              className="w-full min-h-[44px] px-3.5 rounded-xl border border-slate-300"
            />
          </div>

          <div>
            <label className="block text-xs font-semibold text-slate-700 mb-1">
              Date of Birth
            </label>
            <input
              type="date"
              value={dob}
              onChange={(e) => setDob(e.target.value)}
              className="w-full min-h-[44px] px-3.5 rounded-xl border border-slate-300"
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
              <option value="">Prefer not to say</option>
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
              Emergency Contact Name
            </label>
            <input
              type="text"
              value={ecName}
              onChange={(e) => setEcName(e.target.value)}
              className="w-full min-h-[44px] px-3.5 rounded-xl border border-slate-300"
            />
          </div>

          <div>
            <label className="block text-xs font-semibold text-slate-700 mb-1">
              Emergency Contact Phone
            </label>
            <input
              type="tel"
              value={ecPhone}
              onChange={(e) => setEcPhone(e.target.value)}
              className="w-full min-h-[44px] px-3.5 rounded-xl border border-slate-300"
            />
          </div>
        </div>

        <button
          type="submit"
          disabled={saveMutation.isPending}
          className="w-full sm:w-auto min-h-[46px] px-6 rounded-xl bg-[#0f4c81] text-white text-sm font-semibold hover:bg-[#0b3962] disabled:opacity-50"
        >
          {saveMutation.isPending ? "Saving..." : "Save Profile"}
        </button>
      </form>

      {/* Linked Hospital Charts */}
      <section className="bg-white rounded-2xl border border-slate-200 p-5 sm:p-6 space-y-4">
        <div className="flex items-center justify-between gap-2">
          <h2 className="font-semibold text-slate-900 flex items-center gap-2">
            <Building2 className="w-4 h-4 text-[#0f766e]" />
            My Linked Hospital Charts
          </h2>
          <span className="text-xs text-slate-500">
            {linkedCharts.length} hospital{linkedCharts.length === 1 ? "" : "s"}
          </span>
        </div>

        {linkedCharts.length === 0 ? (
          <p className="text-sm text-slate-500">
            No hospital charts linked yet. A hospital-scoped chart is
            automatically created the first time you book an appointment at a
            clinic.
          </p>
        ) : (
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            {linkedCharts.map((c) => (
              <div
                key={c.chart_id}
                className="rounded-xl border border-slate-200 p-4 space-y-1.5"
              >
                <p className="font-semibold text-slate-900">
                  {c.hospital_name}
                </p>
                <p className="text-xs font-mono text-slate-500">
                  Hospital MRN: {c.mrn}
                </p>
                {c.allergies.length > 0 && (
                  <p className="text-xs text-red-700 font-medium">
                    Allergies on file: {c.allergies.join(", ")}
                  </p>
                )}
              </div>
            ))}
          </div>
        )}

        <div className="pt-4 border-t border-slate-100 space-y-3">
          <div>
            <h3 className="text-sm font-semibold text-slate-900 flex items-center gap-1.5">
              <Link2 className="w-4 h-4 text-[#0b3b66]" />
              Link an Existing Walk-In Clinic Chart
            </h3>
            <p className="text-xs text-slate-500 mt-0.5">
              Registered in person at a clinic? Enter your Hospital, MRN, and
              Date of Birth (YYYY-MM-DD) or Phone/Email to view your visits and
              results here.
            </p>
          </div>
          {claimError && (
            <div className="rounded-lg bg-red-50 border border-red-200 px-3 py-2 text-xs text-red-700">
              {claimError}
            </div>
          )}
          <div className="grid sm:grid-cols-4 gap-2.5">
            <select
              value={claimHospitalId}
              onChange={(e) => setClaimHospitalId(e.target.value)}
              className="rounded-xl border border-slate-300 px-3 py-2 text-sm bg-white"
            >
              <option value="">Select hospital...</option>
              {(hospitalsQuery.data?.hospitals ?? []).map((h) => (
                <option key={h.id} value={h.id}>
                  {h.name}
                </option>
              ))}
            </select>
            <input
              type="text"
              placeholder="Hospital MRN (e.g. CGH-00001)"
              value={claimMrn}
              onChange={(e) => setClaimMrn(e.target.value)}
              className="rounded-xl border border-slate-300 px-3 py-2 text-sm"
            />
            <input
              type="text"
              placeholder="DOB (YYYY-MM-DD) or Phone"
              value={claimVerify}
              onChange={(e) => setClaimVerify(e.target.value)}
              className="rounded-xl border border-slate-300 px-3 py-2 text-sm"
            />
            <button
              type="button"
              disabled={
                !claimHospitalId ||
                !claimMrn.trim() ||
                !claimVerify.trim() ||
                claimMutation.isPending
              }
              onClick={() =>
                claimMutation.mutate({
                  hospital_id: claimHospitalId,
                  mrn: claimMrn,
                  verification: claimVerify,
                })
              }
              className="rounded-xl bg-[#0d7a6f] text-white text-sm font-semibold px-4 py-2 hover:bg-[#0a635a] disabled:opacity-50"
            >
              {claimMutation.isPending ? "Linking..." : "Link Chart"}
            </button>
          </div>
        </div>

        <div className="flex items-center gap-2 text-xs text-slate-500 pt-1">
          <ShieldCheck className="w-4 h-4 text-[#0f766e] shrink-0" />
          <span>
            Each hospital can only access its own chart and encounters — never
            your records from another facility.
          </span>
        </div>
      </section>
    </div>
  );
}
