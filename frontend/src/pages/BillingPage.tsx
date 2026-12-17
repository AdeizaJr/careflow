import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowLeft,
  Ban,
  CheckCircle2,
  CreditCard,
  Plus,
  Printer,
  Receipt,
  Send,
  Tag,
  Trash2,
} from "lucide-react";
import {
  ApiError,
  billingApi,
  patientApi,
  type BillingCategory,
  type Invoice,
  type InvoiceStatus,
  type PaymentMethod,
} from "../api/client";
import { useAuth } from "../features/auth/AuthContext";
import { useToast } from "../components/Toast";

const INVOICE_STATUS_LABELS: Record<InvoiceStatus, string> = {
  draft: "Draft",
  issued: "Issued",
  partially_paid: "Partially Paid",
  paid: "Paid",
  void: "Void",
};

const INVOICE_STATUS_STYLES: Record<InvoiceStatus, string> = {
  draft: "bg-slate-100 text-slate-700 border-slate-200",
  issued: "bg-amber-50 text-amber-800 border-amber-200",
  partially_paid: "bg-sky-50 text-[#0f4c81] border-sky-200",
  paid: "bg-emerald-50 text-emerald-800 border-emerald-200",
  void: "bg-red-50 text-red-700 border-red-200",
};

const CATEGORY_LABELS: Record<BillingCategory, string> = {
  consultation: "Consultation",
  lab: "Laboratory",
  pharmacy: "Pharmacy",
  procedure: "Procedure",
  other: "Other",
};

const PAYMENT_METHOD_LABELS: Record<PaymentMethod, string> = {
  cash: "Cash",
  card: "POS / Card",
  transfer: "Bank Transfer",
  hmo: "HMO / Insurance",
  other: "Other",
};

export function formatMoney(cents: number, currency = "NGN"): string {
  const amount = cents / 100;
  try {
    return new Intl.NumberFormat("en-NG", {
      style: "currency",
      currency: currency || "NGN",
      minimumFractionDigits: 2,
    }).format(amount);
  } catch {
    return `${currency} ${amount.toFixed(2)}`;
  }
}

