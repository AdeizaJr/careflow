import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Building2,
  Download,
  Plus,
  RefreshCw,
  ScrollText,
  ShieldCheck,
  UserPlus,
  Users,
} from "lucide-react";
import {
  ApiError,
  hospitalAdminApi,
  type Membership,
} from "../api/client";
import { useAuth } from "../features/auth/AuthContext";
import { useToast } from "../components/Toast";

const STAFF_ROLES: { value: Membership["role"]; label: string }[] = [
  { value: "doctor", label: "Doctor" },
  { value: "nurse", label: "Nurse / Triage" },
  { value: "receptionist", label: "Receptionist" },
  { value: "lab_tech", label: "Lab Technician" },
  { value: "pharmacist", label: "Pharmacist" },
  { value: "hospital_admin", label: "Hospital Admin" },
];

type AdminTab = "staff" | "departments" | "audit";

export function HospitalAdminPage() {
  const { user, activeHospitalId } = useAuth();
  const [tab, setTab] = useState<AdminTab>("staff");

  const isHospitalAdmin = Boolean(
    user &&
      activeHospitalId &&
      user.memberships.some(
        (m) =>
          m.hospital_id === activeHospitalId && m.role === "hospital_admin"
      )
  );

  if (!activeHospitalId || !isHospitalAdmin) {
    return (
      <div className="bg-white rounded-2xl border border-slate-200 p-6 text-sm text-slate-600">
        Hospital Admin permission is required to access Staff, Departments, and
        Audit Logs.
      </div>
    );
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <h1 className="text-xl sm:text-2xl font-bold text-slate-900">
            Hospital Administration
          </h1>
          <p className="text-sm text-slate-600">
            Manage staff accounts &amp; RBAC roles, hospital departments, and
            security audit logs.
          </p>
        </div>

        <div className="grid grid-cols-3 p-1 rounded-xl bg-slate-200/70 text-xs sm:text-sm font-semibold">
          {(
            [
              ["staff", "Staff"],
              ["departments", "Departments"],
              ["audit", "Audit Logs"],
            ] as const
          ).map(([id, label]) => (
            <button
              key={id}
              type="button"
              onClick={() => setTab(id)}
              className={`min-h-[40px] px-3 rounded-lg transition ${
                tab === id
                  ? "bg-white text-[#0f4c81] shadow-xs"
                  : "text-slate-600 hover:text-slate-900"
              }`}
            >
              {label}
            </button>
          ))}
        </div>
      </div>

      {tab === "staff" && <StaffAdminTab hospitalId={activeHospitalId} />}
      {tab === "departments" && (
        <DepartmentsAdminTab hospitalId={activeHospitalId} />
      )}
      {tab === "audit" && <AuditLogsTab hospitalId={activeHospitalId} />}
    </div>
  );
}

