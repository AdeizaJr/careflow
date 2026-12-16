import { useEffect, useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowLeft,
  CheckCircle2,
  FlaskConical,
  Plus,
  Send,
  Trash2,
} from "lucide-react";
import {
  ApiError,
  labApi,
  type LabOrderStatus,
  type LabResultFlag,
} from "../api/client";
import { useAuth } from "../features/auth/AuthContext";

const STATUS_LABELS: Record<LabOrderStatus, string> = {
  ordered: "Ordered",
  sample_collected: "Sample Collected",
  in_progress: "In Progress",
  completed: "Completed",
  cancelled: "Cancelled",
};

const STATUS_STYLES: Record<LabOrderStatus, string> = {
  ordered: "bg-amber-50 text-amber-800 border-amber-200",
  sample_collected: "bg-sky-50 text-[#0f4c81] border-sky-200",
  in_progress: "bg-indigo-50 text-indigo-800 border-indigo-200",
  completed: "bg-emerald-50 text-emerald-800 border-emerald-200",
  cancelled: "bg-slate-100 text-slate-600 border-slate-200",
};

const FLAG_STYLES: Record<LabResultFlag, string> = {
  normal: "bg-emerald-50 text-emerald-800 border-emerald-200",
  abnormal: "bg-amber-50 text-amber-800 border-amber-200",
  critical: "bg-red-50 text-red-800 border-red-200",
};

