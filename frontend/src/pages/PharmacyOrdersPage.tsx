import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowLeft,
  CheckCircle2,
  Pill,
  ShieldCheck,
} from "lucide-react";
import {
  ApiError,
  pharmacyApi,
  type PharmacyItemStatus,
  type PharmacyOrderLineItem,
  type PharmacyOrderStatus,
} from "../api/client";
import { useAuth } from "../features/auth/AuthContext";

const ORDER_STATUS_LABELS: Record<PharmacyOrderStatus, string> = {
  ordered: "Ordered",
  preparing: "Preparing",
  ready: "Ready for Pickup",
  dispensed: "Dispensed",
  cancelled: "Cancelled",
};

const ORDER_STATUS_STYLES: Record<PharmacyOrderStatus, string> = {
  ordered: "bg-amber-50 text-amber-800 border-amber-200",
  preparing: "bg-sky-50 text-[#0f4c81] border-sky-200",
  ready: "bg-teal-50 text-[#0f766e] border-teal-200",
  dispensed: "bg-emerald-50 text-emerald-800 border-emerald-200",
  cancelled: "bg-slate-100 text-slate-600 border-slate-200",
};

const ITEM_STATUS_STYLES: Record<PharmacyItemStatus, string> = {
  pending: "bg-amber-50 text-amber-800 border-amber-200",
  dispensed: "bg-emerald-50 text-emerald-800 border-emerald-200",
  unavailable: "bg-red-50 text-red-800 border-red-200",
};