function StaffAdminTab({ hospitalId }: { hospitalId: string }) {
  const qc = useQueryClient();
  const { showToast } = useToast();
  const [fullName, setFullName] = useState("");
  const [email, setEmail] = useState("");
  const [phone, setPhone] = useState("");
  const [password, setPassword] = useState("");
  const [role, setRole] = useState<Membership["role"]>("doctor");
  const [departmentId, setDepartmentId] = useState("");
  const [licenseNumber, setLicenseNumber] = useState("");
  const [feedback, setFeedback] = useState<{
    type: "ok" | "err";
    text: string;
  } | null>(null);

  const [lastInviteUrl, setLastInviteUrl] = useState<string>("");

  const staffQuery = useQuery({
    queryKey: ["admin", hospitalId, "staff"],
    queryFn: () => hospitalAdminApi.listStaff(hospitalId),
  });

  const invitesQuery = useQuery({
    queryKey: ["admin", hospitalId, "staff-invites"],
    queryFn: () => hospitalAdminApi.listStaffInvites(hospitalId),
  });

  const deptQuery = useQuery({
    queryKey: ["admin", hospitalId, "departments"],
    queryFn: () => hospitalAdminApi.listDepartments(hospitalId),
  });

  const addMutation = useMutation({
    mutationFn: () =>
      hospitalAdminApi.addStaff(hospitalId, {
        full_name: fullName,
        email,
        phone: phone || undefined,
        password: password || undefined,
        role,
        department_id: departmentId || undefined,
        license_number: licenseNumber || undefined,
      }),
    onSuccess: (res) => {
      setFeedback({
        type: "ok",
        text: res.created_new_user
          ? "New staff account created and role assigned."
          : "Role assigned to existing user account.",
      });
      setFullName("");
      setEmail("");
      setPhone("");
      setPassword("");
      setLicenseNumber("");
      qc.invalidateQueries({ queryKey: ["admin", hospitalId, "staff"] });
      qc.invalidateQueries({
        queryKey: ["hospital", hospitalId, "booking-options"],
      });
    },
    onError: (err) => {
      setFeedback({
        type: "err",
        text:
          err instanceof ApiError ? err.message : "Could not assign staff.",
      });
    },
  });

  const toggleMutation = useMutation({
    mutationFn: ({ id, isActive }: { id: string; isActive: boolean }) =>
      hospitalAdminApi.updateStaff(hospitalId, id, { is_active: isActive }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["admin", hospitalId, "staff"] });
      qc.invalidateQueries({
        queryKey: ["hospital", hospitalId, "booking-options"],
      });
    },
    onError: (err) => {
      setFeedback({
        type: "err",
        text:
          err instanceof ApiError ? err.message : "Could not update status.",
      });
    },
  });

  const inviteMutation = useMutation({
    mutationFn: () =>
      hospitalAdminApi.createStaffInvite(hospitalId, {
        full_name: fullName,
        email,
        role,
        department_id: departmentId || undefined,
        license_number: licenseNumber || undefined,
      }),
    onSuccess: (res) => {
      setLastInviteUrl(res.invite_url);
      setFeedback({
        type: "ok",
        text: "Invite link generated! Share it with the staff member to onboard.",
      });
      setFullName("");
      setEmail("");
      setLicenseNumber("");
      qc.invalidateQueries({ queryKey: ["admin", hospitalId, "staff-invites"] });
    },
    onError: (err) => {
      setFeedback({
        type: "err",
        text:
          err instanceof ApiError ? err.message : "Could not generate invite.",
      });
    },
  });

  const revokeInviteMutation = useMutation({
    mutationFn: (inviteId: string) =>
      hospitalAdminApi.revokeStaffInvite(hospitalId, inviteId),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["admin", hospitalId, "staff-invites"] });
    },
  });

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    setFeedback(null);
    addMutation.mutate();
  };

  const staff = staffQuery.data?.staff ?? [];
  const activeDepartments = (deptQuery.data?.departments ?? []).filter(
    (d) => d.is_active
  );

  return (
    <div className="space-y-5">
      <form
        onSubmit={handleSubmit}
        className="bg-white rounded-2xl border border-slate-200 p-5 sm:p-6 space-y-4"
      >
        <h2 className="font-semibold text-slate-900 flex items-center gap-2">
          <UserPlus className="w-4 h-4 text-[#0f4c81]" />
          Add or Assign Staff Member
        </h2>

        {feedback && (
          <div
            role="alert"
            className={`rounded-xl px-4 py-3 text-sm border ${
              feedback.type === "ok"
                ? "bg-emerald-50 border-emerald-200 text-emerald-800"
                : "bg-red-50 border-red-200 text-red-700"
            }`}
          >
            {feedback.text}
          </div>
        )}

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3.5">
          <input
            type="text"
            value={fullName}
            onChange={(e) => setFullName(e.target.value)}
            placeholder="Full Name (required for new account)"
            className="min-h-[44px] px-3.5 rounded-xl border border-slate-300"
          />
          <input
            type="email"
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder="Staff Email *"
            className="min-h-[44px] px-3.5 rounded-xl border border-slate-300"
          />
          <input
            type="tel"
            value={phone}
            onChange={(e) => setPhone(e.target.value)}
            placeholder="Phone (optional)"
            className="min-h-[44px] px-3.5 rounded-xl border border-slate-300"
          />
          <select
            value={role}
            onChange={(e) => setRole(e.target.value as Membership["role"])}
            className="min-h-[44px] px-3 rounded-xl border border-slate-300 bg-white"
          >
            {STAFF_ROLES.map((r) => (
              <option key={r.value} value={r.value}>
                {r.label}
              </option>
            ))}
          </select>
          <select
            value={departmentId}
            onChange={(e) => setDepartmentId(e.target.value)}
            className="min-h-[44px] px-3 rounded-xl border border-slate-300 bg-white"
          >
            <option value="">No specific department</option>
            {activeDepartments.map((d) => (
              <option key={d.id} value={d.id}>
                {d.name}
              </option>
            ))}
          </select>
          <input
            type="text"
            value={licenseNumber}
            onChange={(e) => setLicenseNumber(e.target.value)}
            placeholder="License # (e.g. MDCN-12345)"
            className="min-h-[44px] px-3.5 rounded-xl border border-slate-300"
          />
        </div>

        <div className="flex flex-col sm:flex-row gap-3">
          <input
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            placeholder="Initial password (min 8 chars — for new user accounts)"
            className="flex-1 min-h-[44px] px-3.5 rounded-xl border border-slate-300"
          />
          <button
            type="submit"
            disabled={addMutation.isPending}
            className="min-h-[44px] px-5 rounded-xl bg-[#0f4c81] text-white text-sm font-semibold hover:bg-[#0b3962] disabled:opacity-50"
          >
            {addMutation.isPending ? "Saving..." : "Assign Staff"}
          </button>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
          <button
            type="button"
            disabled={!fullName.trim() || !email.trim() || inviteMutation.isPending}
            onClick={() => {
              setFeedback(null);
              inviteMutation.mutate();
            }}
            className="px-4 py-2 rounded-xl border border-[#0f4c81] text-[#0f4c81] text-xs font-semibold hover:bg-sky-50 disabled:opacity-50"
          >
            {inviteMutation.isPending
              ? "Generating Invite Link..."
              : "Or Generate Self-Onboarding Invite Link"}
          </button>
          {lastInviteUrl && (
            <div className="flex items-center gap-2 bg-sky-50 border border-sky-200 rounded-lg px-3 py-1.5 text-xs">
              <span className="font-mono text-slate-700 truncate max-w-[260px]">
                {lastInviteUrl}
              </span>
              <button
                type="button"
                onClick={() => {
                  navigator.clipboard?.writeText(lastInviteUrl);
                  showToast("Invite link copied to clipboard");
                }}
                className="font-semibold text-[#0f4c81] hover:underline shrink-0"
              >
                Copy
              </button>
            </div>
          )}
        </div>
      </form>

      {(invitesQuery.data?.invites ?? []).length > 0 && (
        <div className="bg-white rounded-2xl border border-slate-200 p-4 space-y-2">
          <h3 className="text-xs font-semibold text-slate-500 uppercase tracking-wide">
            Staff Invitations
          </h3>
          <div className="divide-y divide-slate-100">
            {(invitesQuery.data?.invites ?? []).map((inv) => (
              <div
                key={inv.id}
                className="py-2 flex items-center justify-between gap-2 text-xs"
              >
                <div>
                  <span className="font-semibold text-slate-900">
                    {inv.full_name}
                  </span>{" "}
                  <span className="text-slate-500">({inv.email})</span> •{" "}
                  <span className="capitalize font-medium text-[#0f4c81]">
                    {inv.role.replace("_", " ")}
                  </span>
                </div>
                <div className="flex items-center gap-2">
                  {inv.accepted_at ? (
                    <span className="px-2 py-0.5 rounded-full bg-emerald-50 text-emerald-700 font-medium">
                      Accepted
                    </span>
                  ) : (
                    <>
                      <span className="px-2 py-0.5 rounded-full bg-amber-50 text-amber-700 font-medium">
                        Pending
                      </span>
                      <button
                        type="button"
                        onClick={() => revokeInviteMutation.mutate(inv.id)}
                        className="text-red-600 hover:underline font-medium"
                      >
                        Revoke
                      </button>
                    </>
                  )}
                </div>
              </div>
            ))}
          </div>
        </div>
      )}

      <div className="bg-white rounded-2xl border border-slate-200 divide-y divide-slate-100">
        <div className="p-4 flex items-center gap-2 text-sm font-semibold text-slate-900">
          <Users className="w-4 h-4 text-[#0f766e]" />
          Staff Roster ({staff.length})
        </div>
        {staff.map((m) => (
          <div
            key={m.membership_id}
            className="p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3"
          >
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <p className="font-semibold text-sm text-slate-900">
                  {m.full_name}
                </p>
                <span className="px-2.5 py-0.5 rounded-full bg-sky-50 text-[#0f4c81] text-xs font-semibold capitalize">
                  {m.role.replace("_", " ")}
                </span>
                {!m.is_active && (
                  <span className="px-2 py-0.5 rounded-full bg-slate-100 text-slate-500 text-xs font-semibold">
                    Inactive
                  </span>
                )}
              </div>
              <p className="text-xs text-slate-500 mt-0.5">
                {m.email}
                {m.department_name ? ` • ${m.department_name}` : ""}
                {m.license_number ? ` • ${m.license_number}` : ""}
              </p>
            </div>

            <button
              type="button"
              disabled={toggleMutation.isPending}
              onClick={() =>
                toggleMutation.mutate({
                  id: m.membership_id,
                  isActive: !m.is_active,
                })
              }
              className={`min-h-[40px] px-3.5 rounded-xl text-xs font-semibold border self-start sm:self-center ${
                m.is_active
                  ? "border-red-200 text-red-700 hover:bg-red-50"
                  : "border-emerald-200 text-emerald-700 hover:bg-emerald-50"
              }`}
            >
              {m.is_active ? "Deactivate" : "Reactivate"}
            </button>
          </div>
        ))}
      </div>
    </div>
  );
}