export function LabOrdersPage() {
  const { user, activeHospitalId } = useAuth();
  const [statusFilter, setStatusFilter] = useState<string>("");
  const [urgentOnly, setUrgentOnly] = useState(false);
  const [selectedOrderId, setSelectedOrderId] = useState<string | null>(null);

  useEffect(() => {
    setSelectedOrderId(null);
  }, [activeHospitalId]);

  const roles =
    user?.memberships
      .filter((m) => m.hospital_id === activeHospitalId)
      .map((m) => m.role) ?? [];
  const isLabTech = roles.includes("lab_tech");
  const isDoctor = roles.includes("doctor");
  const canView = isLabTech || isDoctor || roles.includes("nurse");

  const ordersQuery = useQuery({
    queryKey: [
      "staff",
      activeHospitalId,
      "lab-orders",
      statusFilter,
      urgentOnly ? "urgent" : "",
    ],
    queryFn: () =>
      labApi.list(activeHospitalId!, {
        status: statusFilter || undefined,
        priority: urgentOnly ? "urgent" : undefined,
      }),
    enabled: Boolean(activeHospitalId && canView),
  });

  if (!activeHospitalId || !canView) {
    return (
      <div className="bg-white rounded-2xl border border-slate-200 p-6 text-sm text-slate-600">
        Lab Technician, Doctor, or Nurse role is required to view Lab Orders
        &amp; Results.
      </div>
    );
  }

  if (selectedOrderId) {
    return (
      <LabOrderWorkspace
        hospitalId={activeHospitalId}
        orderId={selectedOrderId}
        isLabTech={isLabTech}
        isDoctor={isDoctor}
        onBack={() => setSelectedOrderId(null)}
      />
    );
  }

  const orders = ordersQuery.data?.lab_orders ?? [];
  const activeCount = orders.filter(
    (o) =>
      o.status === "ordered" ||
      o.status === "sample_collected" ||
      o.status === "in_progress"
  ).length;

  return (
    <div className="space-y-5">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <h1 className="text-xl sm:text-2xl font-bold text-slate-900">
            Lab Orders &amp; Results
          </h1>
          <p className="text-sm text-slate-600">
            Process incoming lab orders (urgent first), enter structured
            parameters, and release verified results to doctors and patients.
          </p>
        </div>

        <button
          type="button"
          onClick={() => setUrgentOnly((v) => !v)}
          className={`min-h-[42px] px-4 rounded-xl text-xs sm:text-sm font-semibold border transition inline-flex items-center justify-center gap-1.5 ${
            urgentOnly
              ? "bg-red-600 text-white border-red-600"
              : "bg-white text-slate-700 border-slate-300 hover:border-red-300"
          }`}
        >
          <AlertTriangle className="w-4 h-4" />
          {urgentOnly ? "Showing Urgent Only" : "Filter Urgent"}
        </button>
      </div>

      {/* Status Filter Strip */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap gap-1.5 text-xs font-semibold">
          {(
            [
              ["", "All"],
              ["ordered", "Ordered"],
              ["sample_collected", "Sample Collected"],
              ["in_progress", "In Progress"],
              ["completed", "Completed"],
              ["cancelled", "Cancelled"],
            ] as const
          ).map(([val, label]) => (
            <button
              key={val || "all"}
              type="button"
              onClick={() => setStatusFilter(val)}
              className={`min-h-[36px] px-3 rounded-lg border transition ${
                statusFilter === val
                  ? "bg-[#0f4c81] text-white border-[#0f4c81]"
                  : "bg-white text-slate-600 border-slate-200 hover:border-slate-300"
              }`}
            >
              {label}
            </button>
          ))}
        </div>
        <span className="text-xs text-slate-500">
          {statusFilter
            ? `${orders.length} order${orders.length === 1 ? "" : "s"}`
            : `${activeCount} active in queue`}
        </span>
      </div>

      {ordersQuery.isLoading ? (
        <p className="text-sm text-slate-500">Loading lab queue...</p>
      ) : ordersQuery.isError ? (
        <div
          role="alert"
          className="rounded-2xl bg-red-50 border border-red-200 p-4 text-sm text-red-700"
        >
          {ordersQuery.error instanceof ApiError
            ? ordersQuery.error.message
            : "Unable to load lab orders."}
        </div>
      ) : orders.length === 0 ? (
        <div className="bg-white rounded-2xl border border-dashed border-slate-300 p-8 text-center text-sm text-slate-600">
          No lab orders match the current filter. Doctors can order lab tests
          directly from the <strong>Consults</strong> workspace.
        </div>
      ) : (
        <div className="space-y-3">
          {orders.map((order) => {
            const hasCritical = order.results.some(
              (r) => r.flag === "critical"
            );
            const hasAbnormal = order.results.some(
              (r) => r.flag === "abnormal"
            );
            return (
              <button
                key={order.id}
                type="button"
                onClick={() => setSelectedOrderId(order.id)}
                className="w-full text-left bg-white rounded-2xl border border-slate-200 p-4 sm:p-5 hover:border-[#0f4c81] transition flex flex-col sm:flex-row sm:items-center justify-between gap-3"
              >
                <div className="min-w-0 space-y-1.5">
                  <div className="flex flex-wrap items-center gap-2">
                    {order.priority === "urgent" && (
                      <span className="px-2 py-0.5 rounded-full bg-red-600 text-white text-[11px] font-bold uppercase tracking-wide">
                        Urgent
                      </span>
                    )}
                    <span
                      className={`px-2.5 py-0.5 rounded-full text-xs font-semibold border ${STATUS_STYLES[order.status]}`}
                    >
                      {STATUS_LABELS[order.status]}
                    </span>
                    <p className="font-bold text-slate-900 text-sm sm:text-base">
                      {order.test_name}
                      {order.test_code ? (
                        <span className="ml-1.5 text-xs font-mono font-normal text-slate-500">
                          ({order.test_code})
                        </span>
                      ) : null}
                    </p>
                  </div>

                  <p className="text-xs text-slate-700">
                    <span className="font-semibold">{order.patient_name}</span>{" "}
                    <span className="font-mono text-slate-500">
                      ({order.patient_mrn})
                    </span>{" "}
                    • Ordered by {order.ordered_by_name}
                  </p>

                  {order.clinical_notes && (
                    <p className="text-xs text-slate-500 line-clamp-1">
                      Note: {order.clinical_notes}
                    </p>
                  )}

                  <div className="flex flex-wrap items-center gap-2 text-[11px]">
                    <span className="text-slate-500">
                      {order.results.length} parameter
                      {order.results.length === 1 ? "" : "s"} recorded
                    </span>
                    {hasCritical && (
                      <span className="px-2 py-0.5 rounded-full bg-red-50 text-red-700 font-semibold border border-red-200">
                        Critical Flag
                      </span>
                    )}
                    {!hasCritical && hasAbnormal && (
                      <span className="px-2 py-0.5 rounded-full bg-amber-50 text-amber-800 font-semibold border border-amber-200">
                        Abnormal Flag
                      </span>
                    )}
                    {order.released_to_patient_at && (
                      <span className="text-[#0f766e] font-semibold">
                        • Released to Patient Portal
                      </span>
                    )}
                  </div>
                </div>

                <div className="text-xs text-slate-400 shrink-0 sm:text-right">
                  <p>{new Date(order.created_at).toLocaleString()}</p>
                  {order.assigned_tech_name && (
                    <p className="text-slate-500 mt-0.5">
                      Tech: {order.assigned_tech_name}
                    </p>
                  )}
                </div>
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}

function LabOrderWorkspace({
  hospitalId,
  orderId,
  isLabTech,
  isDoctor,
  onBack,
}: {
  hospitalId: string;
  orderId: string;
  isLabTech: boolean;
  isDoctor: boolean;
  onBack: () => void;
}) {
  const qc = useQueryClient();
  const [banner, setBanner] = useState<{
    type: "ok" | "err";
    text: string;
  } | null>(null);

  // Result form state
  const [parameterName, setParameterName] = useState("");
  const [resultValue, setResultValue] = useState("");
  const [unit, setUnit] = useState("");
  const [referenceRange, setReferenceRange] = useState("");
  const [flag, setFlag] = useState<LabResultFlag>("normal");
  const [technicianNotes, setTechnicianNotes] = useState("");

  const orderQuery = useQuery({
    queryKey: ["staff", hospitalId, "lab-order", orderId],
    queryFn: () => labApi.get(hospitalId, orderId),
  });

  const refresh = () => {
    qc.invalidateQueries({
      queryKey: ["staff", hospitalId, "lab-order", orderId],
    });
    qc.invalidateQueries({ queryKey: ["staff", hospitalId, "lab-orders"] });
    qc.invalidateQueries({ queryKey: ["hospital", hospitalId, "overview"] });
  };

  const statusMutation = useMutation({
    mutationFn: (status: LabOrderStatus) =>
      labApi.updateStatus(hospitalId, orderId, status),
    onSuccess: (res) => {
      setBanner({
        type: "ok",
        text: `Lab order updated to ${STATUS_LABELS[res.status]}.`,
      });
      refresh();
    },
    onError: (err) =>
      setBanner({
        type: "err",
        text:
          err instanceof ApiError
            ? err.message
            : "Unable to update lab order status.",
      }),
  });

  const addResultMutation = useMutation({
    mutationFn: () =>
      labApi.addResult(hospitalId, orderId, {
        parameter_name: parameterName,
        result_value: resultValue,
        unit,
        reference_range: referenceRange,
        flag,
        technician_notes: technicianNotes,
      }),
    onSuccess: () => {
      setParameterName("");
      setResultValue("");
      setUnit("");
      setReferenceRange("");
      setFlag("normal");
      setTechnicianNotes("");
      setBanner({ type: "ok", text: "Lab result parameter recorded." });
      refresh();
    },
    onError: (err) =>
      setBanner({
        type: "err",
        text:
          err instanceof ApiError
            ? err.message
            : "Unable to save lab result parameter.",
      }),
  });

  const deleteResultMutation = useMutation({
    mutationFn: (resultId: string) =>
      labApi.deleteResult(hospitalId, orderId, resultId),
    onSuccess: () => {
      setBanner({ type: "ok", text: "Result parameter removed." });
      refresh();
    },
    onError: (err) =>
      setBanner({
        type: "err",
        text:
          err instanceof ApiError
            ? err.message
            : "Unable to remove result parameter.",
      }),
  });

  const releaseMutation = useMutation({
    mutationFn: () => labApi.release(hospitalId, orderId),
    onSuccess: () => {
      setBanner({
        type: "ok",
        text: "Lab order verified, completed, and released to the ordering doctor and Patient Portal.",
      });
      refresh();
    },
    onError: (err) =>
      setBanner({
        type: "err",
        text:
          err instanceof ApiError
            ? err.message
            : "Unable to release lab results.",
      }),
  });

  if (orderQuery.isLoading) {
    return <p className="text-sm text-slate-500">Loading lab order...</p>;
  }

  if (orderQuery.isError || !orderQuery.data?.lab_order) {
    return (
      <div className="space-y-3">
        <button
          type="button"
          onClick={onBack}
          className="min-h-[40px] inline-flex items-center gap-1.5 text-sm font-semibold text-[#0f4c81] hover:underline"
        >
          <ArrowLeft className="w-4 h-4" /> Back to Lab Queue
        </button>
        <div
          role="alert"
          className="rounded-2xl bg-red-50 border border-red-200 p-4 text-sm text-red-700"
        >
          {orderQuery.error instanceof ApiError
            ? orderQuery.error.message
            : "Unable to load lab order."}
        </div>
      </div>
    );
  }

  const order = orderQuery.data.lab_order;
  const isFinal = order.status === "completed" || order.status === "cancelled";

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between gap-2">
        <button
          type="button"
          onClick={onBack}
          className="min-h-[40px] inline-flex items-center gap-1.5 text-sm font-semibold text-[#0f4c81] hover:underline"
        >
          <ArrowLeft className="w-4 h-4" /> Back to Lab Queue
        </button>

        <div className="flex items-center gap-2">
          {order.priority === "urgent" && (
            <span className="px-2.5 py-1 rounded-full bg-red-600 text-white text-xs font-bold uppercase">
              Urgent
            </span>
          )}
          <span
            className={`px-3 py-1 rounded-full text-xs font-semibold border ${STATUS_STYLES[order.status]}`}
          >
            {STATUS_LABELS[order.status]}
          </span>
        </div>
      </div>

      {/* Order & Patient Summary Header */}
      <div className="bg-white rounded-2xl border border-slate-200 p-5 space-y-3">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <p className="text-xs font-semibold uppercase tracking-wide text-[#0f766e] flex items-center gap-1.5">
              <FlaskConical className="w-3.5 h-3.5" />
              Lab Order {order.test_code ? `• ${order.test_code}` : ""}
            </p>
            <h1 className="text-lg sm:text-xl font-bold text-slate-900 mt-0.5">
              {order.test_name}
            </h1>
            <p className="text-xs text-slate-600 mt-1">
              Patient:{" "}
              <strong className="text-slate-900">{order.patient_name}</strong>{" "}
              <span className="font-mono">({order.patient_mrn})</span>
              {order.patient_dob ? ` • DOB ${order.patient_dob}` : ""}
              {order.patient_sex ? ` • ${order.patient_sex}` : ""}
            </p>
            <p className="text-xs text-slate-500 mt-0.5">
              Ordered by {order.ordered_by_name} on{" "}
              {new Date(order.created_at).toLocaleString()}
              {order.assigned_tech_name
                ? ` • Assigned to ${order.assigned_tech_name}`
                : ""}
            </p>
          </div>
          {order.released_to_patient_at && (
            <span className="px-3 py-1 rounded-full bg-teal-50 text-[#0f766e] border border-teal-200 text-xs font-semibold">
              Released {new Date(order.released_to_patient_at).toLocaleString()}
            </span>
          )}
        </div>

        {order.clinical_notes && (
          <div className="rounded-xl bg-slate-50 border border-slate-200 px-3.5 py-2.5 text-xs text-slate-700">
            <span className="font-semibold text-slate-900">
              Clinical Indication:
            </span>{" "}
            {order.clinical_notes}
          </div>
        )}

        {order.patient_allergies.length > 0 && (
          <div className="rounded-xl bg-red-50 border border-red-200 px-3.5 py-2 text-xs text-red-800 font-semibold flex items-center gap-2">
            <AlertTriangle className="w-4 h-4 text-red-600 shrink-0" />
            Patient Allergies: {order.patient_allergies.join(", ")}
          </div>
        )}

        {/* Workflow Action Bar */}
        {(isLabTech || (isDoctor && order.status === "ordered")) &&
          order.status !== "cancelled" && (
            <div className="flex flex-wrap gap-2.5 pt-2 border-t border-slate-100">
              {isLabTech && order.status === "ordered" && (
                <button
                  type="button"
                  disabled={statusMutation.isPending}
                  onClick={() => {
                    setBanner(null);
                    statusMutation.mutate("sample_collected");
                  }}
                  className="min-h-[44px] px-4 rounded-xl bg-[#0f4c81] text-white text-xs sm:text-sm font-semibold hover:bg-[#0b3962] disabled:opacity-50"
                >
                  Mark Sample Collected
                </button>
              )}

              {isLabTech && order.status === "sample_collected" && (
                <button
                  type="button"
                  disabled={statusMutation.isPending}
                  onClick={() => {
                    setBanner(null);
                    statusMutation.mutate("in_progress");
                  }}
                  className="min-h-[44px] px-4 rounded-xl bg-[#0f4c81] text-white text-xs sm:text-sm font-semibold hover:bg-[#0b3962] disabled:opacity-50"
                >
                  Start Analysis
                </button>
              )}

              {isLabTech &&
                (order.status === "in_progress" ||
                  (order.status === "completed" &&
                    !order.released_to_patient_at)) && (
                  <button
                    type="button"
                    disabled={
                      releaseMutation.isPending || order.results.length === 0
                    }
                    onClick={() => {
                      if (
                        window.confirm(
                          "Verify and release these lab results to the ordering doctor and Patient Portal? Once completed, results are locked."
                        )
                      ) {
                        setBanner(null);
                        releaseMutation.mutate();
                      }
                    }}
                    className="min-h-[44px] px-5 rounded-xl bg-[#0f766e] text-white text-xs sm:text-sm font-semibold inline-flex items-center gap-2 hover:bg-teal-800 disabled:opacity-50"
                  >
                    <Send className="w-4 h-4" />
                    {releaseMutation.isPending
                      ? "Releasing..."
                      : "Complete & Release to Patient"}
                  </button>
                )}

              {((isLabTech &&
                (order.status === "ordered" ||
                  order.status === "sample_collected")) ||
                (isDoctor && order.status === "ordered")) && (
                <button
                  type="button"
                  disabled={statusMutation.isPending}
                  onClick={() => {
                    if (window.confirm("Cancel this lab order?")) {
                      setBanner(null);
                      statusMutation.mutate("cancelled");
                    }
                  }}
                  className="min-h-[44px] px-4 rounded-xl border border-red-200 text-red-700 bg-red-50/50 text-xs sm:text-sm font-semibold hover:bg-red-50 disabled:opacity-50"
                >
                  Cancel Order
                </button>
              )}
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

      {/* Structured Result Entry Form (Lab Tech only, while order is active) */}
      {isLabTech && !isFinal && (
        <form
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            setBanner(null);
            addResultMutation.mutate();
          }}
          className="bg-white rounded-2xl border border-slate-200 p-5 space-y-3.5"
        >
          <h2 className="font-semibold text-slate-900 text-sm flex items-center gap-2">
            <Plus className="w-4 h-4 text-[#0f766e]" />
            Record Lab Result Parameter
          </h2>

          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3">
            <input
              type="text"
              required
              value={parameterName}
              onChange={(e) => setParameterName(e.target.value)}
              placeholder="Parameter * (e.g. Hemoglobin)"
              className="min-h-[44px] px-3.5 rounded-xl border border-slate-300 text-sm"
            />
            <input
              type="text"
              required
              value={resultValue}
              onChange={(e) => setResultValue(e.target.value)}
              placeholder="Value * (e.g. 13.4)"
              className="min-h-[44px] px-3.5 rounded-xl border border-slate-300 text-sm"
            />
            <input
              type="text"
              value={unit}
              onChange={(e) => setUnit(e.target.value)}
              placeholder="Unit (e.g. g/dL)"
              className="min-h-[44px] px-3.5 rounded-xl border border-slate-300 text-sm"
            />
            <input
              type="text"
              value={referenceRange}
              onChange={(e) => setReferenceRange(e.target.value)}
              placeholder="Ref Range (e.g. 12.0-15.5)"
              className="min-h-[44px] px-3.5 rounded-xl border border-slate-300 text-sm"
            />
            <select
              value={flag}
              onChange={(e) => setFlag(e.target.value as LabResultFlag)}
              className="min-h-[44px] px-3 rounded-xl border border-slate-300 bg-white text-sm"
            >
              <option value="normal">Flag: Normal</option>
              <option value="abnormal">Flag: Abnormal</option>
              <option value="critical">Flag: Critical</option>
            </select>
          </div>

          <input
            type="text"
            value={technicianNotes}
            onChange={(e) => setTechnicianNotes(e.target.value)}
            placeholder="Optional technician comment or specimen note..."
            className="w-full min-h-[44px] px-3.5 rounded-xl border border-slate-300 text-sm"
          />

          <button
            type="submit"
            disabled={addResultMutation.isPending}
            className="min-h-[44px] px-5 rounded-xl bg-[#0f4c81] text-white text-sm font-semibold hover:bg-[#0b3962] disabled:opacity-50"
          >
            {addResultMutation.isPending ? "Saving..." : "Add Result Row"}
          </button>
        </form>
      )}

      {/* Recorded Results List */}
      <div className="bg-white rounded-2xl border border-slate-200 overflow-hidden">
        <div className="px-5 py-3.5 border-b border-slate-100 flex items-center justify-between">
          <h2 className="font-semibold text-slate-900 text-sm">
            Recorded Parameters ({order.results.length})
          </h2>
          {!isLabTech && !isFinal && (
            <span className="text-xs text-slate-500">
              Read-only view — Lab Technician enters &amp; releases results
            </span>
          )}
        </div>

        {order.results.length === 0 ? (
          <p className="p-5 text-sm text-slate-500">
            No result parameters recorded yet.
          </p>
        ) : (
          <div className="divide-y divide-slate-100">
            {order.results.map((res) => (
              <div
                key={res.id}
                className="p-4 sm:px-5 flex flex-col sm:flex-row sm:items-center justify-between gap-3"
              >
                <div className="space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <p className="font-semibold text-sm text-slate-900">
                      {res.parameter_name}
                    </p>
                    <span className="text-sm font-bold text-[#0f4c81]">
                      {res.result_value} {res.unit}
                    </span>
                    <span
                      className={`px-2 py-0.5 rounded-full text-[11px] font-semibold uppercase border ${FLAG_STYLES[res.flag]}`}
                    >
                      {res.flag}
                    </span>
                  </div>
                  <p className="text-xs text-slate-500">
                    {res.reference_range
                      ? `Ref: ${res.reference_range} • `
                      : ""}
                    Recorded by {res.recorded_by_name} on{" "}
                    {new Date(res.created_at).toLocaleString()}
                  </p>
                  {res.technician_notes && (
                    <p className="text-xs text-slate-600 bg-slate-50 rounded-lg px-2.5 py-1.5 mt-1">
                      {res.technician_notes}
                    </p>
                  )}
                </div>

                {isLabTech && !isFinal && (
                  <button
                    type="button"
                    aria-label="Remove parameter"
                    onClick={() => deleteResultMutation.mutate(res.id)}
                    className="min-h-[40px] min-w-[40px] self-end sm:self-center flex items-center justify-center rounded-lg text-slate-400 hover:text-red-600 hover:bg-red-50"
                  >
                    <Trash2 className="w-4 h-4" />
                  </button>
                )}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
