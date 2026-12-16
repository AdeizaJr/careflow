import { useEffect, useState, type FormEvent } from "react";
import { useSearchParams } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  CalendarDays,
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  Clock,
  Plus,
  Search,
  Trash2,
  UserPlus,
  XCircle,
} from "lucide-react";
import {
  ApiError,
  appointmentApi,
  hospitalApi,
  type AppointmentItem,
  type AppointmentStatus,
  type TimeSlot,
} from "../api/client";
import { useAuth } from "../features/auth/AuthContext";

const DAYS = [
  "Sunday",
  "Monday",
  "Tuesday",
  "Wednesday",
  "Thursday",
  "Friday",
  "Saturday",
];

const STATUS_BADGE: Record<AppointmentStatus, { label: string; cls: string }> =
  {
    scheduled: {
      label: "Scheduled",
      cls: "bg-sky-50 text-[#0f4c81] border-sky-200",
    },
    checked_in: {
      label: "Checked In",
      cls: "bg-amber-50 text-amber-800 border-amber-200",
    },
    in_progress: {
      label: "In Progress",
      cls: "bg-teal-50 text-[#0f766e] border-teal-200",
    },
    completed: {
      label: "Completed",
      cls: "bg-emerald-50 text-emerald-800 border-emerald-200",
    },
    cancelled: {
      label: "Cancelled",
      cls: "bg-red-50 text-red-700 border-red-200",
    },
    no_show: {
      label: "No Show",
      cls: "bg-slate-100 text-slate-600 border-slate-200",
    },
  };

function localDateISO(offsetDays = 0): string {
  const d = new Date();
  d.setDate(d.getDate() + offsetDays);
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}

function shiftDateISO(iso: string, delta: number): string {
  const [y, m, d] = iso.split("-").map(Number);
  const dt = new Date(y, m - 1, d + delta);
  return `${dt.getFullYear()}-${String(dt.getMonth() + 1).padStart(2, "0")}-${String(dt.getDate()).padStart(2, "0")}`;
}

function formatApptDateTime(iso: string, tz?: string): string {
  try {
    return new Intl.DateTimeFormat(undefined, {
      weekday: "short",
      month: "short",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit",
      timeZone: tz || undefined,
    }).format(new Date(iso));
  } catch {
    return new Date(iso).toLocaleString();
  }
}

function formatApptTime(iso: string, tz?: string): string {
  try {
    return new Intl.DateTimeFormat(undefined, {
      hour: "2-digit",
      minute: "2-digit",
      timeZone: tz || undefined,
    }).format(new Date(iso));
  } catch {
    return new Date(iso).toLocaleTimeString([], {
      hour: "2-digit",
      minute: "2-digit",
    });
  }
}

export function AppointmentsPage() {
  const { workspace, activeHospitalId } = useAuth();

  if (workspace === "staff" && activeHospitalId) {
    return <StaffAppointmentsView hospitalId={activeHospitalId} />;
  }
  return <PatientAppointmentsView />;
}

// ---------------------------------------------------------------------------
// 1. PATIENT PORTAL APPOINTMENTS VIEW
// ---------------------------------------------------------------------------