function DepartmentsAdminTab({ hospitalId }: { hospitalId: string }) {
  const qc = useQueryClient();
  const [name, setName] = useState("");
  const [error, setError] = useState<string | null>(null);

  const deptQuery = useQuery({
    queryKey: ["admin", hospitalId, "departments"],
    queryFn: () => hospitalAdminApi.listDepartments(hospitalId),
  });

  const createMutation = useMutation({
    mutationFn: () => hospitalAdminApi.createDepartment(hospitalId, name),
    onSuccess: () => {
      setName("");
      setError(null);
      qc.invalidateQueries({ queryKey: ["admin", hospitalId, "departments"] });
      qc.invalidateQueries({ queryKey: ["hospital", hospitalId, "overview"] });
      qc.invalidateQueries({
        queryKey: ["hospital", hospitalId, "booking-options"],
      });
    },
    onError: (err) => {
      setError(
        err instanceof ApiError ? err.message : "Unable to add department."
      );
    },
  });

  const toggleMutation = useMutation({
    mutationFn: ({ id, isActive }: { id: string; isActive: boolean }) =>
      hospitalAdminApi.updateDepartment(hospitalId, id, {
        is_active: isActive,
      }),
    onSuccess: () => {
      setError(null);
      qc.invalidateQueries({ queryKey: ["admin", hospitalId, "departments"] });
      qc.invalidateQueries({ queryKey: ["hospital", hospitalId, "overview"] });
      qc.invalidateQueries({
        queryKey: ["hospital", hospitalId, "booking-options"],
      });
    },
    onError: (err) => {
      setError(
        err instanceof ApiError
          ? err.message
          : "Unable to update department."
      );
    },
  });

  const departments = deptQuery.data?.departments ?? [];

  return (
    <div className="space-y-5">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          createMutation.mutate();
        }}
        className="bg-white rounded-2xl border border-slate-200 p-5 space-y-3"
      >
        <h2 className="font-semibold text-slate-900 flex items-center gap-2">
          <Plus className="w-4 h-4 text-[#0f766e]" />
          Create Department
        </h2>
        {error && (
          <div className="rounded-xl bg-red-50 border border-red-200 px-4 py-2.5 text-sm text-red-700">
            {error}
          </div>
        )}
        <div className="flex flex-col sm:flex-row gap-3">
          <input
            type="text"
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="e.g. Cardiology, Obstetrics, Radiology"
            className="flex-1 min-h-[44px] px-3.5 rounded-xl border border-slate-300"
          />
          <button
            type="submit"
            disabled={createMutation.isPending}
            className="min-h-[44px] px-5 rounded-xl bg-[#0f4c81] text-white text-sm font-semibold hover:bg-[#0b3962] disabled:opacity-50"
          >
            {createMutation.isPending ? "Adding..." : "Add Department"}
          </button>
        </div>
      </form>

      <div className="bg-white rounded-2xl border border-slate-200 divide-y divide-slate-100">
        {departments.map((d) => (
          <div
            key={d.id}
            className="p-4 flex items-center justify-between gap-3"
          >
            <div className="flex items-center gap-2.5">
              <Building2 className="w-4 h-4 text-[#0f4c81]" />
              <span className="font-medium text-sm text-slate-900">
                {d.name}
              </span>
              {!d.is_active && (
                <span className="px-2 py-0.5 rounded-full bg-slate-100 text-slate-500 text-xs">
                  Inactive
                </span>
              )}
            </div>
            <button
              type="button"
              onClick={() =>
                toggleMutation.mutate({ id: d.id, isActive: !d.is_active })
              }
              className="min-h-[38px] px-3 rounded-xl border border-slate-200 text-xs font-semibold text-slate-700 hover:bg-slate-50"
            >
              {d.is_active ? "Disable" : "Enable"}
            </button>
          </div>
        ))}
      </div>
    </div>
  );
}