export function PharmacyOrdersPage() {
  const { user, activeHospitalId } = useAuth();
  const [tab, setTab] = useState<"queue" | "inventory">("queue");
  const [statusFilter, setStatusFilter] = useState<string>("");
  const [selectedOrderId, setSelectedOrderId] = useState<string | null>(null);

  useEffect(() => {
    setSelectedOrderId(null);
  }, [activeHospitalId]);

  const roles =
    user?.memberships
      .filter((m) => m.hospital_id === activeHospitalId)
      .map((m) => m.role) ?? [];
  const isPharmacist = roles.includes("pharmacist");
  const canView =
    isPharmacist || roles.includes("doctor") || roles.includes("nurse");

  const ordersQuery = useQuery({
    queryKey: ["staff", activeHospitalId, "pharmacy-orders", statusFilter],
    queryFn: () =>
      pharmacyApi.list(activeHospitalId!, {
        status: statusFilter || undefined,
      }),
    enabled: Boolean(activeHospitalId && canView),
  });

  if (!activeHospitalId || !canView) {
    return (
      <div className="bg-white rounded-2xl border border-slate-200 p-6 text-sm text-slate-600">
        Pharmacist, Doctor, or Nurse role is required to view Pharmacy Orders
        &amp; Dispensing.
      </div>
    );
  }

  if (selectedOrderId) {
    return (
      <PharmacyOrderWorkspace
        hospitalId={activeHospitalId}
        orderId={selectedOrderId}
        isPharmacist={isPharmacist}
        onBack={() => setSelectedOrderId(null)}
      />
    );
  }

  const orders = ordersQuery.data?.pharmacy_orders ?? [];
  const activeCount = orders.filter(
    (o) =>
      o.status === "ordered" ||
      o.status === "preparing" ||
      o.status === "ready"
  ).length;

  return (
    <div className="space-y-5">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <h1 className="text-xl sm:text-2xl font-bold text-slate-900">
            Pharmacy Orders &amp; Dispensing
          </h1>
          <p className="text-sm text-slate-600">
            Verify signed prescriptions against patient allergies, add counseling
            notes, and manage stock inventory.
          </p>
        </div>
        {isPharmacist && (
          <div className="inline-flex rounded-xl border border-slate-200 bg-white p-1 self-start">
            <button
              type="button"
              onClick={() => setTab("queue")}
              className={`px-3 py-1.5 rounded-lg text-xs font-semibold transition ${
                tab === "queue"
                  ? "bg-[#0b3b66] text-white"
                  : "text-slate-600 hover:text-slate-900"
              }`}
            >
              Dispensing Queue
            </button>
            <button
              type="button"
              onClick={() => setTab("inventory")}
              className={`px-3 py-1.5 rounded-lg text-xs font-semibold transition ${
                tab === "inventory"
                  ? "bg-[#0b3b66] text-white"
                  : "text-slate-600 hover:text-slate-900"
              }`}
            >
              Stock &amp; Expiry
            </button>
          </div>
        )}
      </div>

      {tab === "inventory" && isPharmacist ? (
        <PharmacyInventoryPanel hospitalId={activeHospitalId!} />
      ) : (
        <>

      {/* Status Filter Strip */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap gap-1.5 text-xs font-semibold">
          {(
            [
              ["", "All"],
              ["ordered", "Ordered"],
              ["preparing", "Preparing"],
              ["ready", "Ready"],
              ["dispensed", "Dispensed"],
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
        <p className="text-sm text-slate-500">Loading pharmacy queue...</p>
      ) : ordersQuery.isError ? (
        <div
          role="alert"
          className="rounded-2xl bg-red-50 border border-red-200 p-4 text-sm text-red-700"
        >
          {ordersQuery.error instanceof ApiError
            ? ordersQuery.error.message
            : "Unable to load pharmacy orders."}
        </div>
      ) : orders.length === 0 ? (
        <div className="bg-white rounded-2xl border border-dashed border-slate-300 p-8 text-center text-sm text-slate-600">
          No pharmacy orders yet. Orders appear here automatically when a doctor
          signs an encounter with <strong>Hospital Pharmacy</strong>{" "}
          prescriptions.
        </div>
      ) : (
        <div className="space-y-3">
          {orders.map((order) => (
            <button
              key={order.id}
              type="button"
              onClick={() => setSelectedOrderId(order.id)}
              className="w-full text-left bg-white rounded-2xl border border-slate-200 p-4 sm:p-5 hover:border-[#0f4c81] transition flex flex-col sm:flex-row sm:items-center justify-between gap-3"
            >
              <div className="min-w-0 space-y-1.5">
                <div className="flex flex-wrap items-center gap-2">
                  <span
                    className={`px-2.5 py-0.5 rounded-full text-xs font-semibold border ${ORDER_STATUS_STYLES[order.status]}`}
                  >
                    {ORDER_STATUS_LABELS[order.status]}
                  </span>
                  <p className="font-bold text-slate-900">
                    {order.patient_name}
                  </p>
                  <span className="text-xs font-mono text-slate-500">
                    {order.patient_mrn}
                  </span>
                </div>

                <p className="text-xs text-slate-600">
                  {order.items.length} medication
                  {order.items.length === 1 ? "" : "s"}:{" "}
                  {order.items
                    .map((it) => `${it.drug_name} ${it.dosage}`)
                    .join(", ")}
                </p>

                <p className="text-xs text-slate-500">
                  Prescribed by {order.doctor_name}
                  {order.pharmacist_name
                    ? ` • Pharmacist: ${order.pharmacist_name}`
                    : ""}
                </p>

                {order.patient_allergies.length > 0 && (
                  <p className="text-xs font-semibold text-red-700 flex items-center gap-1">
                    <AlertTriangle className="w-3.5 h-3.5 shrink-0" />
                    Allergies: {order.patient_allergies.join(", ")}
                  </p>
                )}
              </div>

              <span className="text-xs text-slate-400 shrink-0">
                {new Date(order.created_at).toLocaleString()}
              </span>
            </button>
          ))}
        </div>
      )}
        </>
      )}
    </div>
  );
}

function PharmacyOrderWorkspace({
  hospitalId,
  orderId,
  isPharmacist,
  onBack,
}: {
  hospitalId: string;
  orderId: string;
  isPharmacist: boolean;
  onBack: () => void;
}) {
  const qc = useQueryClient();
  const [banner, setBanner] = useState<{
    type: "ok" | "err";
    text: string;
  } | null>(null);
  const [orderNotes, setOrderNotes] = useState("");

  const orderQuery = useQuery({
    queryKey: ["staff", hospitalId, "pharmacy-order", orderId],
    queryFn: () => pharmacyApi.get(hospitalId, orderId),
  });

  const refresh = () => {
    qc.invalidateQueries({
      queryKey: ["staff", hospitalId, "pharmacy-order", orderId],
    });
    qc.invalidateQueries({
      queryKey: ["staff", hospitalId, "pharmacy-orders"],
    });
    qc.invalidateQueries({ queryKey: ["hospital", hospitalId, "overview"] });
  };

  const statusMutation = useMutation({
    mutationFn: (status: PharmacyOrderStatus) =>
      pharmacyApi.updateStatus(hospitalId, orderId, status, orderNotes),
    onSuccess: (res) => {
      setOrderNotes("");
      setBanner({
        type: "ok",
        text: `Pharmacy order updated to ${ORDER_STATUS_LABELS[res.status]}.`,
      });
      refresh();
    },
    onError: (err) =>
      setBanner({
        type: "err",
        text:
          err instanceof ApiError
            ? err.message
            : "Unable to update pharmacy order status.",
      }),
  });

  if (orderQuery.isLoading) {
    return <p className="text-sm text-slate-500">Loading pharmacy order...</p>;
  }

  if (orderQuery.isError || !orderQuery.data?.pharmacy_order) {
    return (
      <div className="space-y-3">
        <button
          type="button"
          onClick={onBack}
          className="min-h-[40px] inline-flex items-center gap-1.5 text-sm font-semibold text-[#0f4c81] hover:underline"
        >
          <ArrowLeft className="w-4 h-4" /> Back to Pharmacy Queue
        </button>
        <div
          role="alert"
          className="rounded-2xl bg-red-50 border border-red-200 p-4 text-sm text-red-700"
        >
          {orderQuery.error instanceof ApiError
            ? orderQuery.error.message
            : "Unable to load pharmacy order."}
        </div>
      </div>
    );
  }

  const order = orderQuery.data.pharmacy_order;
  const isLocked = order.status === "dispensed" || order.status === "cancelled";

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between gap-2">
        <button
          type="button"
          onClick={onBack}
          className="min-h-[40px] inline-flex items-center gap-1.5 text-sm font-semibold text-[#0f4c81] hover:underline"
        >
          <ArrowLeft className="w-4 h-4" /> Back to Pharmacy Queue
        </button>
        <span
          className={`px-3 py-1 rounded-full text-xs font-semibold border ${ORDER_STATUS_STYLES[order.status]}`}
        >
          {ORDER_STATUS_LABELS[order.status]}
        </span>
      </div>

      {/* Prominent Patient Allergy Safety Banner */}
      {order.patient_allergies.length > 0 ? (
        <div
          role="alert"
          className="rounded-2xl bg-red-600 text-white p-4 sm:p-5 flex items-start gap-3 shadow-xs"
        >
          <AlertTriangle className="w-6 h-6 shrink-0 mt-0.5" />
          <div>
            <p className="text-xs font-bold uppercase tracking-wider text-red-100">
              Allergy Safety Alert — Check Before Dispensing
            </p>
            <p className="text-base sm:text-lg font-bold mt-0.5">
              {order.patient_allergies.join(", ")}
            </p>
          </div>
        </div>
      ) : (
        <div className="rounded-2xl bg-emerald-50 border border-emerald-200 px-4 py-3 text-xs text-emerald-900 font-medium flex items-center gap-2">
          <ShieldCheck className="w-4 h-4 text-emerald-700 shrink-0" />
          No documented allergies on patient chart (confirm verbally before
          dispensing).
        </div>
      )}

      {/* Order Summary & Status Actions */}
      <div className="bg-white rounded-2xl border border-slate-200 p-5 space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div>
            <p className="text-xs font-semibold uppercase tracking-wide text-[#0f766e] flex items-center gap-1.5">
              <Pill className="w-3.5 h-3.5" />
              Hospital Pharmacy Order
            </p>
            <h1 className="text-lg sm:text-xl font-bold text-slate-900 mt-0.5">
              {order.patient_name}{" "}
              <span className="text-sm font-mono font-normal text-slate-500">
                ({order.patient_mrn})
              </span>
            </h1>
            <p className="text-xs text-slate-500 mt-0.5">
              Prescribed by {order.doctor_name} • Created{" "}
              {new Date(order.created_at).toLocaleString()}
              {order.pharmacist_name
                ? ` • Pharmacist: ${order.pharmacist_name}`
                : ""}
            </p>
          </div>
          {order.dispensed_at && (
            <span className="text-xs font-semibold text-emerald-700">
              Dispensed {new Date(order.dispensed_at).toLocaleString()}
            </span>
          )}
        </div>

        {isPharmacist && !isLocked && (
          <div className="space-y-3 pt-2 border-t border-slate-100">
            <input
              type="text"
              value={orderNotes}
              onChange={(e) => setOrderNotes(e.target.value)}
              placeholder="Optional order-level pickup or pharmacist note..."
              className="w-full min-h-[42px] px-3.5 rounded-xl border border-slate-300 text-sm"
            />
            <div className="flex flex-wrap gap-2.5">
              {order.status === "ordered" && (
                <button
                  type="button"
                  disabled={statusMutation.isPending}
                  onClick={() => {
                    setBanner(null);
                    statusMutation.mutate("preparing");
                  }}
                  className="min-h-[44px] px-5 rounded-xl bg-[#0f4c81] text-white text-sm font-semibold hover:bg-[#0b3962] disabled:opacity-50"
                >
                  Start Preparing
                </button>
              )}

              {order.status === "preparing" && (
                <button
                  type="button"
                  disabled={statusMutation.isPending}
                  onClick={() => {
                    setBanner(null);
                    statusMutation.mutate("ready");
                  }}
                  className="min-h-[44px] px-5 rounded-xl bg-[#0f766e] text-white text-sm font-semibold hover:bg-teal-800 disabled:opacity-50"
                >
                  Mark Ready for Pickup
                </button>
              )}

              {order.status === "ready" && (
                <button
                  type="button"
                  disabled={statusMutation.isPending}
                  onClick={() => {
                    if (
                      window.confirm(
                        "Confirm medications have been handed over and counselled to the patient?"
                      )
                    ) {
                      setBanner(null);
                      statusMutation.mutate("dispensed");
                    }
                  }}
                  className="min-h-[44px] px-5 rounded-xl bg-emerald-700 text-white text-sm font-semibold hover:bg-emerald-800 disabled:opacity-50"
                >
                  Confirm Dispensed
                </button>
              )}

              {(order.status === "ordered" || order.status === "preparing") && (
                <button
                  type="button"
                  disabled={statusMutation.isPending}
                  onClick={() => {
                    if (window.confirm("Cancel this pharmacy order?")) {
                      setBanner(null);
                      statusMutation.mutate("cancelled");
                    }
                  }}
                  className="min-h-[44px] px-4 rounded-xl border border-red-200 text-red-700 bg-red-50/50 text-sm font-semibold hover:bg-red-50 disabled:opacity-50"
                >
                  Cancel Order
                </button>
              )}
            </div>
          </div>
        )}

        {order.notes && (
          <p className="text-xs text-slate-600 bg-slate-50 rounded-xl p-3 border border-slate-200">
            <span className="font-semibold text-slate-800">Order Note:</span>{" "}
            {order.notes}
          </p>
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

      {/* Line-Item Verification & Counseling Cards */}
      <div className="space-y-3">
        <div className="flex items-center justify-between">
          <h2 className="font-semibold text-slate-900 text-sm">
            Prescribed Medications ({order.items.length})
          </h2>
          {!isPharmacist && !isLocked && (
            <span className="text-xs text-slate-500">
              Read-only view — Pharmacist verifies &amp; dispenses items
            </span>
          )}
        </div>

        {order.items.map((item) => (
          <PharmacyItemCard
            key={item.id}
            hospitalId={hospitalId}
            orderId={orderId}
            item={item}
            editable={isPharmacist && !isLocked}
            onSaved={(msg) => {
              setBanner({ type: "ok", text: msg });
              refresh();
            }}
            onError={(msg) => setBanner({ type: "err", text: msg })}
          />
        ))}
      </div>
    </div>
  );
}

function PharmacyItemCard({
  hospitalId,
  orderId,
  item,
  editable,
  onSaved,
  onError,
}: {
  hospitalId: string;
  orderId: string;
  item: PharmacyOrderLineItem;
  editable: boolean;
  onSaved: (msg: string) => void;
  onError: (msg: string) => void;
}) {
  const [status, setStatus] = useState<PharmacyItemStatus>(item.status);
  const [dispensedQty, setDispensedQty] = useState(
    item.dispensed_quantity || item.prescribed_quantity || ""
  );
  const [counseling, setCounseling] = useState(item.counseling_notes || "");

  useEffect(() => {
    setStatus(item.status);
    setDispensedQty(item.dispensed_quantity || item.prescribed_quantity || "");
    setCounseling(item.counseling_notes || "");
  }, [item.status, item.dispensed_quantity, item.prescribed_quantity, item.counseling_notes]);

  const updateMutation = useMutation({
    mutationFn: () =>
      pharmacyApi.updateItem(hospitalId, orderId, item.id, {
        status,
        dispensed_quantity: dispensedQty,
        counseling_notes: counseling,
      }),
    onSuccess: () => onSaved(`Updated ${item.drug_name}.`),
    onError: (err) =>
      onError(
        err instanceof ApiError ? err.message : "Unable to update item."
      ),
  });

  return (
    <div className="bg-white rounded-2xl border border-slate-200 p-4 sm:p-5 space-y-3">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <p className="font-bold text-slate-900 text-sm sm:text-base">
            {item.drug_name} — {item.dosage}
          </p>
          <p className="text-xs text-slate-600 mt-0.5">
            {item.frequency} • {item.route}
            {item.duration ? ` • ${item.duration}` : ""}
            {item.prescribed_quantity
              ? ` • Prescribed Qty: ${item.prescribed_quantity}`
              : ""}
          </p>
          {item.instructions && (
            <p className="text-xs text-slate-500 mt-1">
              Doctor instructions: {item.instructions}
            </p>
          )}
        </div>
        <span
          className={`px-2.5 py-0.5 rounded-full text-xs font-semibold capitalize border ${ITEM_STATUS_STYLES[item.status]}`}
        >
          {item.status}
        </span>
      </div>

      {editable ? (
        <div className="grid grid-cols-1 sm:grid-cols-12 gap-2.5 pt-2 border-t border-slate-100">
          <div className="sm:col-span-3">
            <label className="block text-[11px] font-semibold text-slate-500 mb-1">
              Item Status
            </label>
            <select
              value={status}
              onChange={(e) => setStatus(e.target.value as PharmacyItemStatus)}
              className="w-full min-h-[42px] px-3 rounded-xl border border-slate-300 bg-white text-xs sm:text-sm"
            >
              <option value="pending">Pending Verification</option>
              <option value="dispensed">Verified / Dispensed</option>
              <option value="unavailable">Unavailable (Fill Externally)</option>
            </select>
          </div>
          <div className="sm:col-span-3">
            <label className="block text-[11px] font-semibold text-slate-500 mb-1">
              Dispensed Qty
            </label>
            <input
              type="text"
              value={dispensedQty}
              onChange={(e) => setDispensedQty(e.target.value)}
              placeholder="e.g. 30 tablets"
              className="w-full min-h-[42px] px-3 rounded-xl border border-slate-300 text-xs sm:text-sm"
            />
          </div>
          <div className="sm:col-span-4">
            <label className="block text-[11px] font-semibold text-slate-500 mb-1">
              Counseling Notes
            </label>
            <input
              type="text"
              value={counseling}
              onChange={(e) => setCounseling(e.target.value)}
              placeholder="Take after meals; complete full course..."
              className="w-full min-h-[42px] px-3 rounded-xl border border-slate-300 text-xs sm:text-sm"
            />
          </div>
          <div className="sm:col-span-2 flex items-end">
            <button
              type="button"
              disabled={updateMutation.isPending}
              onClick={() => updateMutation.mutate()}
              className="w-full min-h-[42px] px-3 rounded-xl bg-[#0f4c81] text-white text-xs font-semibold hover:bg-[#0b3962] disabled:opacity-50"
            >
              {updateMutation.isPending ? "Saving..." : "Save Item"}
            </button>
          </div>
        </div>
      ) : (
        (item.dispensed_quantity || item.counseling_notes) && (
          <div className="rounded-xl bg-slate-50 border border-slate-200 p-3 text-xs text-slate-700 space-y-1">
            {item.dispensed_quantity && (
              <p>
                <span className="font-semibold">Dispensed Qty:</span>{" "}
                {item.dispensed_quantity}
              </p>
            )}
            {item.counseling_notes && (
              <p>
                <span className="font-semibold">Counseling:</span>{" "}
                {item.counseling_notes}
              </p>
            )}
          </div>
        )
      )}
    </div>
  );
}

function PharmacyInventoryPanel({ hospitalId }: { hospitalId: string }) {
  const qc = useQueryClient();
  const [drugName, setDrugName] = useState("");
  const [batchNumber, setBatchNumber] = useState("");
  const [qty, setQty] = useState("100");
  const [reorder, setReorder] = useState("20");
  const [unit, setUnit] = useState("tablets");
  const [expiryDate, setExpiryDate] = useState("");

  const invQuery = useQuery({
    queryKey: ["staff", hospitalId, "pharmacy-inventory"],
    queryFn: () => pharmacyApi.listInventory(hospitalId),
  });

  const addMutation = useMutation({
    mutationFn: () =>
      pharmacyApi.createInventoryItem(hospitalId, {
        drug_name: drugName,
        batch_number: batchNumber,
        quantity_on_hand: parseInt(qty, 10) || 0,
        reorder_level: parseInt(reorder, 10) || 0,
        unit,
        expiry_date: expiryDate || undefined,
      }),
    onSuccess: () => {
      setDrugName("");
      setBatchNumber("");
      setExpiryDate("");
      qc.invalidateQueries({
        queryKey: ["staff", hospitalId, "pharmacy-inventory"],
      });
    },
  });

  const adjustMutation = useMutation({
    mutationFn: ({ id, nextQty }: { id: string; nextQty: number }) =>
      pharmacyApi.updateInventoryItem(hospitalId, id, {
        quantity_on_hand: Math.max(0, nextQty),
      }),
    onSuccess: () => {
      qc.invalidateQueries({
        queryKey: ["staff", hospitalId, "pharmacy-inventory"],
      });
    },
  });

  const items = invQuery.data?.items ?? [];

  return (
    <div className="space-y-4">
      <div className="bg-white rounded-2xl border border-slate-200 p-5 space-y-3">
        <h2 className="text-sm font-semibold text-slate-900">
          Add Medication Stock Batch
        </h2>
        <div className="grid sm:grid-cols-6 gap-2.5">
          <input
            type="text"
            placeholder="Drug name *"
            value={drugName}
            onChange={(e) => setDrugName(e.target.value)}
            className="sm:col-span-2 rounded-xl border border-slate-300 px-3 py-2 text-sm"
          />
          <input
            type="text"
            placeholder="Batch #"
            value={batchNumber}
            onChange={(e) => setBatchNumber(e.target.value)}
            className="rounded-xl border border-slate-300 px-3 py-2 text-sm"
          />
          <input
            type="number"
            min={0}
            placeholder="Qty"
            value={qty}
            onChange={(e) => setQty(e.target.value)}
            className="rounded-xl border border-slate-300 px-3 py-2 text-sm"
          />
          <input
            type="date"
            value={expiryDate}
            onChange={(e) => setExpiryDate(e.target.value)}
            className="rounded-xl border border-slate-300 px-3 py-2 text-sm"
          />
          <button
            type="button"
            disabled={!drugName.trim() || addMutation.isPending}
            onClick={() => addMutation.mutate()}
            className="rounded-xl bg-[#0b3b66] text-white text-xs font-semibold px-4 py-2 hover:bg-[#082d4f] disabled:opacity-50"
          >
            {addMutation.isPending ? "Adding..." : "Add Stock"}
          </button>
        </div>
        <div className="flex gap-3 text-xs text-slate-500">
          <label className="inline-flex items-center gap-1.5">
            Unit:
            <input
              type="text"
              value={unit}
              onChange={(e) => setUnit(e.target.value)}
              className="w-24 rounded border border-slate-300 px-2 py-1 text-xs"
            />
          </label>
          <label className="inline-flex items-center gap-1.5">
            Reorder Alert Level:
            <input
              type="number"
              min={0}
              value={reorder}
              onChange={(e) => setReorder(e.target.value)}
              className="w-20 rounded border border-slate-300 px-2 py-1 text-xs"
            />
          </label>
        </div>
      </div>

      <div className="bg-white rounded-2xl border border-slate-200 overflow-hidden">
        {invQuery.isLoading ? (
          <p className="p-6 text-center text-sm text-slate-500">
            Loading inventory...
          </p>
        ) : items.length === 0 ? (
          <p className="p-6 text-center text-sm text-slate-500">
            No stock batches recorded yet.
          </p>
        ) : (
          <div className="divide-y divide-slate-100">
            {items.map((it) => (
              <div
                key={it.id}
                className="p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3"
              >
                <div>
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="font-semibold text-slate-900">
                      {it.drug_name}
                    </span>
                    {it.batch_number && (
                      <span className="font-mono text-xs text-slate-500">
                        Batch {it.batch_number}
                      </span>
                    )}
                    {it.is_low_stock && (
                      <span className="px-2 py-0.5 rounded-full bg-red-50 text-red-700 border border-red-200 text-[11px] font-semibold">
                        Low Stock
                      </span>
                    )}
                    {it.is_expiring_soon && (
                      <span className="px-2 py-0.5 rounded-full bg-amber-50 text-amber-800 border border-amber-200 text-[11px] font-semibold">
                        Expiring Soon
                      </span>
                    )}
                  </div>
                  <p className="text-xs text-slate-500 mt-0.5">
                    On hand:{" "}
                    <strong className="text-slate-800">
                      {it.quantity_on_hand} {it.unit}
                    </strong>{" "}
                    (Reorder at {it.reorder_level})
                    {it.expiry_date && ` • Expires ${it.expiry_date}`}
                  </p>
                </div>
                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    onClick={() =>
                      adjustMutation.mutate({
                        id: it.id,
                        nextQty: it.quantity_on_hand - 10,
                      })
                    }
                    className="px-2.5 py-1 rounded-lg border border-slate-300 text-xs font-medium hover:bg-slate-50"
                  >
                    -10
                  </button>
                  <button
                    type="button"
                    onClick={() =>
                      adjustMutation.mutate({
                        id: it.id,
                        nextQty: it.quantity_on_hand + 10,
                      })
                    }
                    className="px-2.5 py-1 rounded-lg border border-slate-300 text-xs font-medium hover:bg-slate-50"
                  >
                    +10
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