export function BillingPage() {
  const { user, activeHospitalId } = useAuth();
  const { showToast } = useToast();
  const queryClient = useQueryClient();

  const [tab, setTab] = useState<"invoices" | "hmo" | "catalog">("invoices");
  const [statusFilter, setStatusFilter] = useState<string>("");
  const [selectedInvoiceId, setSelectedInvoiceId] = useState<string | null>(
    null
  );
  const [showCreateForm, setShowCreateForm] = useState(false);

  useEffect(() => {
    setSelectedInvoiceId(null);
    setShowCreateForm(false);
  }, [activeHospitalId]);

  const roles =
    user?.memberships
      .filter((m) => m.hospital_id === activeHospitalId)
      .map((m) => m.role) ?? [];
  const isHospitalAdmin = roles.includes("hospital_admin");
  const canWriteBilling =
    isHospitalAdmin || roles.includes("receptionist");

  const invoicesQuery = useQuery({
    queryKey: ["staff", activeHospitalId, "billing", "invoices", statusFilter],
    queryFn: () =>
      billingApi.listInvoices(activeHospitalId!, {
        status: statusFilter || undefined,
      }),
    enabled: Boolean(activeHospitalId && canWriteBilling),
  });

  const catalogQuery = useQuery({
    queryKey: ["staff", activeHospitalId, "billing", "catalog"],
    queryFn: () => billingApi.listCatalog(activeHospitalId!, isHospitalAdmin),
    enabled: Boolean(activeHospitalId && canWriteBilling),
  });

  const billableEncountersQuery = useQuery({
    queryKey: ["staff", activeHospitalId, "billing", "billable-encounters"],
    queryFn: () => billingApi.listBillableEncounters(activeHospitalId!),
    enabled: Boolean(activeHospitalId && canWriteBilling),
  });

  const generateFromEncounterMutation = useMutation({
    mutationFn: (encounterId: string) =>
      billingApi.generateFromEncounter(activeHospitalId!, encounterId),
    onSuccess: (res) => {
      refreshAll();
      setSelectedInvoiceId(res.invoice.id);
      showToast("Draft invoice generated from visit");
    },
  });

  if (!canWriteBilling) {
    return (
      <div className="bg-white rounded-xl border border-slate-200 p-6 text-sm text-slate-600">
        Billing and receipts are restricted to Hospital Admins and
        Receptionists.
      </div>
    );
  }

  const invoices = invoicesQuery.data?.invoices ?? [];
  const catalog = catalogQuery.data?.items ?? [];
  const selectedInvoice =
    invoices.find((inv) => inv.id === selectedInvoiceId) ?? null;

  const refreshAll = () => {
    queryClient.invalidateQueries({
      queryKey: ["staff", activeHospitalId, "billing"],
    });
  };

  if (selectedInvoice) {
    return (
      <InvoiceDetailView
        hospitalId={activeHospitalId!}
        invoice={selectedInvoice}
        catalog={catalog.filter((c) => c.is_active)}
        onBack={() => setSelectedInvoiceId(null)}
        onUpdated={refreshAll}
      />
    );
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
        <div>
          <h1 className="text-xl font-bold text-slate-900">
            Billing &amp; Receipts
          </h1>
          <p className="text-sm text-slate-500">
            Manage patient invoices, collect payments, and configure service
            prices.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <div className="inline-flex rounded-lg border border-slate-200 bg-white p-1">
            <button
              type="button"
              onClick={() => setTab("invoices")}
              className={`px-3 py-1.5 rounded-md text-xs font-semibold transition ${
                tab === "invoices"
                  ? "bg-[#0f4c81] text-white"
                  : "text-slate-600 hover:text-slate-900"
              }`}
            >
              Invoices
            </button>
            <button
              type="button"
              onClick={() => setTab("hmo")}
              className={`px-3 py-1.5 rounded-md text-xs font-semibold transition ${
                tab === "hmo"
                  ? "bg-[#0f4c81] text-white"
                  : "text-slate-600 hover:text-slate-900"
              }`}
            >
              HMO Claims
            </button>
            <button
              type="button"
              onClick={() => setTab("catalog")}
              className={`px-3 py-1.5 rounded-md text-xs font-semibold transition ${
                tab === "catalog"
                  ? "bg-[#0f4c81] text-white"
                  : "text-slate-600 hover:text-slate-900"
              }`}
            >
              Price Catalog
            </button>
          </div>
          {tab === "invoices" && (
            <button
              type="button"
              onClick={() => setShowCreateForm((v) => !v)}
              className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-[#0f4c81] text-white text-sm font-medium hover:bg-[#0c3d68]"
            >
              <Plus className="w-4 h-4" />
              New Invoice
            </button>
          )}
        </div>
      </div>

      {tab === "invoices" ? (
        <>
          {(billableEncountersQuery.data?.encounters ?? []).some(
            (e) => !e.has_invoice
          ) && (
            <div className="bg-sky-50/70 border border-sky-200 rounded-xl p-4 space-y-2.5">
              <div className="flex items-center justify-between">
                <p className="text-xs font-semibold text-[#0f4c81] uppercase tracking-wide">
                  Visits Ready to Bill (Auto-pulls Consultation, Labs &amp; Rx)
                </p>
              </div>
              <div className="grid sm:grid-cols-2 lg:grid-cols-3 gap-2.5">
                {(billableEncountersQuery.data?.encounters ?? [])
                  .filter((e) => !e.has_invoice)
                  .slice(0, 6)
                  .map((enc) => (
                    <div
                      key={enc.encounter_id}
                      className="bg-white rounded-lg border border-sky-100 p-3 flex items-center justify-between gap-2"
                    >
                      <div className="min-w-0">
                        <p className="text-sm font-semibold text-slate-900 truncate">
                          {enc.patient_name}
                        </p>
                        <p className="text-xs text-slate-500 truncate">
                          {enc.patient_mrn} • {enc.doctor_name || "Doctor"} ({enc.status})
                        </p>
                      </div>
                      <button
                        type="button"
                        disabled={generateFromEncounterMutation.isPending}
                        onClick={() =>
                          generateFromEncounterMutation.mutate(enc.encounter_id)
                        }
                        className="shrink-0 px-2.5 py-1.5 rounded-md bg-[#0f4c81] text-white text-xs font-medium hover:bg-[#0c3d68] disabled:opacity-50"
                      >
                        Generate Bill
                      </button>
                    </div>
                  ))}
              </div>
            </div>
          )}

          {showCreateForm && (
            <CreateInvoicePanel
              hospitalId={activeHospitalId!}
              catalog={catalog.filter((c) => c.is_active)}
              onClose={() => setShowCreateForm(false)}
              onCreated={(inv) => {
                setShowCreateForm(false);
                refreshAll();
                setSelectedInvoiceId(inv.id);
              }}
            />
          )}

          <div className="flex flex-wrap gap-2">
            {(
              [
                ["", "All"],
                ["draft", "Draft"],
                ["issued", "Issued"],
                ["partially_paid", "Partially Paid"],
                ["paid", "Paid"],
                ["void", "Void"],
              ] as const
            ).map(([value, label]) => (
              <button
                key={value || "all"}
                type="button"
                onClick={() => setStatusFilter(value)}
                className={`px-3 py-1.5 rounded-lg text-xs font-medium border transition ${
                  statusFilter === value
                    ? "bg-[#0f4c81] text-white border-[#0f4c81]"
                    : "bg-white text-slate-600 border-slate-200 hover:bg-slate-50"
                }`}
              >
                {label}
              </button>
            ))}
          </div>

          {invoicesQuery.isLoading ? (
            <div className="bg-white rounded-xl border border-slate-200 p-8 text-center text-sm text-slate-500">
              Loading invoices...
            </div>
          ) : invoices.length === 0 ? (
            <div className="bg-white rounded-xl border border-slate-200 p-8 text-center text-sm text-slate-500">
              No invoices found. Click <strong>New Invoice</strong> to create
              one.
            </div>
          ) : (
            <div className="grid gap-3">
              {invoices.map((inv) => (
                <button
                  key={inv.id}
                  type="button"
                  onClick={() => setSelectedInvoiceId(inv.id)}
                  className="w-full text-left bg-white rounded-xl border border-slate-200 p-4 hover:border-[#0f4c81] transition flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3"
                >
                  <div className="space-y-1">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="font-mono text-xs font-semibold text-[#0f4c81]">
                        {inv.invoice_number}
                      </span>
                      <span
                        className={`inline-flex items-center px-2 py-0.5 rounded-full text-xs font-medium border ${
                          INVOICE_STATUS_STYLES[inv.status]
                        }`}
                      >
                        {INVOICE_STATUS_LABELS[inv.status]}
                      </span>
                    </div>
                    <p className="font-semibold text-slate-900">
                      {inv.patient_name}{" "}
                      <span className="text-xs font-normal text-slate-500">
                        ({inv.patient_mrn})
                      </span>
                    </p>
                    <p className="text-xs text-slate-500">
                      {inv.items.length} item(s) • Created{" "}
                      {new Date(inv.created_at).toLocaleDateString()}
                    </p>
                  </div>
                  <div className="sm:text-right space-y-0.5">
                    <p className="text-base font-bold text-slate-900">
                      {formatMoney(inv.total_cents, inv.currency)}
                    </p>
                    <p className="text-xs text-slate-500">
                      Paid: {formatMoney(inv.paid_cents, inv.currency)}
                      {inv.balance_cents > 0 && inv.status !== "void" && (
                        <span className="text-amber-700 font-medium">
                          {" "}
                          • Due: {formatMoney(inv.balance_cents, inv.currency)}
                        </span>
                      )}
                    </p>
                  </div>
                </button>
              ))}
            </div>
          )}
        </>
      ) : tab === "hmo" ? (
        <HMOClaimsTab
          hospitalId={activeHospitalId!}
          onSelectInvoice={(id) => setSelectedInvoiceId(id)}
        />
      ) : (
        <ServiceCatalogTab
          hospitalId={activeHospitalId!}
          isAdmin={isHospitalAdmin}
          items={catalog}
          isLoading={catalogQuery.isLoading}
          onUpdated={refreshAll}
        />
      )}
    </div>
  );
}

function CreateInvoicePanel({
  hospitalId,
  catalog,
  onClose,
  onCreated,
}: {
  hospitalId: string;
  catalog: ReturnType<typeof billingApi.listCatalog> extends Promise<{
    items: infer T;
  }>
    ? T
    : never;
  onClose: () => void;
  onCreated: (invoice: Invoice) => void;
}) {
  const [patientChartId, setPatientChartId] = useState("");
  const [discountNaira, setDiscountNaira] = useState("0");
  const [payerType, setPayerType] = useState<"self_pay" | "hmo">("self_pay");
  const [hmoProvider, setHmoProvider] = useState("");
  const [hmoMemberId, setHmoMemberId] = useState("");
  const [hmoCoveredNaira, setHmoCoveredNaira] = useState("0");
  const [notes, setNotes] = useState("");
  const [issueImmediately, setIssueImmediately] = useState(true);
  const [lines, setLines] = useState<
    Array<{
      service_catalog_id?: string;
      category: BillingCategory;
      description: string;
      quantity: number;
      unitPriceNaira: string;
    }>
  >([
    {
      category: "consultation",
      description: "General Consultation",
      quantity: 1,
      unitPriceNaira: "15000",
    },
  ]);
  const [error, setError] = useState("");

  const patientsQuery = useQuery({
    queryKey: ["staff", hospitalId, "patients", "for-billing"],
    queryFn: () => patientApi.list(hospitalId),
  });

  const createMutation = useMutation({
    mutationFn: () =>
      billingApi.createInvoice(hospitalId, {
        hospital_patient_id: patientChartId,
        discount_cents: Math.round((parseFloat(discountNaira) || 0) * 100),
        payer_type: payerType,
        hmo_provider: payerType === "hmo" ? hmoProvider : "",
        hmo_member_id: payerType === "hmo" ? hmoMemberId : "",
        hmo_covered_cents:
          payerType === "hmo"
            ? Math.round((parseFloat(hmoCoveredNaira) || 0) * 100)
            : 0,
        notes,
        issue_immediately: issueImmediately,
        items: lines.map((l) => ({
          service_catalog_id: l.service_catalog_id,
          category: l.category,
          description: l.description,
          quantity: l.quantity,
          unit_price_cents: Math.round((parseFloat(l.unitPriceNaira) || 0) * 100),
        })),
      }),
    onSuccess: (res) => onCreated(res.invoice),
    onError: (err) => {
      setError(
        err instanceof ApiError ? err.message : "Failed to create invoice"
      );
    },
  });

  const addFromCatalog = (catalogId: string) => {
    const found = catalog.find((c) => c.id === catalogId);
    if (!found) return;
    setLines((prev) => [
      ...prev,
      {
        service_catalog_id: found.id,
        category: found.category,
        description: found.name,
        quantity: 1,
        unitPriceNaira: (found.unit_price_cents / 100).toFixed(2),
      },
    ]);
  };

  return (
    <div className="bg-white rounded-xl border border-slate-200 p-5 space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="font-semibold text-slate-900">Create New Invoice</h2>
        <button
          type="button"
          onClick={onClose}
          className="text-xs text-slate-500 hover:text-slate-700"
        >
          Cancel
        </button>
      </div>

      {error && (
        <div className="p-3 rounded-lg bg-red-50 border border-red-200 text-xs text-red-700">
          {error}
        </div>
      )}

      <div className="grid sm:grid-cols-2 gap-3">
        <div>
          <label className="block text-xs font-medium text-slate-700 mb-1">
            Patient *
          </label>
          <select
            value={patientChartId}
            onChange={(e) => setPatientChartId(e.target.value)}
            className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
          >
            <option value="">Select patient...</option>
            {(patientsQuery.data?.patients ?? []).map((p) => (
              <option key={p.id} value={p.id}>
                {p.full_name} ({p.mrn})
              </option>
            ))}
          </select>
        </div>

        <div>
          <label className="block text-xs font-medium text-slate-700 mb-1">
            Quick-add from Price Catalog
          </label>
          <select
            value=""
            onChange={(e) => {
              if (e.target.value) addFromCatalog(e.target.value);
            }}
            className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
          >
            <option value="">+ Add service from catalog...</option>
            {catalog.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name} ({formatMoney(c.unit_price_cents, c.currency)})
              </option>
            ))}
          </select>
        </div>
      </div>

      <div className="space-y-2">
        <div className="flex items-center justify-between">
          <span className="text-xs font-semibold text-slate-700 uppercase tracking-wide">
            Line Items
          </span>
          <button
            type="button"
            onClick={() =>
              setLines((prev) => [
                ...prev,
                {
                  category: "other",
                  description: "",
                  quantity: 1,
                  unitPriceNaira: "0",
                },
              ])
            }
            className="text-xs font-medium text-[#0f4c81] hover:underline"
          >
            + Add custom line
          </button>
        </div>

        {lines.map((line, idx) => (
          <div
            key={idx}
            className="grid grid-cols-12 gap-2 items-center bg-slate-50 p-2 rounded-lg"
          >
            <select
              value={line.category}
              onChange={(e) => {
                const val = e.target.value as BillingCategory;
                setLines((prev) =>
                  prev.map((l, i) => (i === idx ? { ...l, category: val } : l))
                );
              }}
              className="col-span-12 sm:col-span-3 rounded border border-slate-300 px-2 py-1.5 text-xs bg-white"
            >
              {Object.entries(CATEGORY_LABELS).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </select>
            <input
              type="text"
              placeholder="Description"
              value={line.description}
              onChange={(e) => {
                const val = e.target.value;
                setLines((prev) =>
                  prev.map((l, i) =>
                    i === idx ? { ...l, description: val } : l
                  )
                );
              }}
              className="col-span-12 sm:col-span-4 rounded border border-slate-300 px-2 py-1.5 text-xs bg-white"
            />
            <input
              type="number"
              min={1}
              value={line.quantity}
              onChange={(e) => {
                const val = Math.max(1, parseInt(e.target.value, 10) || 1);
                setLines((prev) =>
                  prev.map((l, i) => (i === idx ? { ...l, quantity: val } : l))
                );
              }}
              className="col-span-4 sm:col-span-2 rounded border border-slate-300 px-2 py-1.5 text-xs bg-white"
            />
            <input
              type="number"
              min={0}
              step="0.01"
              placeholder="Unit Price"
              value={line.unitPriceNaira}
              onChange={(e) => {
                const val = e.target.value;
                setLines((prev) =>
                  prev.map((l, i) =>
                    i === idx ? { ...l, unitPriceNaira: val } : l
                  )
                );
              }}
              className="col-span-6 sm:col-span-2 rounded border border-slate-300 px-2 py-1.5 text-xs bg-white"
            />
            <button
              type="button"
              onClick={() =>
                setLines((prev) => prev.filter((_, i) => i !== idx))
              }
              className="col-span-2 sm:col-span-1 text-slate-400 hover:text-red-600 flex justify-center"
              aria-label="Remove item"
            >
              <Trash2 className="w-4 h-4" />
            </button>
          </div>
        ))}
      </div>

      <div className="grid sm:grid-cols-3 gap-3">
        <div>
          <label className="block text-xs font-medium text-slate-700 mb-1">
            Payer Type
          </label>
          <select
            value={payerType}
            onChange={(e) => setPayerType(e.target.value as "self_pay" | "hmo")}
            className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm bg-white"
          >
            <option value="self_pay">Self-Pay</option>
            <option value="hmo">HMO / Insurance</option>
          </select>
        </div>
        <div>
          <label className="block text-xs font-medium text-slate-700 mb-1">
            Discount (NGN)
          </label>
          <input
            type="number"
            min={0}
            step="0.01"
            value={discountNaira}
            onChange={(e) => setDiscountNaira(e.target.value)}
            className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
          />
        </div>
        <div>
          <label className="block text-xs font-medium text-slate-700 mb-1">
            Notes
          </label>
          <input
            type="text"
            placeholder="Optional billing notes"
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
            className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
          />
        </div>
      </div>

      {payerType === "hmo" && (
        <div className="grid sm:grid-cols-3 gap-3 bg-sky-50/60 border border-sky-200 rounded-xl p-3">
          <div>
            <label className="block text-xs font-medium text-slate-700 mb-1">
              HMO Provider
            </label>
            <input
              type="text"
              placeholder="e.g. Hygeia HMO"
              value={hmoProvider}
              onChange={(e) => setHmoProvider(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm bg-white"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-slate-700 mb-1">
              Member / Enrollee ID
            </label>
            <input
              type="text"
              placeholder="e.g. HYG-99402"
              value={hmoMemberId}
              onChange={(e) => setHmoMemberId(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm bg-white"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-slate-700 mb-1">
              HMO Covered Amount (NGN)
            </label>
            <input
              type="number"
              min={0}
              step="0.01"
              value={hmoCoveredNaira}
              onChange={(e) => setHmoCoveredNaira(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm bg-white"
            />
          </div>
        </div>
      )}

      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3 pt-2 border-t border-slate-100">
        <label className="inline-flex items-center gap-2 text-xs text-slate-700">
          <input
            type="checkbox"
            checked={issueImmediately}
            onChange={(e) => setIssueImmediately(e.target.checked)}
            className="rounded border-slate-300"
          />
          Issue invoice immediately (visible to patient)
        </label>
        <button
          type="button"
          disabled={!patientChartId || lines.length === 0 || createMutation.isPending}
          onClick={() => createMutation.mutate()}
          className="px-4 py-2 rounded-lg bg-[#0f4c81] text-white text-sm font-medium hover:bg-[#0c3d68] disabled:opacity-50"
        >
          {createMutation.isPending ? "Creating..." : "Create Invoice"}
        </button>
      </div>
    </div>
  );
}

function InvoiceDetailView({
  hospitalId,
  invoice,
  catalog,
  onBack,
  onUpdated,
}: {
  hospitalId: string;
  invoice: Invoice;
  catalog: ReturnType<typeof billingApi.listCatalog> extends Promise<{
    items: infer T;
  }>
    ? T
    : never;
  onBack: () => void;
  onUpdated: () => void;
}) {
  const { showToast } = useToast();
  const [payAmountNaira, setPayAmountNaira] = useState(
    (invoice.balance_cents / 100).toFixed(2)
  );
  const [payMethod, setPayMethod] = useState<PaymentMethod>("cash");
  const [payRef, setPayRef] = useState("");
  const [payNotes, setPayNotes] = useState("");
  const [actionError, setActionError] = useState("");

  useEffect(() => {
    setPayAmountNaira((invoice.balance_cents / 100).toFixed(2));
  }, [invoice.balance_cents]);

  const issueMutation = useMutation({
    mutationFn: () => billingApi.issueInvoice(hospitalId, invoice.id),
    onSuccess: () => {
      showToast("Invoice issued to patient");
      onUpdated();
    },
    onError: (err) =>
      setActionError(err instanceof ApiError ? err.message : "Failed to issue"),
  });

  const voidMutation = useMutation({
    mutationFn: () => billingApi.voidInvoice(hospitalId, invoice.id),
    onSuccess: () => {
      showToast("Invoice voided", "info");
      onUpdated();
    },
    onError: (err) =>
      setActionError(err instanceof ApiError ? err.message : "Failed to void"),
  });

  const payMutation = useMutation({
    mutationFn: () =>
      billingApi.recordPayment(hospitalId, invoice.id, {
        amount_cents: Math.round((parseFloat(payAmountNaira) || 0) * 100),
        method: payMethod,
        reference: payRef,
        notes: payNotes,
      }),
    onSuccess: (res) => {
      setPayRef("");
      setPayNotes("");
      showToast(`Payment recorded (${res.payment.receipt_number})`);
      onUpdated();
    },
    onError: (err) =>
      setActionError(
        err instanceof ApiError ? err.message : "Failed to record payment"
      ),
  });

  const addItemMutation = useMutation({
    mutationFn: (catalogId: string) => {
      const found = catalog.find((c) => c.id === catalogId)!;
      return billingApi.addInvoiceItem(hospitalId, invoice.id, {
        service_catalog_id: found.id,
        category: found.category,
        description: found.name,
        quantity: 1,
        unit_price_cents: found.unit_price_cents,
      });
    },
    onSuccess: onUpdated,
  });

  const removeItemMutation = useMutation({
    mutationFn: (itemId: string) =>
      billingApi.removeInvoiceItem(hospitalId, invoice.id, itemId),
    onSuccess: onUpdated,
  });

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3 print:hidden">
        <button
          type="button"
          onClick={onBack}
          className="inline-flex items-center gap-1.5 text-sm font-medium text-slate-600 hover:text-slate-900"
        >
          <ArrowLeft className="w-4 h-4" />
          Back to Invoices
        </button>
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={() => window.print()}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-slate-300 bg-white text-xs font-medium text-slate-700 hover:bg-slate-50"
          >
            <Printer className="w-3.5 h-3.5" />
            Print / PDF
          </button>
          {invoice.status === "draft" && (
            <button
              type="button"
              onClick={() => issueMutation.mutate()}
              disabled={issueMutation.isPending}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[#0f4c81] text-white text-xs font-medium hover:bg-[#0c3d68]"
            >
              <Send className="w-3.5 h-3.5" />
              Issue Invoice
            </button>
          )}
          {invoice.status !== "void" && invoice.paid_cents === 0 && (
            <button
              type="button"
              onClick={() => voidMutation.mutate()}
              disabled={voidMutation.isPending}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-red-200 bg-red-50 text-red-700 text-xs font-medium hover:bg-red-100"
            >
              <Ban className="w-3.5 h-3.5" />
              Void
            </button>
          )}
        </div>
      </div>

      {actionError && (
        <div className="p-3 rounded-lg bg-red-50 border border-red-200 text-xs text-red-700 print:hidden">
          {actionError}
        </div>
      )}

      {/* Printable Invoice & Receipt Card */}
      <div className="bg-white rounded-xl border border-slate-200 p-6 space-y-6">
        <div className="flex flex-col sm:flex-row sm:items-start sm:justify-between gap-4 border-b border-slate-200 pb-4">
          <div>
            <p className="font-mono text-sm font-bold text-[#0f4c81]">
              {invoice.invoice_number}
            </p>
            <h2 className="text-lg font-bold text-slate-900 mt-0.5">
              {invoice.patient_name}
            </h2>
            <p className="text-xs text-slate-500">MRN: {invoice.patient_mrn}</p>
          </div>
          <div className="sm:text-right space-y-1">
            <span
              className={`inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-semibold border ${
                INVOICE_STATUS_STYLES[invoice.status]
              }`}
            >
              {INVOICE_STATUS_LABELS[invoice.status]}
            </span>
            <p className="text-xs text-slate-500">
              Created: {new Date(invoice.created_at).toLocaleString()}
            </p>
          </div>
        </div>

        {/* Line items */}
        <div className="space-y-3">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-semibold text-slate-800">
              Billable Items
            </h3>
            {invoice.status === "draft" && (
              <select
                value=""
                onChange={(e) => {
                  if (e.target.value) addItemMutation.mutate(e.target.value);
                }}
                className="rounded border border-slate-300 px-2.5 py-1 text-xs print:hidden"
              >
                <option value="">+ Add from catalog...</option>
                {catalog.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name} ({formatMoney(c.unit_price_cents, c.currency)})
                  </option>
                ))}
              </select>
            )}
          </div>

          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-slate-200 text-left text-xs text-slate-500">
                  <th className="py-2 pr-3">Category</th>
                  <th className="py-2 pr-3">Description</th>
                  <th className="py-2 pr-3 text-right">Qty</th>
                  <th className="py-2 pr-3 text-right">Unit Price</th>
                  <th className="py-2 text-right">Total</th>
                  {invoice.status === "draft" && (
                    <th className="py-2 pl-2 print:hidden" />
                  )}
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {invoice.items.map((it) => (
                  <tr key={it.id}>
                    <td className="py-2.5 pr-3 text-xs text-slate-500">
                      {CATEGORY_LABELS[it.category]}
                    </td>
                    <td className="py-2.5 pr-3 font-medium text-slate-900">
                      {it.description}
                    </td>
                    <td className="py-2.5 pr-3 text-right">{it.quantity}</td>
                    <td className="py-2.5 pr-3 text-right">
                      {formatMoney(it.unit_price_cents, invoice.currency)}
                    </td>
                    <td className="py-2.5 text-right font-semibold">
                      {formatMoney(it.line_total_cents, invoice.currency)}
                    </td>
                    {invoice.status === "draft" && (
                      <td className="py-2.5 pl-2 text-right print:hidden">
                        <button
                          type="button"
                          onClick={() => removeItemMutation.mutate(it.id)}
                          className="text-slate-400 hover:text-red-600"
                          aria-label="Remove item"
                        >
                          <Trash2 className="w-3.5 h-3.5" />
                        </button>
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>

        {/* Totals */}
        <div className="flex justify-end border-t border-slate-200 pt-4">
          <div className="w-full sm:w-64 space-y-1.5 text-sm">
            <div className="flex justify-between text-slate-600">
              <span>Subtotal</span>
              <span>{formatMoney(invoice.subtotal_cents, invoice.currency)}</span>
            </div>
            {invoice.discount_cents > 0 && (
              <div className="flex justify-between text-slate-600">
                <span>Discount</span>
                <span>
                  -{formatMoney(invoice.discount_cents, invoice.currency)}
                </span>
              </div>
            )}
            <div className="flex justify-between font-bold text-slate-900 text-base border-t border-slate-200 pt-1.5">
              <span>Total</span>
              <span>{formatMoney(invoice.total_cents, invoice.currency)}</span>
            </div>
            <div className="flex justify-between text-emerald-700 font-medium">
              <span>Paid</span>
              <span>{formatMoney(invoice.paid_cents, invoice.currency)}</span>
            </div>
            <div className="flex justify-between font-bold text-[#0f4c81]">
              <span>Balance Due</span>
              <span>{formatMoney(invoice.balance_cents, invoice.currency)}</span>
            </div>
          </div>
        </div>

        {/* Payment History */}
        {invoice.payments.length > 0 && (
          <div className="border-t border-slate-200 pt-4 space-y-2">
            <h3 className="text-sm font-semibold text-slate-800 flex items-center gap-1.5">
              <Receipt className="w-4 h-4 text-[#0f766e]" />
              Payment Receipts
            </h3>
            <div className="divide-y divide-slate-100">
              {invoice.payments.map((p) => (
                <div
                  key={p.id}
                  className="py-2 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-1 text-xs"
                >
                  <div>
                    <span className="font-mono font-semibold text-[#0f766e]">
                      {p.receipt_number}
                    </span>{" "}
                    • {PAYMENT_METHOD_LABELS[p.method]}
                    {p.reference && ` (Ref: ${p.reference})`}
                    <span className="text-slate-500">
                      {" "}
                      • Received by {p.received_by_name}
                    </span>
                  </div>
                  <div className="font-semibold text-slate-900">
                    {formatMoney(p.amount_cents, invoice.currency)} •{" "}
                    <span className="font-normal text-slate-500">
                      {new Date(p.paid_at).toLocaleString()}
                    </span>
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>

      {/* Record Payment Form */}
      {invoice.status !== "paid" &&
        invoice.status !== "void" &&
        invoice.balance_cents > 0 && (
          <div className="bg-white rounded-xl border border-slate-200 p-5 space-y-4 print:hidden">
            <h3 className="text-sm font-semibold text-slate-900 flex items-center gap-2">
              <CreditCard className="w-4 h-4 text-[#0f4c81]" />
              Record Payment
            </h3>
            <div className="grid sm:grid-cols-4 gap-3">
              <div>
                <label className="block text-xs font-medium text-slate-700 mb-1">
                  Amount ({invoice.currency})
                </label>
                <input
                  type="number"
                  min={0.01}
                  step="0.01"
                  value={payAmountNaira}
                  onChange={(e) => setPayAmountNaira(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-700 mb-1">
                  Method
                </label>
                <select
                  value={payMethod}
                  onChange={(e) =>
                    setPayMethod(e.target.value as PaymentMethod)
                  }
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                >
                  {Object.entries(PAYMENT_METHOD_LABELS).map(([k, v]) => (
                    <option key={k} value={k}>
                      {v}
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-700 mb-1">
                  Reference / HMO ID
                </label>
                <input
                  type="text"
                  placeholder="Optional reference"
                  value={payRef}
                  onChange={(e) => setPayRef(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                />
              </div>
              <div className="flex items-end">
                <button
                  type="button"
                  onClick={() => payMutation.mutate()}
                  disabled={payMutation.isPending}
                  className="w-full inline-flex items-center justify-center gap-1.5 px-4 py-2 rounded-lg bg-[#0f766e] text-white text-sm font-medium hover:bg-[#0d645d] disabled:opacity-50"
                >
                  <CheckCircle2 className="w-4 h-4" />
                  {payMutation.isPending ? "Saving..." : "Collect Payment"}
                </button>
              </div>
            </div>
          </div>
        )}
    </div>
  );
}

function ServiceCatalogTab({
  hospitalId,
  isAdmin,
  items,
  isLoading,
  onUpdated,
}: {
  hospitalId: string;
  isAdmin: boolean;
  items: ReturnType<typeof billingApi.listCatalog> extends Promise<{
    items: infer T;
  }>
    ? T
    : never;
  isLoading: boolean;
  onUpdated: () => void;
}) {
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [category, setCategory] = useState<BillingCategory>("consultation");
  const [priceNaira, setPriceNaira] = useState("");
  const [error, setError] = useState("");

  const createMutation = useMutation({
    mutationFn: () =>
      billingApi.createCatalogItem(hospitalId, {
        code,
        name,
        category,
        unit_price_cents: Math.round((parseFloat(priceNaira) || 0) * 100),
      }),
    onSuccess: () => {
      setCode("");
      setName("");
      setPriceNaira("");
      setError("");
      onUpdated();
    },
    onError: (err) =>
      setError(
        err instanceof ApiError ? err.message : "Failed to add catalog item"
      ),
  });

  const toggleMutation = useMutation({
    mutationFn: (it: { id: string; is_active: boolean }) =>
      billingApi.updateCatalogItem(hospitalId, it.id, {
        is_active: !it.is_active,
      }),
    onSuccess: onUpdated,
  });

  return (
    <div className="space-y-4">
      {isAdmin && (
        <div className="bg-white rounded-xl border border-slate-200 p-5 space-y-3">
          <h2 className="text-sm font-semibold text-slate-900 flex items-center gap-1.5">
            <Tag className="w-4 h-4 text-[#0f4c81]" />
            Add Service to Price Catalog
          </h2>
          {error && (
            <div className="p-2.5 rounded-lg bg-red-50 border border-red-200 text-xs text-red-700">
              {error}
            </div>
          )}
          <div className="grid sm:grid-cols-5 gap-2.5">
            <input
              type="text"
              placeholder="Code (e.g. LAB-CBC)"
              value={code}
              onChange={(e) => setCode(e.target.value)}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <input
              type="text"
              placeholder="Service name *"
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="sm:col-span-2 rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <select
              value={category}
              onChange={(e) => setCategory(e.target.value as BillingCategory)}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
            >
              {Object.entries(CATEGORY_LABELS).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </select>
            <div className="flex gap-2">
              <input
                type="number"
                min={0}
                step="0.01"
                placeholder="Price (NGN)"
                value={priceNaira}
                onChange={(e) => setPriceNaira(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              />
              <button
                type="button"
                disabled={!name.trim() || createMutation.isPending}
                onClick={() => createMutation.mutate()}
                className="px-3 py-2 rounded-lg bg-[#0f4c81] text-white text-xs font-semibold hover:bg-[#0c3d68] disabled:opacity-50"
              >
                Add
              </button>
            </div>
          </div>
        </div>
      )}

      <div className="bg-white rounded-xl border border-slate-200 overflow-hidden">
        {isLoading ? (
          <div className="p-6 text-center text-sm text-slate-500">
            Loading catalog...
          </div>
        ) : items.length === 0 ? (
          <div className="p-6 text-center text-sm text-slate-500">
            No services in the price catalog yet.
          </div>
        ) : (
          <table className="w-full text-sm">
            <thead className="bg-slate-50 border-b border-slate-200 text-xs text-slate-500 text-left">
              <tr>
                <th className="py-2.5 px-4">Code</th>
                <th className="py-2.5 px-4">Service Name</th>
                <th className="py-2.5 px-4">Category</th>
                <th className="py-2.5 px-4 text-right">Price</th>
                {isAdmin && <th className="py-2.5 px-4 text-right">Status</th>}
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {items.map((it) => (
                <tr key={it.id} className={!it.is_active ? "opacity-50" : ""}>
                  <td className="py-2.5 px-4 font-mono text-xs text-slate-500">
                    {it.code || "—"}
                  </td>
                  <td className="py-2.5 px-4 font-medium text-slate-900">
                    {it.name}
                  </td>
                  <td className="py-2.5 px-4 text-xs text-slate-600">
                    {CATEGORY_LABELS[it.category]}
                  </td>
                  <td className="py-2.5 px-4 text-right font-semibold">
                    {formatMoney(it.unit_price_cents, it.currency)}
                  </td>
                  {isAdmin && (
                    <td className="py-2.5 px-4 text-right">
                      <button
                        type="button"
                        onClick={() => toggleMutation.mutate(it)}
                        className="text-xs font-medium text-[#0f4c81] hover:underline"
                      >
                        {it.is_active ? "Disable" : "Enable"}
                      </button>
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}

function HMOClaimsTab({
  hospitalId,
  onSelectInvoice,
}: {
  hospitalId: string;
  onSelectInvoice: (id: string) => void;
}) {
  const claimsQuery = useQuery({
    queryKey: ["staff", hospitalId, "billing", "hmo-claims"],
    queryFn: () => billingApi.listHMOClaims(hospitalId),
  });

  const claims = claimsQuery.data?.claims ?? [];
  const totalClaimed = claimsQuery.data?.total_claimed_cents ?? 0;

  return (
    <div className="space-y-4">
      <div className="bg-white rounded-xl border border-slate-200 p-5 flex items-center justify-between">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wide text-slate-500">
            Total HMO Claimable
          </p>
          <p className="text-2xl font-bold text-[#0b3b66] mt-1">
            {formatMoney(totalClaimed, "NGN")}
          </p>
        </div>
        <span className="text-xs text-slate-500">
          {claims.length} HMO invoice{claims.length === 1 ? "" : "s"}
        </span>
      </div>

      {claimsQuery.isLoading ? (
        <div className="bg-white rounded-xl border border-slate-200 p-8 text-center text-sm text-slate-500">
          Loading HMO claims...
        </div>
      ) : claims.length === 0 ? (
        <div className="bg-white rounded-xl border border-slate-200 p-8 text-center text-sm text-slate-500">
          No HMO / insurance invoices yet. Select <strong>HMO / Insurance</strong>{" "}
          when creating an invoice.
        </div>
      ) : (
        <div className="grid gap-3">
          {claims.map((c) => (
            <button
              key={c.id}
              type="button"
              onClick={() => onSelectInvoice(c.id)}
              className="w-full text-left bg-white rounded-xl border border-slate-200 p-4 hover:border-[#0b3b66] transition flex flex-col sm:flex-row sm:items-center justify-between gap-2"
            >
              <div>
                <p className="font-mono text-xs font-semibold text-[#0b3b66]">
                  {c.invoice_number} • {c.hmo_provider || "HMO"} (
                  {c.hmo_member_id || "No ID"})
                </p>
                <p className="font-semibold text-slate-900 mt-0.5">
                  {c.patient_name}{" "}
                  <span className="text-xs font-normal text-slate-500">
                    ({c.patient_mrn})
                  </span>
                </p>
              </div>
              <div className="sm:text-right">
                <p className="text-sm font-bold text-[#0d7a6f]">
                  HMO Covered: {formatMoney(c.hmo_covered_cents ?? 0, c.currency)}
                </p>
                <p className="text-xs text-slate-500">
                  Total Bill: {formatMoney(c.total_cents, c.currency)}
                </p>
              </div>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