function AuditLogsTab({ hospitalId }: { hospitalId: string }) {
  const [resourceType, setResourceType] = useState("");
  const [search, setSearch] = useState("");

  const logsQuery = useQuery({
    queryKey: ["admin", hospitalId, "audit-logs", resourceType, search],
    queryFn: () =>
      hospitalAdminApi.listAuditLogs(hospitalId, {
        resource_type: resourceType || undefined,
        q: search.trim() || undefined,
      }),
  });

  const logs = logsQuery.data?.audit_logs ?? [];

  const handleExportCSV = () => {
    const header = [
      "timestamp",
      "action",
      "actor_name",
      "actor_role",
      "resource_type",
      "resource_id",
      "ip_address",
    ];
    const escapeCell = (v: string) => `"${(v ?? "").replace(/"/g, '""')}"`;
    const rows = logs.map((l) =>
      [
        l.created_at,
        l.action,
        l.actor_name,
        l.actor_role,
        l.resource_type,
        l.resource_id,
        l.ip_address,
      ]
        .map(escapeCell)
        .join(",")
    );
    const blob = new Blob([[header.join(","), ...rows].join("\n")], {
      type: "text/csv;charset=utf-8",
    });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `hospital-audit-logs-${new Date().toISOString().slice(0, 10)}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  };

  return (
    <div className="bg-white rounded-2xl border border-slate-200 overflow-hidden">
      <div className="p-4 border-b border-slate-100 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2 font-semibold text-sm text-slate-900">
            <ScrollText className="w-4 h-4 text-[#0f4c81]" />
            Immutable Hospital Audit Trail ({logs.length})
          </div>
          <div className="flex items-center gap-2">
            <span className="inline-flex items-center gap-1 text-xs text-[#0f766e] font-medium">
              <ShieldCheck className="w-3.5 h-3.5" /> Append-Only
            </span>
            <button
              type="button"
              onClick={() => logsQuery.refetch()}
              className="min-h-[36px] px-2.5 rounded-lg border border-slate-200 text-xs font-semibold text-slate-700 hover:bg-slate-50 inline-flex items-center gap-1"
            >
              <RefreshCw className="w-3.5 h-3.5" />
              Refresh
            </button>
            <button
              type="button"
              disabled={logs.length === 0}
              onClick={handleExportCSV}
              className="min-h-[36px] px-2.5 rounded-lg border border-slate-200 text-xs font-semibold text-[#0f4c81] hover:bg-sky-50 inline-flex items-center gap-1 disabled:opacity-40"
            >
              <Download className="w-3.5 h-3.5" />
              CSV
            </button>
          </div>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
          <input
            type="search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Search actor, action, or resource ID..."
            className="sm:col-span-2 min-h-[40px] px-3 rounded-xl border border-slate-300 text-xs sm:text-sm"
          />
          <select
            value={resourceType}
            onChange={(e) => setResourceType(e.target.value)}
            className="min-h-[40px] px-3 rounded-xl border border-slate-300 bg-white text-xs sm:text-sm"
          >
            <option value="">All Resource Types</option>
            <option value="hospital_patient">Patient Charts</option>
            <option value="appointment">Appointments</option>
            <option value="encounter">Encounters</option>
            <option value="prescription">Prescriptions</option>
            <option value="lab_order">Lab Orders</option>
            <option value="lab_result">Lab Results</option>
            <option value="pharmacy_order">Pharmacy Orders</option>
            <option value="pharmacy_order_item">Pharmacy Items</option>
            <option value="hospital_membership">Staff Roles</option>
            <option value="department">Departments</option>
          </select>
        </div>
      </div>

      {logsQuery.isLoading ? (
        <p className="p-5 text-sm text-slate-500">Loading audit trail...</p>
      ) : logsQuery.isError ? (
        <p className="p-5 text-sm text-red-700">
          {logsQuery.error instanceof ApiError
            ? logsQuery.error.message
            : "Unable to load audit trail."}
        </p>
      ) : logs.length === 0 ? (
        <p className="p-5 text-sm text-slate-500">
          No audit events match the current filter.
        </p>
      ) : (
        <div className="divide-y divide-slate-100">
          {logs.map((l) => (
            <div
              key={l.id}
              className="p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-1.5 text-xs"
            >
              <div className="min-w-0">
                <span className="font-mono font-semibold text-[#0f4c81]">
                  {l.action}
                </span>{" "}
                <span className="text-slate-600">
                  by <strong>{l.actor_name}</strong> ({l.actor_role || "user"})
                </span>
                <p className="text-slate-400 mt-0.5 truncate">
                  {l.resource_type}: {l.resource_id}
                  {l.ip_address ? ` • IP ${l.ip_address}` : ""}
                </p>
              </div>
              <span className="text-slate-500 shrink-0">
                {new Date(l.created_at).toLocaleString()}
              </span>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