function PatientAppointmentsView() {
  const qc = useQueryClient();
  const [searchParams] = useSearchParams();
  const initialHospitalId = searchParams.get("hospital") ?? "";
  const [selectedHospitalId, setSelectedHospitalId] = useState(initialHospitalId);
  const [selectedDoctorId, setSelectedDoctorId] = useState("");
  const [selectedDate, setSelectedDate] = useState(() => localDateISO(1));
  const [selectedSlot, setSelectedSlot] = useState<TimeSlot | null>(null);
  const [reason, setReason] = useState("");
  const [feedback, setFeedback] = useState<{
    type: "ok" | "err";
    text: string;
  } | null>(null);

  const hospitalsQuery = useQuery({
    queryKey: ["hospitals", "public"],
    queryFn: hospitalApi.listPublic,
  });

  const hospitals = hospitalsQuery.data?.hospitals ?? [];

  useEffect(() => {
    if (
      hospitals.length > 0 &&
      !hospitals.some((h) => h.id === selectedHospitalId)
    ) {
      setSelectedHospitalId(hospitals[0].id);
    }
  }, [hospitals, selectedHospitalId]);

  const optionsQuery = useQuery({
    queryKey: ["hospital", selectedHospitalId, "booking-options"],
    queryFn: () => hospitalApi.bookingOptions(selectedHospitalId),
    enabled: Boolean(selectedHospitalId),
  });

  const doctors = optionsQuery.data?.doctors ?? [];

  useEffect(() => {
    if (
      doctors.length > 0 &&
      !doctors.some((d) => d.id === selectedDoctorId)
    ) {
      setSelectedDoctorId(doctors[0].id);
      setSelectedSlot(null);
    } else if (doctors.length === 0) {
      setSelectedDoctorId("");
      setSelectedSlot(null);
    }
  }, [doctors, selectedDoctorId]);

  const slotsQuery = useQuery({
    queryKey: ["slots", selectedHospitalId, selectedDoctorId, selectedDate],
    queryFn: () =>
      hospitalApi.doctorSlots(
        selectedHospitalId,
        selectedDoctorId,
        selectedDate
      ),
    enabled: Boolean(selectedHospitalId && selectedDoctorId && selectedDate),
  });

  const myAppointmentsQuery = useQuery({
    queryKey: ["patient", "appointments"],
    queryFn: appointmentApi.listMine,
  });

  const bookMutation = useMutation({
    mutationFn: appointmentApi.bookAsPatient,
    onSuccess: () => {
      setFeedback({
        type: "ok",
        text: "Appointment booked! Your slot is confirmed.",
      });
      setSelectedSlot(null);
      setReason("");
      qc.invalidateQueries({ queryKey: ["patient", "appointments"] });
      qc.invalidateQueries({
        queryKey: ["slots", selectedHospitalId, selectedDoctorId, selectedDate],
      });
    },
    onError: (err) => {
      setFeedback({
        type: "err",
        text:
          err instanceof ApiError
            ? err.message
            : "Could not complete booking. Please try again.",
      });
    },
  });

  const cancelMutation = useMutation({
    mutationFn: (id: string) =>
      appointmentApi.cancelAsPatient(id, "Cancelled by patient"),
    onSuccess: () => {
      setFeedback({ type: "ok", text: "Appointment cancelled." });
      qc.invalidateQueries({ queryKey: ["patient", "appointments"] });
      qc.invalidateQueries({ queryKey: ["slots"] });
    },
    onError: (err) => {
      setFeedback({
        type: "err",
        text:
          err instanceof ApiError
            ? err.message
            : "Could not cancel appointment.",
      });
    },
  });

  const handleBook = (e: FormEvent) => {
    e.preventDefault();
    if (!selectedHospitalId || !selectedDoctorId || !selectedSlot) return;
    setFeedback(null);
    bookMutation.mutate({
      hospital_id: selectedHospitalId,
      doctor_user_id: selectedDoctorId,
      scheduled_start: selectedSlot.start,
      reason_for_visit: reason,
    });
  };

  const slots = slotsQuery.data?.slots ?? [];
  const appointments = myAppointmentsQuery.data?.appointments ?? [];

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl sm:text-2xl font-bold text-slate-900">
          Appointments
        </h1>
        <p className="text-sm text-slate-600 mt-0.5">
          Pick a hospital, doctor, date, and open time slot from any device.
        </p>
      </div>

      {/* Booking Card */}
      <form
        onSubmit={handleBook}
        className="bg-white rounded-2xl border border-slate-200 p-4 sm:p-6 space-y-5 shadow-2xs"
      >
        <div className="flex items-center gap-2">
          <CalendarDays className="w-5 h-5 text-[#0f4c81]" />
          <h2 className="font-semibold text-slate-900">
            Book a New Appointment
          </h2>
        </div>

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

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <label
              htmlFor="pt-hospital"
              className="block text-sm font-medium text-slate-700 mb-1"
            >
              Hospital / Clinic
            </label>
            <select
              id="pt-hospital"
              value={selectedHospitalId}
              onChange={(e) => {
                setSelectedHospitalId(e.target.value);
                setSelectedSlot(null);
              }}
              className="w-full min-h-[44px] px-3 rounded-xl border border-slate-300 bg-white text-slate-900 focus:outline-none focus:ring-2 focus:ring-[#0f4c81]"
            >
              {hospitals.map((h) => (
                <option key={h.id} value={h.id}>
                  {h.name}
                </option>
              ))}
            </select>
          </div>

          <div>
            <label
              htmlFor="pt-doctor"
              className="block text-sm font-medium text-slate-700 mb-1"
            >
              Doctor
            </label>
            <select
              id="pt-doctor"
              value={selectedDoctorId}
              onChange={(e) => {
                setSelectedDoctorId(e.target.value);
                setSelectedSlot(null);
              }}
              className="w-full min-h-[44px] px-3 rounded-xl border border-slate-300 bg-white text-slate-900 focus:outline-none focus:ring-2 focus:ring-[#0f4c81]"
            >
              {doctors.length === 0 && (
                <option value="">No doctors available</option>
              )}
              {doctors.map((d) => (
                <option key={d.id} value={d.id}>
                  {d.full_name}
                  {d.department_name ? ` — ${d.department_name}` : ""}
                </option>
              ))}
            </select>
          </div>
        </div>

        {/* Date Picker + Quick Mobile Chips */}
        <div>
          <label
            htmlFor="pt-date"
            className="block text-sm font-medium text-slate-700 mb-1"
          >
            Appointment Date
          </label>
          <div className="flex flex-wrap items-center gap-2">
            <input
              id="pt-date"
              type="date"
              min={localDateISO(0)}
              value={selectedDate}
              onChange={(e) => {
                setSelectedDate(e.target.value);
                setSelectedSlot(null);
              }}
              className="min-h-[44px] px-3.5 rounded-xl border border-slate-300 bg-white text-slate-900 focus:outline-none focus:ring-2 focus:ring-[#0f4c81]"
            />
            <button
              type="button"
              onClick={() => {
                setSelectedDate(localDateISO(0));
                setSelectedSlot(null);
              }}
              className="min-h-[44px] px-3.5 rounded-xl border border-slate-200 bg-slate-50 text-xs font-semibold text-slate-700 hover:bg-slate-100"
            >
              Today
            </button>
            <button
              type="button"
              onClick={() => {
                setSelectedDate(localDateISO(1));
                setSelectedSlot(null);
              }}
              className="min-h-[44px] px-3.5 rounded-xl border border-slate-200 bg-slate-50 text-xs font-semibold text-slate-700 hover:bg-slate-100"
            >
              Tomorrow
            </button>
          </div>
        </div>

        {/* Time Slot Grid */}
        <div>
          <div className="flex items-center justify-between mb-2">
            <span className="text-sm font-medium text-slate-700 flex items-center gap-1.5">
              <Clock className="w-4 h-4 text-[#0f766e]" />
              Available Time Slots
              {slotsQuery.data?.timezone && (
                <span className="text-xs font-normal text-slate-500">
                  ({slotsQuery.data.timezone})
                </span>
              )}
            </span>
          </div>

          {slotsQuery.isLoading ? (
            <p className="text-sm text-slate-500 py-3">Checking slots...</p>
          ) : slots.length === 0 ? (
            <div className="rounded-xl bg-slate-50 border border-dashed border-slate-300 p-4 text-sm text-slate-600">
              No clinic hours scheduled for this doctor on the selected date.
              Try another date.
            </div>
          ) : (
            <div className="grid grid-cols-3 sm:grid-cols-5 md:grid-cols-6 gap-2">
              {slots.map((slot) => {
                const isSelected = selectedSlot?.start === slot.start;
                return (
                  <button
                    key={slot.start}
                    type="button"
                    disabled={!slot.available}
                    onClick={() => setSelectedSlot(slot)}
                    className={`min-h-[44px] px-2 rounded-xl text-sm font-semibold border transition ${
                      !slot.available
                        ? "bg-slate-100 text-slate-400 border-slate-200 line-through cursor-not-allowed"
                        : isSelected
                          ? "bg-[#0f4c81] text-white border-[#0f4c81] shadow-xs"
                          : "bg-white text-slate-800 border-slate-300 hover:border-[#0f4c81]"
                    }`}
                  >
                    {slot.label}
                  </button>
                );
              })}
            </div>
          )}
        </div>

        {/* Optional Reason */}
        <div>
          <label
            htmlFor="pt-reason"
            className="block text-sm font-medium text-slate-700 mb-1"
          >
            Reason for visit{" "}
            <span className="font-normal text-slate-400">(optional)</span>
          </label>
          <input
            id="pt-reason"
            type="text"
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            placeholder="e.g. Fever checkup, blood pressure follow-up"
            className="w-full min-h-[44px] px-3.5 rounded-xl border border-slate-300 bg-white text-slate-900 focus:outline-none focus:ring-2 focus:ring-[#0f4c81]"
          />
        </div>

        <button
          type="submit"
          disabled={!selectedSlot || bookMutation.isPending}
          className="w-full sm:w-auto min-h-[48px] px-6 rounded-xl bg-[#0f4c81] text-white font-semibold text-base hover:bg-[#0b3962] disabled:opacity-50 transition"
        >
          {bookMutation.isPending
            ? "Booking..."
            : selectedSlot
              ? `Confirm ${selectedSlot.label} Appointment`
              : "Select a Time Slot to Book"}
        </button>
      </form>

      {/* My Appointments List */}
      <section className="space-y-3">
        <h2 className="font-semibold text-slate-900 text-base">
          My Appointments
        </h2>

        {myAppointmentsQuery.isLoading ? (
          <p className="text-sm text-slate-500">Loading your appointments...</p>
        ) : appointments.length === 0 ? (
          <div className="bg-white rounded-2xl border border-slate-200 p-6 text-sm text-slate-600">
            You don&apos;t have any appointments yet. Use the form above to book
            your first visit.
          </div>
        ) : (
          <div className="space-y-3">
            {appointments.map((appt) => {
              const badge = STATUS_BADGE[appt.status];
              return (
                <div
                  key={appt.id}
                  className="bg-white rounded-2xl border border-slate-200 p-4 sm:p-5 flex flex-col sm:flex-row sm:items-center justify-between gap-3"
                >
                  <div className="space-y-1 min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <span
                        className={`px-2.5 py-0.5 rounded-full text-xs font-semibold border ${badge.cls}`}
                      >
                        {badge.label}
                      </span>
                      <span className="text-sm font-semibold text-slate-900">
                        {formatApptDateTime(
                          appt.scheduled_start,
                          appt.hospital_timezone
                        )}
                      </span>
                    </div>
                    <p className="text-sm font-medium text-[#0f4c81]">
                      {appt.hospital_name} • {appt.doctor_name}
                      {appt.department_name ? ` (${appt.department_name})` : ""}
                    </p>
                    {appt.reason_for_visit && (
                      <p className="text-xs text-slate-600">
                        {appt.reason_for_visit}
                      </p>
                    )}
                    <p className="text-[11px] text-slate-400">
                      Hospital MRN: {appt.patient_mrn}
                    </p>
                  </div>

                  {appt.status === "scheduled" && (
                    <button
                      type="button"
                      disabled={cancelMutation.isPending}
                      onClick={() => cancelMutation.mutate(appt.id)}
                      className="min-h-[42px] px-4 rounded-xl border border-red-200 text-red-700 text-xs font-semibold hover:bg-red-50 transition self-start sm:self-center"
                    >
                      Cancel
                    </button>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </section>
    </div>
  );
}

// ---------------------------------------------------------------------------
// 2. HOSPITAL STAFF APPOINTMENTS & SCHEDULES VIEW
// ---------------------------------------------------------------------------

type StaffTab = "queue" | "book" | "schedules";

function StaffAppointmentsView({ hospitalId }: { hospitalId: string }) {
  const { user } = useAuth();
  const [tab, setTab] = useState<StaffTab>("queue");

  const roles =
    user?.memberships
      .filter((m) => m.hospital_id === hospitalId)
      .map((m) => m.role) ?? [];
  const canAccessAppointments = roles.some((r) =>
    ["hospital_admin", "receptionist", "nurse", "doctor"].includes(r)
  );
  const canManageSchedules = roles.some((r) =>
    ["hospital_admin", "receptionist", "doctor"].includes(r)
  );
  const canManageAnyDoctorSchedule = roles.some((r) =>
    ["hospital_admin", "receptionist"].includes(r)
  );

  if (!canAccessAppointments) {
    return (
      <div className="bg-white rounded-2xl border border-slate-200 p-6 text-sm text-slate-600">
        Appointments &amp; Schedules access requires Receptionist, Nurse,
        Doctor, or Hospital Admin role.
      </div>
    );
  }

  const tabs: { id: StaffTab; label: string }[] = [
    { id: "queue", label: "Daily Queue" },
    { id: "book", label: "Book Patient" },
    ...(canManageSchedules ? [{ id: "schedules" as const, label: "Schedules" }] : []),
  ];

  return (
    <div className="space-y-5">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <h1 className="text-xl sm:text-2xl font-bold text-slate-900">
            Appointments &amp; Schedules
          </h1>
          <p className="text-sm text-slate-600">
            Manage daily check-ins, walk-in bookings, and doctor availability.
          </p>
        </div>

        {/* Mobile-friendly Segmented Tab Control */}
        <div
          className={`grid p-1 rounded-xl bg-slate-200/70 text-xs sm:text-sm font-semibold ${
            tabs.length === 3 ? "grid-cols-3" : "grid-cols-2"
          }`}
        >
          {tabs.map(({ id, label }) => (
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

      {tab === "queue" && <StaffDailyQueue hospitalId={hospitalId} />}
      {tab === "book" && (
        <StaffBookForPatient
          hospitalId={hospitalId}
          onBooked={() => setTab("queue")}
        />
      )}
      {tab === "schedules" && canManageSchedules && (
        <StaffDoctorSchedules
          hospitalId={hospitalId}
          currentUserId={user?.id ?? ""}
          canManageAny={canManageAnyDoctorSchedule}
        />
      )}
    </div>
  );
}

function StaffDailyQueue({ hospitalId }: { hospitalId: string }) {
  const qc = useQueryClient();
  const [date, setDate] = useState(() => localDateISO(0));
  const [statusFilter, setStatusFilter] = useState("");
  const [actionError, setActionError] = useState<string | null>(null);

  const queueQuery = useQuery({
    queryKey: ["staff", hospitalId, "appointments", date, statusFilter],
    queryFn: () =>
      appointmentApi.listDailyQueue(hospitalId, date, statusFilter),
  });

  const statusMutation = useMutation({
    mutationFn: ({
      id,
      status,
    }: {
      id: string;
      status: AppointmentStatus;
    }) => appointmentApi.updateStatus(hospitalId, id, status),
    onSuccess: () => {
      setActionError(null);
      qc.invalidateQueries({
        queryKey: ["staff", hospitalId, "appointments"],
      });
      qc.invalidateQueries({ queryKey: ["hospital", hospitalId, "overview"] });
    },
    onError: (err) => {
      setActionError(
        err instanceof ApiError ? err.message : "Could not update status."
      );
    },
  });

  const items = queueQuery.data?.appointments ?? [];

  return (
    <div className="space-y-4">
      {/* Date Nav + Status Filter */}
      <div className="bg-white rounded-2xl border border-slate-200 p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <button
            type="button"
            aria-label="Previous day"
            onClick={() => setDate((d) => shiftDateISO(d, -1))}
            className="min-h-[42px] min-w-[42px] flex items-center justify-center rounded-xl border border-slate-200 hover:bg-slate-50"
          >
            <ChevronLeft className="w-4 h-4" />
          </button>
          <input
            type="date"
            value={date}
            onChange={(e) => setDate(e.target.value)}
            className="min-h-[42px] px-3 rounded-xl border border-slate-300 text-sm font-medium"
          />
          <button
            type="button"
            aria-label="Next day"
            onClick={() => setDate((d) => shiftDateISO(d, 1))}
            className="min-h-[42px] min-w-[42px] flex items-center justify-center rounded-xl border border-slate-200 hover:bg-slate-50"
          >
            <ChevronRight className="w-4 h-4" />
          </button>
          <button
            type="button"
            onClick={() => setDate(localDateISO(0))}
            className="min-h-[42px] px-3 rounded-xl bg-slate-100 text-xs font-semibold text-slate-700 hover:bg-slate-200"
          >
            Today
          </button>
          <button
            type="button"
            onClick={() => setDate(localDateISO(1))}
            className="min-h-[42px] px-3 rounded-xl bg-slate-100 text-xs font-semibold text-slate-700 hover:bg-slate-200"
          >
            Tomorrow
          </button>
        </div>

        <select
          aria-label="Filter by status"
          value={statusFilter}
          onChange={(e) => setStatusFilter(e.target.value)}
          className="min-h-[42px] px-3 rounded-xl border border-slate-300 bg-white text-sm"
        >
          <option value="">All statuses</option>
          <option value="scheduled">Scheduled</option>
          <option value="checked_in">Checked In</option>
          <option value="in_progress">In Progress</option>
          <option value="completed">Completed</option>
          <option value="cancelled">Cancelled</option>
          <option value="no_show">No Show</option>
        </select>
      </div>

      {actionError && (
        <div
          role="alert"
          className="rounded-xl bg-red-50 border border-red-200 px-4 py-3 text-sm text-red-700"
        >
          {actionError}
        </div>
      )}

      {queueQuery.isLoading ? (
        <p className="text-sm text-slate-500">Loading daily queue...</p>
      ) : queueQuery.isError ? (
        <div
          role="alert"
          className="rounded-2xl bg-red-50 border border-red-200 p-4 text-sm text-red-700"
        >
          {queueQuery.error instanceof ApiError
            ? queueQuery.error.message
            : "Unable to load daily queue."}
        </div>
      ) : items.length === 0 ? (
        <div className="bg-white rounded-2xl border border-dashed border-slate-300 p-8 text-center text-sm text-slate-600">
          No appointments scheduled for <strong>{date}</strong>. Switch dates or
          use <strong>Book Patient</strong> to add a visit.
        </div>
      ) : (
        <div className="space-y-3">
          {items.map((appt) => (
            <QueueCard
              key={appt.id}
              appt={appt}
              busy={statusMutation.isPending}
              onTransition={(status) =>
                statusMutation.mutate({ id: appt.id, status })
              }
            />
          ))}
        </div>
      )}
    </div>
  );
}

function QueueCard({
  appt,
  busy,
  onTransition,
}: {
  appt: AppointmentItem;
  busy: boolean;
  onTransition: (status: AppointmentStatus) => void;
}) {
  const badge = STATUS_BADGE[appt.status];
  return (
    <div className="bg-white rounded-2xl border border-slate-200 p-4 sm:p-5 flex flex-col lg:flex-row lg:items-center justify-between gap-4">
      <div className="flex items-start gap-3.5 min-w-0">
        <div className="px-3 py-2 rounded-xl bg-sky-50 text-[#0f4c81] font-bold text-sm shrink-0 text-center min-w-[74px]">
          {formatApptTime(appt.scheduled_start, appt.hospital_timezone)}
        </div>
        <div className="min-w-0 space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <p className="font-semibold text-slate-900">{appt.patient_name}</p>
            <span className="text-xs font-mono text-slate-500">
              {appt.patient_mrn}
            </span>
            <span
              className={`px-2.5 py-0.5 rounded-full text-xs font-semibold border ${badge.cls}`}
            >
              {badge.label}
            </span>
          </div>
          <p className="text-xs sm:text-sm text-slate-600">
            {appt.doctor_name}
            {appt.department_name ? ` • ${appt.department_name}` : ""}
            {appt.patient_phone ? ` • ${appt.patient_phone}` : ""}
          </p>
          {appt.reason_for_visit && (
            <p className="text-xs text-slate-500">
              Reason: {appt.reason_for_visit}
            </p>
          )}
        </div>
      </div>

      {/* State Machine Actions */}
      <div className="flex flex-wrap gap-2">
        {appt.status === "scheduled" && (
          <>
            <button
              type="button"
              disabled={busy}
              onClick={() => onTransition("checked_in")}
              className="min-h-[42px] px-4 rounded-xl bg-[#0f4c81] text-white text-xs font-semibold inline-flex items-center gap-1.5 hover:bg-[#0b3962]"
            >
              <CheckCircle2 className="w-4 h-4" />
              Check In
            </button>
            <button
              type="button"
              disabled={busy}
              onClick={() => onTransition("no_show")}
              className="min-h-[42px] px-3 rounded-xl border border-slate-300 text-slate-700 text-xs font-semibold hover:bg-slate-50"
            >
              No Show
            </button>
            <button
              type="button"
              disabled={busy}
              onClick={() => onTransition("cancelled")}
              className="min-h-[42px] px-3 rounded-xl border border-red-200 text-red-700 text-xs font-semibold inline-flex items-center gap-1 hover:bg-red-50"
            >
              <XCircle className="w-3.5 h-3.5" />
              Cancel
            </button>
          </>
        )}
        {appt.status === "checked_in" && (
          <>
            <button
              type="button"
              disabled={busy}
              onClick={() => onTransition("in_progress")}
              className="min-h-[42px] px-4 rounded-xl bg-[#0f766e] text-white text-xs font-semibold hover:bg-teal-800"
            >
              Start Visit
            </button>
            <button
              type="button"
              disabled={busy}
              onClick={() => onTransition("cancelled")}
              className="min-h-[42px] px-3 rounded-xl border border-red-200 text-red-700 text-xs font-semibold hover:bg-red-50"
            >
              Cancel
            </button>
          </>
        )}
        {appt.status === "in_progress" && (
          <button
            type="button"
            disabled={busy}
            onClick={() => onTransition("completed")}
            className="min-h-[42px] px-4 rounded-xl bg-emerald-700 text-white text-xs font-semibold hover:bg-emerald-800"
          >
            Mark Completed
          </button>
        )}
      </div>
    </div>
  );
}

function StaffBookForPatient({
  hospitalId,
  onBooked,
}: {
  hospitalId: string;
  onBooked: () => void;
}) {
  const qc = useQueryClient();
  const [mode, setMode] = useState<"existing" | "walkin">("existing");
  const [searchTerm, setSearchTerm] = useState("");
  const [selectedPatientId, setSelectedPatientId] = useState("");
  const [walkinName, setWalkinName] = useState("");
  const [walkinPhone, setWalkinPhone] = useState("");
  const [doctorId, setDoctorId] = useState("");
  const [date, setDate] = useState(() => localDateISO(1));
  const [selectedSlot, setSelectedSlot] = useState<TimeSlot | null>(null);
  const [reason, setReason] = useState("");
  const [error, setError] = useState<string | null>(null);

  const optionsQuery = useQuery({
    queryKey: ["hospital", hospitalId, "booking-options"],
    queryFn: () => hospitalApi.bookingOptions(hospitalId),
  });
  const doctors = optionsQuery.data?.doctors ?? [];

  useEffect(() => {
    if (!doctorId && doctors.length > 0) {
      setDoctorId(doctors[0].id);
    }
  }, [doctors, doctorId]);

  const patientsQuery = useQuery({
    queryKey: ["staff", hospitalId, "patients-search", searchTerm],
    queryFn: () => appointmentApi.searchPatients(hospitalId, searchTerm),
    enabled: mode === "existing",
  });

  const slotsQuery = useQuery({
    queryKey: ["slots", hospitalId, doctorId, date],
    queryFn: () => hospitalApi.doctorSlots(hospitalId, doctorId, date),
    enabled: Boolean(doctorId && date),
  });

  const bookMutation = useMutation({
    mutationFn: (payload: Parameters<typeof appointmentApi.bookAsStaff>[1]) =>
      appointmentApi.bookAsStaff(hospitalId, payload),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["staff", hospitalId] });
      qc.invalidateQueries({ queryKey: ["hospital", hospitalId, "overview"] });
      qc.invalidateQueries({ queryKey: ["slots", hospitalId] });
      onBooked();
    },
    onError: (err) => {
      setError(
        err instanceof ApiError ? err.message : "Unable to book appointment."
      );
    },
  });

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    if (!selectedSlot || !doctorId) return;
    setError(null);
    bookMutation.mutate({
      hospital_patient_id: mode === "existing" ? selectedPatientId : undefined,
      walkin_name: mode === "walkin" ? walkinName : undefined,
      walkin_phone: mode === "walkin" ? walkinPhone : undefined,
      doctor_user_id: doctorId,
      scheduled_start: selectedSlot.start,
      reason_for_visit: reason,
    });
  };

  const patients = patientsQuery.data?.patients ?? [];
  const slots = slotsQuery.data?.slots ?? [];

  return (
    <form
      onSubmit={handleSubmit}
      className="bg-white rounded-2xl border border-slate-200 p-4 sm:p-6 space-y-5"
    >
      {error && (
        <div
          role="alert"
          className="rounded-xl bg-red-50 border border-red-200 px-4 py-3 text-sm text-red-700"
        >
          {error}
        </div>
      )}

      {/* Existing vs Quick Walk-in */}
      <div className="flex gap-2">
        <button
          type="button"
          onClick={() => setMode("existing")}
          className={`min-h-[42px] px-4 rounded-xl text-xs font-semibold border inline-flex items-center gap-1.5 ${
            mode === "existing"
              ? "bg-sky-50 border-[#0f4c81] text-[#0f4c81]"
              : "bg-white border-slate-200 text-slate-600"
          }`}
        >
          <Search className="w-4 h-4" />
          Existing Patient
        </button>
        <button
          type="button"
          onClick={() => setMode("walkin")}
          className={`min-h-[42px] px-4 rounded-xl text-xs font-semibold border inline-flex items-center gap-1.5 ${
            mode === "walkin"
              ? "bg-teal-50 border-[#0f766e] text-[#0f766e]"
              : "bg-white border-slate-200 text-slate-600"
          }`}
        >
          <UserPlus className="w-4 h-4" />
          Quick Walk-In
        </button>
      </div>

      {mode === "existing" ? (
        <div className="space-y-2">
          <input
            type="text"
            value={searchTerm}
            onChange={(e) => setSearchTerm(e.target.value)}
            placeholder="Search patient by name, MRN, or phone..."
            className="w-full min-h-[44px] px-3.5 rounded-xl border border-slate-300"
          />
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 max-h-48 overflow-y-auto">
            {patients.map((p) => (
              <button
                key={p.id}
                type="button"
                onClick={() => setSelectedPatientId(p.id)}
                className={`text-left p-3 rounded-xl border transition ${
                  selectedPatientId === p.id
                    ? "bg-sky-50 border-[#0f4c81]"
                    : "bg-slate-50 border-slate-200 hover:bg-slate-100"
                }`}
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
      ) : (
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <input
            type="text"
            required
            value={walkinName}
            onChange={(e) => setWalkinName(e.target.value)}
            placeholder="Walk-in patient full name"
            className="min-h-[44px] px-3.5 rounded-xl border border-slate-300"
          />
          <input
            type="tel"
            value={walkinPhone}
            onChange={(e) => setWalkinPhone(e.target.value)}
            placeholder="Phone number"
            className="min-h-[44px] px-3.5 rounded-xl border border-slate-300"
          />
        </div>
      )}

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div>
          <label className="block text-sm font-medium text-slate-700 mb-1">
            Doctor
          </label>
          <select
            value={doctorId}
            onChange={(e) => {
              setDoctorId(e.target.value);
              setSelectedSlot(null);
            }}
            className="w-full min-h-[44px] px-3 rounded-xl border border-slate-300 bg-white"
          >
            {doctors.map((d) => (
              <option key={d.id} value={d.id}>
                {d.full_name}
              </option>
            ))}
          </select>
        </div>

        <div>
          <label className="block text-sm font-medium text-slate-700 mb-1">
            Date
          </label>
          <input
            type="date"
            min={localDateISO(0)}
            value={date}
            onChange={(e) => {
              setDate(e.target.value);
              setSelectedSlot(null);
            }}
            className="w-full min-h-[44px] px-3 rounded-xl border border-slate-300"
          />
        </div>
      </div>

      <div>
        <span className="block text-sm font-medium text-slate-700 mb-2">
          Available Slots
        </span>
        {slots.length === 0 ? (
          <p className="text-sm text-slate-500">
            No slots scheduled on this date.
          </p>
        ) : (
          <div className="grid grid-cols-3 sm:grid-cols-6 gap-2">
            {slots.map((slot) => (
              <button
                key={slot.start}
                type="button"
                disabled={!slot.available}
                onClick={() => setSelectedSlot(slot)}
                className={`min-h-[44px] rounded-xl text-sm font-semibold border transition ${
                  !slot.available
                    ? "bg-slate-100 text-slate-400 border-slate-200 line-through"
                    : selectedSlot?.start === slot.start
                      ? "bg-[#0f4c81] text-white border-[#0f4c81]"
                      : "bg-white text-slate-800 border-slate-300 hover:border-[#0f4c81]"
                }`}
              >
                {slot.label}
              </button>
            ))}
          </div>
        )}
      </div>

      <input
        type="text"
        value={reason}
        onChange={(e) => setReason(e.target.value)}
        placeholder="Reason for visit (optional)"
        className="w-full min-h-[44px] px-3.5 rounded-xl border border-slate-300"
      />

      <button
        type="submit"
        disabled={
          !selectedSlot ||
          bookMutation.isPending ||
          (mode === "existing" && !selectedPatientId)
        }
        className="w-full sm:w-auto min-h-[48px] px-6 rounded-xl bg-[#0f4c81] text-white font-semibold hover:bg-[#0b3962] disabled:opacity-50"
      >
        {bookMutation.isPending ? "Booking..." : "Book Appointment"}
      </button>
    </form>
  );
}

function StaffDoctorSchedules({
  hospitalId,
  currentUserId,
  canManageAny,
}: {
  hospitalId: string;
  currentUserId: string;
  canManageAny: boolean;
}) {
  const qc = useQueryClient();
  const [doctorId, setDoctorId] = useState(canManageAny ? "" : currentUserId);
  const [dayOfWeek, setDayOfWeek] = useState(1);
  const [startTime, setStartTime] = useState("09:00");
  const [endTime, setEndTime] = useState("15:00");
  const [slotMins, setSlotMins] = useState(30);
  const [error, setError] = useState<string | null>(null);

  const optionsQuery = useQuery({
    queryKey: ["hospital", hospitalId, "booking-options"],
    queryFn: () => hospitalApi.bookingOptions(hospitalId),
  });
  const schedulesQuery = useQuery({
    queryKey: ["staff", hospitalId, "schedules"],
    queryFn: () => appointmentApi.listSchedules(hospitalId),
  });

  const allDoctors = optionsQuery.data?.doctors ?? [];
  const doctors = canManageAny
    ? allDoctors
    : allDoctors.filter((d) => d.id === currentUserId);
  useEffect(() => {
    if (!canManageAny) {
      setDoctorId(currentUserId);
      return;
    }
    if (!doctorId && doctors.length > 0) setDoctorId(doctors[0].id);
  }, [doctors, doctorId, canManageAny, currentUserId]);

  const createMutation = useMutation({
    mutationFn: () =>
      appointmentApi.createSchedule(hospitalId, {
        doctor_user_id: doctorId,
        day_of_week: dayOfWeek,
        start_time: startTime,
        end_time: endTime,
        slot_duration_mins: slotMins,
      }),
    onSuccess: () => {
      setError(null);
      qc.invalidateQueries({ queryKey: ["staff", hospitalId, "schedules"] });
      qc.invalidateQueries({ queryKey: ["slots", hospitalId] });
    },
    onError: (err) => {
      setError(
        err instanceof ApiError ? err.message : "Could not save schedule."
      );
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: string) => appointmentApi.deleteSchedule(hospitalId, id),
    onSuccess: () => {
      setError(null);
      qc.invalidateQueries({ queryKey: ["staff", hospitalId, "schedules"] });
      qc.invalidateQueries({ queryKey: ["slots", hospitalId] });
    },
    onError: (err) => {
      setError(
        err instanceof ApiError ? err.message : "Could not delete schedule."
      );
    },
  });

  const schedules = schedulesQuery.data?.schedules ?? [];

  return (
    <div className="space-y-5">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          createMutation.mutate();
        }}
        className="bg-white rounded-2xl border border-slate-200 p-4 sm:p-6 space-y-4"
      >
        <h2 className="font-semibold text-slate-900 flex items-center gap-2">
          <Plus className="w-4 h-4 text-[#0f766e]" />
          Add Weekly Clinic Hours
        </h2>

        {error && (
          <div className="rounded-xl bg-red-50 border border-red-200 px-4 py-3 text-sm text-red-700">
            {error}
          </div>
        )}

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3">
          <select
            value={doctorId}
            onChange={(e) => setDoctorId(e.target.value)}
            className="min-h-[44px] px-3 rounded-xl border border-slate-300 bg-white"
          >
            {doctors.map((d) => (
              <option key={d.id} value={d.id}>
                {d.full_name}
              </option>
            ))}
          </select>

          <select
            value={dayOfWeek}
            onChange={(e) => setDayOfWeek(Number(e.target.value))}
            className="min-h-[44px] px-3 rounded-xl border border-slate-300 bg-white"
          >
            {DAYS.map((name, idx) => (
              <option key={name} value={idx}>
                {name}
              </option>
            ))}
          </select>

          <input
            type="time"
            value={startTime}
            onChange={(e) => setStartTime(e.target.value)}
            className="min-h-[44px] px-3 rounded-xl border border-slate-300"
          />
          <input
            type="time"
            value={endTime}
            onChange={(e) => setEndTime(e.target.value)}
            className="min-h-[44px] px-3 rounded-xl border border-slate-300"
          />

          <select
            value={slotMins}
            onChange={(e) => setSlotMins(Number(e.target.value))}
            className="min-h-[44px] px-3 rounded-xl border border-slate-300 bg-white"
          >
            {[15, 20, 30, 45, 60].map((m) => (
              <option key={m} value={m}>
                {m} min slots
              </option>
            ))}
          </select>
        </div>

        <button
          type="submit"
          disabled={!doctorId || createMutation.isPending}
          className="min-h-[44px] px-5 rounded-xl bg-[#0f4c81] text-white text-sm font-semibold hover:bg-[#0b3962] disabled:opacity-50"
        >
          {createMutation.isPending ? "Saving..." : "Save Schedule Block"}
        </button>
      </form>

      <div className="bg-white rounded-2xl border border-slate-200 divide-y divide-slate-100">
        {schedules.length === 0 ? (
          <p className="p-5 text-sm text-slate-500">
            No weekly schedules configured yet.
          </p>
        ) : (
          schedules.map((sc) => (
            <div
              key={sc.id}
              className="p-4 flex items-center justify-between gap-3"
            >
              <div>
                <p className="font-semibold text-sm text-slate-900">
                  {sc.doctor_name} • {DAYS[sc.day_of_week]}
                </p>
                <p className="text-xs text-slate-600">
                  {sc.start_time} – {sc.end_time} ({sc.slot_duration_mins} min
                  slots)
                  {sc.department_name ? ` • ${sc.department_name}` : ""}
                </p>
              </div>
              {(canManageAny || sc.doctor_user_id === currentUserId) && (
                <button
                  type="button"
                  aria-label="Delete schedule"
                  onClick={() => deleteMutation.mutate(sc.id)}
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
  );
}
