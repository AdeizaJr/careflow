export interface Membership {
  hospital_id: string;
  hospital_name: string;
  hospital_slug: string;
  role:
    | "hospital_admin"
    | "receptionist"
    | "nurse"
    | "doctor"
    | "lab_tech"
    | "pharmacist";
}

export interface Actor {
  id: string;
  email: string;
  phone?: string;
  full_name: string;
  is_platform_admin: boolean;
  patient_id?: string;
  memberships: Membership[];
}

export interface PublicHospital {
  id: string;
  name: string;
  slug: string;
  address: string;
  phone: string;
  timezone: string;
}

export interface HospitalOverview {
  hospital_id: string;
  roles: string[];
  stats: {
    registered_patients: number;
    active_departments: number;
    upcoming_appointments: number;
    pending_lab_orders?: number;
    pending_pharmacy_orders?: number;
  };
}

export interface DepartmentOption {
  id: string;
  name: string;
}

export interface DoctorOption {
  id: string;
  full_name: string;
  department_id?: string;
  department_name: string;
  license_number: string;
}

export interface TimeSlot {
  start: string;
  end: string;
  label: string;
  available: boolean;
}

export type AppointmentStatus =
  | "scheduled"
  | "checked_in"
  | "in_progress"
  | "completed"
  | "cancelled"
  | "no_show";

export interface AppointmentItem {
  id: string;
  hospital_id: string;
  hospital_name: string;
  hospital_timezone: string;
  hospital_patient_id: string;
  patient_name: string;
  patient_mrn: string;
  patient_phone: string;
  doctor_user_id: string;
  doctor_name: string;
  department_id?: string;
  department_name: string;
  scheduled_start: string;
  scheduled_end: string;
  status: AppointmentStatus;
  reason_for_visit: string;
  cancelled_reason?: string;
  created_at: string;
}

export interface DoctorScheduleItem {
  id: string;
  doctor_user_id: string;
  doctor_name: string;
  department_id?: string;
  department_name: string;
  day_of_week: number;
  start_time: string;
  end_time: string;
  slot_duration_mins: number;
  is_active: boolean;
}

export interface PatientSearchHit {
  id: string;
  mrn: string;
  full_name: string;
  phone: string;
}

export interface EmergencyContact {
  name: string;
  phone: string;
  relationship: string;
}

export interface HospitalPatientChart {
  id: string;
  hospital_id: string;
  patient_id?: string;
  mrn: string;
  full_name: string;
  date_of_birth?: string;
  sex: string;
  phone: string;
  email: string;
  blood_group: string;
  allergies: string[];
  chronic_conditions: string[];
  emergency_contact: EmergencyContact;
  created_at: string;
  updated_at: string;
}

export interface PatientProfileData {
  user_id: string;
  patient_id: string;
  full_name: string;
  email: string;
  phone: string;
  date_of_birth?: string;
  sex: string;
  blood_group: string;
  emergency_contact_name: string;
  emergency_contact_phone: string;
}

export interface LinkedHospitalChart {
  chart_id: string;
  hospital_id: string;
  hospital_name: string;
  mrn: string;
  allergies: string[];
  chronic_conditions: string[];
  created_at: string;
}

export interface DepartmentItem {
  id: string;
  name: string;
  is_active: boolean;
  created_at: string;
}

export interface StaffMemberItem {
  membership_id: string;
  user_id: string;
  full_name: string;
  email: string;
  phone: string;
  role: Membership["role"];
  department_id?: string;
  department_name: string;
  license_number: string;
  is_active: boolean;
  created_at: string;
}

export interface AuditLogItem {
  id: string;
  actor_name: string;
  actor_role: string;
  action: string;
  resource_type: string;
  resource_id: string;
  ip_address: string;
  created_at: string;
}

export interface VitalsData {
  bp_systolic?: string;
  bp_diastolic?: string;
  temp_c?: string;
  pulse_bpm?: string;
  resp_rate?: string;
  spo2_pct?: string;
  weight_kg?: string;
  height_cm?: string;
  notes?: string;
  recorded_at?: string;
}

export interface EncounterSummaryItem {
  id: string;
  hospital_id: string;
  hospital_patient_id: string;
  appointment_id?: string;
  patient_name: string;
  patient_mrn: string;
  patient_allergies: string[];
  doctor_user_id?: string;
  doctor_name: string;
  triage_nurse_name: string;
  chief_complaint: string;
  status: "draft" | "signed";
  signed_at?: string;
  prescription_count: number;
  lab_order_count: number;
  created_at: string;
  updated_at: string;
}

export interface AddendumItem {
  id: string;
  author_name: string;
  content: string;
  created_at: string;
}

export interface PrescriptionItem {
  id: string;
  encounter_id: string;
  hospital_name?: string;
  doctor_name: string;
  drug_name: string;
  dosage: string;
  frequency: string;
  route: string;
  duration: string;
  quantity: string;
  instructions: string;
  fulfillment_channel: "internal_pharmacy" | "external_pharmacy";
  created_at: string;
}

export type LabOrderStatus =
  | "ordered"
  | "sample_collected"
  | "in_progress"
  | "completed"
  | "cancelled";

export type LabResultFlag = "normal" | "abnormal" | "critical";

export interface LabResultItem {
  id: string;
  lab_order_id: string;
  parameter_name: string;
  result_value: string;
  unit: string;
  reference_range: string;
  flag: LabResultFlag;
  technician_notes: string;
  recorded_by_name: string;
  created_at: string;
}

export interface LabOrderItem {
  id: string;
  hospital_id: string;
  hospital_name?: string;
  encounter_id: string;
  hospital_patient_id: string;
  patient_name: string;
  patient_mrn: string;
  patient_sex?: string;
  patient_dob?: string;
  patient_allergies: string[];
  ordered_by_name: string;
  assigned_tech_name: string;
  test_name: string;
  test_code: string;
  priority: "routine" | "urgent";
  clinical_notes: string;
  status: LabOrderStatus;
  released_to_patient_at?: string;
  created_at: string;
  updated_at: string;
  results: LabResultItem[];
}

export type PharmacyOrderStatus =
  | "ordered"
  | "preparing"
  | "ready"
  | "dispensed"
  | "cancelled";

export type PharmacyItemStatus = "pending" | "dispensed" | "unavailable";

export interface PharmacyOrderLineItem {
  id: string;
  pharmacy_order_id: string;
  prescription_id: string;
  drug_name: string;
  dosage: string;
  frequency: string;
  route: string;
  duration: string;
  prescribed_quantity: string;
  instructions: string;
  dispensed_quantity: string;
  status: PharmacyItemStatus;
  counseling_notes: string;
  updated_at: string;
}

export interface PharmacyOrderItem {
  id: string;
  hospital_id: string;
  hospital_name?: string;
  encounter_id: string;
  hospital_patient_id: string;
  patient_name: string;
  patient_mrn: string;
  patient_allergies: string[];
  doctor_name: string;
  pharmacist_name: string;
  status: PharmacyOrderStatus;
  notes: string;
  dispensed_at?: string;
  created_at: string;
  updated_at: string;
  items: PharmacyOrderLineItem[];
}

export interface EncounterDetail {
  id: string;
  hospital_id: string;
  hospital_patient_id: string;
  appointment_id?: string;
  doctor_user_id?: string;
  doctor_name: string;
  triage_nurse_name: string;
  signed_by_name: string;
  vitals: VitalsData;
  chief_complaint: string;
  subjective: string;
  objective: string;
  assessment: string;
  plan: string;
  patient_summary: string;
  status: "draft" | "signed";
  signed_at?: string;
  created_at: string;
  updated_at: string;
  patient: HospitalPatientChart;
  addenda: AddendumItem[];
  prescriptions: PrescriptionItem[];
  lab_orders: LabOrderItem[];
  pharmacy_order?: PharmacyOrderItem;
}

export interface PatientVisitSummary {
  encounter_id: string;
  hospital_id: string;
  hospital_name: string;
  patient_mrn: string;
  doctor_name: string;
  chief_complaint: string;
  assessment: string;
  patient_summary: string;
  vitals: VitalsData;
  signed_at?: string;
  addenda: AddendumItem[];
}

export class ApiError extends Error {
  status: number;
  code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

export async function apiRequest<T>(
  path: string,
  options: RequestInit = {}
): Promise<T> {
  const headers = new Headers(options.headers);
  headers.set("X-Requested-With", "XMLHttpRequest");
  if (options.body && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }

  const res = await fetch(path, {
    ...options,
    headers,
    credentials: "include",
  });

  const data = await res.json().catch(() => null);
  if (!res.ok) {
    const code = data?.error?.code ?? "REQUEST_FAILED";
    const message =
      data?.error?.message ?? "Something went wrong. Please try again.";
    throw new ApiError(res.status, code, message);
  }
  return data as T;
}

export const authApi = {
  me: () => apiRequest<{ user: Actor }>("/api/v1/auth/me"),
  login: (body: { email: string; password: string; totp_code?: string }) =>
    apiRequest<{ user: Actor }>("/api/v1/auth/login", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  setup2FA: () =>
    apiRequest<{ secret: string; otpauth_uri: string }>("/api/v1/auth/2fa/setup", {
      method: "POST",
    }),
  enable2FA: (code: string) =>
    apiRequest<{ ok: boolean }>("/api/v1/auth/2fa/enable", {
      method: "POST",
      body: JSON.stringify({ code }),
    }),
  disable2FA: () =>
    apiRequest<{ ok: boolean }>("/api/v1/auth/2fa/disable", {
      method: "POST",
    }),
  registerPatient: (body: {
    full_name: string;
    email: string;
    phone?: string;
    password: string;
  }) =>
    apiRequest<{ user: Actor }>("/api/v1/auth/register", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  logout: () =>
    apiRequest<{ ok: boolean }>("/api/v1/auth/logout", {
      method: "POST",
    }),
  forgotPassword: (email: string) =>
    apiRequest<{ message: string; dev_reset_link?: string }>(
      "/api/v1/auth/forgot-password",
      { method: "POST", body: JSON.stringify({ email }) }
    ),
  resetPassword: (body: { token: string; new_password: string }) =>
    apiRequest<{ message: string }>("/api/v1/auth/reset-password", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  lookupStaffInvite: (token: string) =>
    apiRequest<{ invite: StaffInviteItem }>(
      `/api/v1/auth/invites/${encodeURIComponent(token)}`
    ),
  acceptStaffInvite: (body: {
    token: string;
    password?: string;
    phone?: string;
  }) =>
    apiRequest<{ ok: boolean; hospital_id: string; role: string }>(
      "/api/v1/auth/accept-invite",
      { method: "POST", body: JSON.stringify(body) }
    ),
};

export interface StaffInviteItem {
  id: string;
  hospital_id: string;
  hospital_name?: string;
  email: string;
  full_name: string;
  role: Membership["role"];
  department_id?: string | null;
  license_number: string;
  invited_by_name?: string;
  expires_at: string;
  accepted_at?: string | null;
  created_at: string;
}

export const hospitalApi = {
  listPublic: () =>
    apiRequest<{ hospitals: PublicHospital[] }>("/api/v1/hospitals"),
  createAsPlatformAdmin: (body: {
    name: string;
    slug: string;
    address?: string;
    phone?: string;
    email?: string;
    timezone?: string;
  }) =>
    apiRequest<{ hospital: PublicHospital }>("/api/v1/admin/hospitals", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  overview: (hospitalId: string) =>
    apiRequest<HospitalOverview>(`/api/v1/hospitals/${hospitalId}/overview`),
  bookingOptions: (hospitalId: string) =>
    apiRequest<{
      hospital_id: string;
      timezone: string;
      departments: DepartmentOption[];
      doctors: DoctorOption[];
    }>(`/api/v1/hospitals/${hospitalId}/booking-options`),
  doctorSlots: (hospitalId: string, doctorId: string, date: string) =>
    apiRequest<{ date: string; timezone: string; slots: TimeSlot[] }>(
      `/api/v1/hospitals/${hospitalId}/doctors/${doctorId}/slots?date=${encodeURIComponent(date)}`
    ),
};

export const appointmentApi = {
  // Patient portal
  listMine: () =>
    apiRequest<{ appointments: AppointmentItem[] }>(
      "/api/v1/patient/appointments"
    ),
  bookAsPatient: (body: {
    hospital_id: string;
    doctor_user_id: string;
    scheduled_start: string;
    reason_for_visit: string;
  }) =>
    apiRequest<{ appointment: { id: string } }>("/api/v1/patient/appointments", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  cancelAsPatient: (appointmentId: string, reason = "") =>
    apiRequest<{ ok: boolean }>(
      `/api/v1/patient/appointments/${appointmentId}/cancel`,
      {
        method: "PATCH",
        body: JSON.stringify({ reason }),
      }
    ),

  // Staff workspace
  listDailyQueue: (hospitalId: string, date: string, status = "") => {
    const params = new URLSearchParams({ date });
    if (status) params.set("status", status);
    return apiRequest<{
      date: string;
      timezone: string;
      appointments: AppointmentItem[];
    }>(`/api/v1/hospitals/${hospitalId}/appointments?${params.toString()}`);
  },
  searchPatients: (hospitalId: string, q: string) =>
    apiRequest<{ patients: PatientSearchHit[] }>(
      `/api/v1/hospitals/${hospitalId}/patients/search?q=${encodeURIComponent(q)}`
    ),
  bookAsStaff: (
    hospitalId: string,
    body: {
      hospital_patient_id?: string;
      walkin_name?: string;
      walkin_phone?: string;
      doctor_user_id: string;
      scheduled_start: string;
      reason_for_visit: string;
    }
  ) =>
    apiRequest<{ appointment: { id: string } }>(
      `/api/v1/hospitals/${hospitalId}/appointments`,
      {
        method: "POST",
        body: JSON.stringify(body),
      }
    ),
  updateStatus: (
    hospitalId: string,
    appointmentId: string,
    status: AppointmentStatus,
    cancelled_reason = ""
  ) =>
    apiRequest<{ id: string; status: AppointmentStatus }>(
      `/api/v1/hospitals/${hospitalId}/appointments/${appointmentId}/status`,
      {
        method: "PATCH",
        body: JSON.stringify({ status, cancelled_reason }),
      }
    ),
  listSchedules: (hospitalId: string) =>
    apiRequest<{ schedules: DoctorScheduleItem[] }>(
      `/api/v1/hospitals/${hospitalId}/schedules`
    ),
  createSchedule: (
    hospitalId: string,
    body: {
      doctor_user_id: string;
      department_id?: string;
      day_of_week: number;
      start_time: string;
      end_time: string;
      slot_duration_mins: number;
    }
  ) =>
    apiRequest<{ id: string }>(`/api/v1/hospitals/${hospitalId}/schedules`, {
      method: "POST",
      body: JSON.stringify(body),
    }),
  deleteSchedule: (hospitalId: string, scheduleId: string) =>
    apiRequest<{ ok: boolean }>(
      `/api/v1/hospitals/${hospitalId}/schedules/${scheduleId}`,
      { method: "DELETE" }
    ),
};

export interface UpsertHospitalPatientInput {
  mrn?: string;
  full_name: string;
  date_of_birth: string;
  sex: string;
  phone: string;
  email: string;
  blood_group: string;
  allergies: string[];
  chronic_conditions: string[];
  emergency_contact: EmergencyContact;
}

export const patientApi = {
  // Staff hospital-scoped EMR
  list: (hospitalId: string, q = "") =>
    apiRequest<{ patients: HospitalPatientChart[] }>(
      `/api/v1/hospitals/${hospitalId}/patients?q=${encodeURIComponent(q)}`
    ),
  getChart: (hospitalId: string, chartId: string) =>
    apiRequest<{
      patient: HospitalPatientChart;
      appointments: AppointmentItem[];
    }>(`/api/v1/hospitals/${hospitalId}/patients/${chartId}`),
  create: (hospitalId: string, body: UpsertHospitalPatientInput) =>
    apiRequest<{ patient: HospitalPatientChart }>(
      `/api/v1/hospitals/${hospitalId}/patients`,
      { method: "POST", body: JSON.stringify(body) }
    ),
  update: (
    hospitalId: string,
    chartId: string,
    body: UpsertHospitalPatientInput
  ) =>
    apiRequest<{ patient: HospitalPatientChart }>(
      `/api/v1/hospitals/${hospitalId}/patients/${chartId}`,
      { method: "PATCH", body: JSON.stringify(body) }
    ),

  // Global patient self-service profile
  getMyProfile: () =>
    apiRequest<{
      profile: PatientProfileData;
      linked_charts: LinkedHospitalChart[];
    }>("/api/v1/patient/profile"),
  updateMyProfile: (body: {
    full_name: string;
    phone: string;
    date_of_birth: string;
    sex: string;
    blood_group: string;
    emergency_contact_name: string;
    emergency_contact_phone: string;
  }) =>
    apiRequest<{ ok: boolean }>("/api/v1/patient/profile", {
      method: "PATCH",
      body: JSON.stringify(body),
    }),
  claimChart: (body: {
    hospital_id: string;
    mrn: string;
    verification: string;
  }) =>
    apiRequest<{ ok: boolean; chart_id: string; full_name: string }>(
      "/api/v1/patient/claim-chart",
      {
        method: "POST",
        body: JSON.stringify(body),
      }
    ),
};

export const hospitalAdminApi = {
  listDepartments: (hospitalId: string) =>
    apiRequest<{ departments: DepartmentItem[] }>(
      `/api/v1/hospitals/${hospitalId}/departments`
    ),
  createDepartment: (hospitalId: string, name: string) =>
    apiRequest<{ department: DepartmentItem }>(
      `/api/v1/hospitals/${hospitalId}/departments`,
      { method: "POST", body: JSON.stringify({ name }) }
    ),
  updateDepartment: (
    hospitalId: string,
    departmentId: string,
    body: { name?: string; is_active?: boolean }
  ) =>
    apiRequest<{ department: DepartmentItem }>(
      `/api/v1/hospitals/${hospitalId}/departments/${departmentId}`,
      { method: "PATCH", body: JSON.stringify(body) }
    ),

  listStaff: (hospitalId: string) =>
    apiRequest<{ staff: StaffMemberItem[] }>(
      `/api/v1/hospitals/${hospitalId}/staff`
    ),
  addStaff: (
    hospitalId: string,
    body: {
      full_name: string;
      email: string;
      phone?: string;
      password?: string;
      role: Membership["role"];
      department_id?: string;
      license_number?: string;
    }
  ) =>
    apiRequest<{
      membership_id: string;
      user_id: string;
      created_new_user: boolean;
    }>(`/api/v1/hospitals/${hospitalId}/staff`, {
      method: "POST",
      body: JSON.stringify(body),
    }),
  updateStaff: (
    hospitalId: string,
    membershipId: string,
    body: { is_active?: boolean; department_id?: string; license_number?: string }
  ) =>
    apiRequest<{ ok: boolean }>(
      `/api/v1/hospitals/${hospitalId}/staff/${membershipId}`,
      { method: "PATCH", body: JSON.stringify(body) }
    ),
  listStaffInvites: (hospitalId: string) =>
    apiRequest<{ invites: StaffInviteItem[] }>(
      `/api/v1/hospitals/${hospitalId}/staff/invites`
    ),
  createStaffInvite: (
    hospitalId: string,
    body: {
      email: string;
      full_name: string;
      role: Membership["role"];
      department_id?: string;
      license_number?: string;
    }
  ) =>
    apiRequest<{ invite: StaffInviteItem; invite_url: string }>(
      `/api/v1/hospitals/${hospitalId}/staff/invites`,
      { method: "POST", body: JSON.stringify(body) }
    ),
  revokeStaffInvite: (hospitalId: string, inviteId: string) =>
    apiRequest<{ ok: boolean }>(
      `/api/v1/hospitals/${hospitalId}/staff/invites/${inviteId}`,
      { method: "DELETE" }
    ),

  listAuditLogs: (
    hospitalId: string,
    filters: { resource_type?: string; q?: string } = {}
  ) => {
    const params = new URLSearchParams();
    if (filters.resource_type) params.set("resource_type", filters.resource_type);
    if (filters.q) params.set("q", filters.q);
    const qs = params.toString();
    return apiRequest<{ audit_logs: AuditLogItem[] }>(
      `/api/v1/hospitals/${hospitalId}/audit-logs${qs ? `?${qs}` : ""}`
    );
  },
};

export const encounterApi = {
  list: (hospitalId: string, status = "") =>
    apiRequest<{ encounters: EncounterSummaryItem[] }>(
      `/api/v1/hospitals/${hospitalId}/encounters${status ? `?status=${encodeURIComponent(status)}` : ""}`
    ),
  start: (
    hospitalId: string,
    body: {
      appointment_id?: string;
      hospital_patient_id?: string;
      chief_complaint?: string;
    }
  ) =>
    apiRequest<{ encounter_id: string; existing: boolean }>(
      `/api/v1/hospitals/${hospitalId}/encounters`,
      { method: "POST", body: JSON.stringify(body) }
    ),
  get: (hospitalId: string, encounterId: string) =>
    apiRequest<{ encounter: EncounterDetail }>(
      `/api/v1/hospitals/${hospitalId}/encounters/${encounterId}`
    ),
  updateVitals: (
    hospitalId: string,
    encounterId: string,
    body: { chief_complaint: string; vitals: VitalsData }
  ) =>
    apiRequest<{ ok: boolean }>(
      `/api/v1/hospitals/${hospitalId}/encounters/${encounterId}/vitals`,
      { method: "PATCH", body: JSON.stringify(body) }
    ),
  updateNotes: (
    hospitalId: string,
    encounterId: string,
    body: {
      chief_complaint: string;
      subjective: string;
      objective: string;
      assessment: string;
      plan: string;
      patient_summary: string;
    }
  ) =>
    apiRequest<{ ok: boolean }>(
      `/api/v1/hospitals/${hospitalId}/encounters/${encounterId}/notes`,
      { method: "PATCH", body: JSON.stringify(body) }
    ),
  sign: (hospitalId: string, encounterId: string) =>
    apiRequest<{
      ok: boolean;
      status: "signed";
      pharmacy_order_created?: boolean;
    }>(`/api/v1/hospitals/${hospitalId}/encounters/${encounterId}/sign`, {
      method: "POST",
    }),
  addAddendum: (hospitalId: string, encounterId: string, content: string) =>
    apiRequest<{ id: string }>(
      `/api/v1/hospitals/${hospitalId}/encounters/${encounterId}/addenda`,
      { method: "POST", body: JSON.stringify({ content }) }
    ),
  addPrescription: (
    hospitalId: string,
    encounterId: string,
    body: {
      drug_name: string;
      dosage: string;
      frequency: string;
      route: string;
      duration: string;
      quantity: string;
      instructions: string;
      fulfillment_channel: "internal_pharmacy" | "external_pharmacy";
    }
  ) =>
    apiRequest<{ id: string; allergy_warnings?: string[] }>(
      `/api/v1/hospitals/${hospitalId}/encounters/${encounterId}/prescriptions`,
      { method: "POST", body: JSON.stringify(body) }
    ),
  listTemplates: (hospitalId: string) =>
    apiRequest<{ templates: ClinicalTemplate[] }>(
      `/api/v1/hospitals/${hospitalId}/templates`
    ),
  createTemplate: (
    hospitalId: string,
    body: {
      name: string;
      subjective: string;
      objective: string;
      assessment: string;
      plan: string;
    }
  ) =>
    apiRequest<{ template: ClinicalTemplate }>(
      `/api/v1/hospitals/${hospitalId}/templates`,
      { method: "POST", body: JSON.stringify(body) }
    ),
  deleteTemplate: (hospitalId: string, templateId: string) =>
    apiRequest<{ ok: boolean }>(
      `/api/v1/hospitals/${hospitalId}/templates/${templateId}`,
      { method: "DELETE" }
    ),
  deletePrescription: (
    hospitalId: string,
    encounterId: string,
    prescriptionId: string
  ) =>
    apiRequest<{ ok: boolean }>(
      `/api/v1/hospitals/${hospitalId}/encounters/${encounterId}/prescriptions/${prescriptionId}`,
      { method: "DELETE" }
    ),

  // Patient Portal released records
  getPatientRecords: () =>
    apiRequest<{
      visits: PatientVisitSummary[];
      prescriptions: PrescriptionItem[];
      lab_orders: LabOrderItem[];
      pharmacy_orders: PharmacyOrderItem[];
    }>("/api/v1/patient/records"),
};

export const labApi = {
  createOrder: (
    hospitalId: string,
    encounterId: string,
    body: {
      test_name: string;
      test_code?: string;
      priority: "routine" | "urgent";
      clinical_notes?: string;
    }
  ) =>
    apiRequest<{ id: string }>(
      `/api/v1/hospitals/${hospitalId}/encounters/${encounterId}/lab-orders`,
      { method: "POST", body: JSON.stringify(body) }
    ),
  list: (
    hospitalId: string,
    filters: { status?: string; priority?: string; encounter_id?: string } = {}
  ) => {
    const params = new URLSearchParams();
    if (filters.status) params.set("status", filters.status);
    if (filters.priority) params.set("priority", filters.priority);
    if (filters.encounter_id) params.set("encounter_id", filters.encounter_id);
    const qs = params.toString();
    return apiRequest<{ lab_orders: LabOrderItem[] }>(
      `/api/v1/hospitals/${hospitalId}/lab-orders${qs ? `?${qs}` : ""}`
    );
  },
  get: (hospitalId: string, labOrderId: string) =>
    apiRequest<{ lab_order: LabOrderItem }>(
      `/api/v1/hospitals/${hospitalId}/lab-orders/${labOrderId}`
    ),
  updateStatus: (
    hospitalId: string,
    labOrderId: string,
    status: LabOrderStatus
  ) =>
    apiRequest<{ id: string; status: LabOrderStatus }>(
      `/api/v1/hospitals/${hospitalId}/lab-orders/${labOrderId}/status`,
      { method: "PATCH", body: JSON.stringify({ status }) }
    ),
  addResult: (
    hospitalId: string,
    labOrderId: string,
    body: {
      parameter_name: string;
      result_value: string;
      unit: string;
      reference_range: string;
      flag: LabResultFlag;
      technician_notes: string;
    }
  ) =>
    apiRequest<{ id: string }>(
      `/api/v1/hospitals/${hospitalId}/lab-orders/${labOrderId}/results`,
      { method: "POST", body: JSON.stringify(body) }
    ),
  deleteResult: (hospitalId: string, labOrderId: string, resultId: string) =>
    apiRequest<{ ok: boolean }>(
      `/api/v1/hospitals/${hospitalId}/lab-orders/${labOrderId}/results/${resultId}`,
      { method: "DELETE" }
    ),
  release: (hospitalId: string, labOrderId: string) =>
    apiRequest<{ ok: boolean; status: "completed" }>(
      `/api/v1/hospitals/${hospitalId}/lab-orders/${labOrderId}/release`,
      { method: "POST" }
    ),
};

export const pharmacyApi = {
  list: (
    hospitalId: string,
    filters: { status?: string; encounter_id?: string } = {}
  ) => {
    const params = new URLSearchParams();
    if (filters.status) params.set("status", filters.status);
    if (filters.encounter_id) params.set("encounter_id", filters.encounter_id);
    const qs = params.toString();
    return apiRequest<{ pharmacy_orders: PharmacyOrderItem[] }>(
      `/api/v1/hospitals/${hospitalId}/pharmacy-orders${qs ? `?${qs}` : ""}`
    );
  },
  get: (hospitalId: string, pharmacyOrderId: string) =>
    apiRequest<{ pharmacy_order: PharmacyOrderItem }>(
      `/api/v1/hospitals/${hospitalId}/pharmacy-orders/${pharmacyOrderId}`
    ),
  updateStatus: (
    hospitalId: string,
    pharmacyOrderId: string,
    status: PharmacyOrderStatus,
    notes = ""
  ) =>
    apiRequest<{ id: string; status: PharmacyOrderStatus }>(
      `/api/v1/hospitals/${hospitalId}/pharmacy-orders/${pharmacyOrderId}/status`,
      { method: "PATCH", body: JSON.stringify({ status, notes }) }
    ),
  updateItem: (
    hospitalId: string,
    pharmacyOrderId: string,
    itemId: string,
    body: {
      status: PharmacyItemStatus;
      dispensed_quantity: string;
      counseling_notes: string;
    }
  ) =>
    apiRequest<{ ok: boolean }>(
      `/api/v1/hospitals/${hospitalId}/pharmacy-orders/${pharmacyOrderId}/items/${itemId}`,
      { method: "PATCH", body: JSON.stringify(body) }
    ),
  listInventory: (hospitalId: string) =>
    apiRequest<{ items: PharmacyInventoryItem[] }>(
      `/api/v1/hospitals/${hospitalId}/pharmacy-inventory`
    ),
  createInventoryItem: (
    hospitalId: string,
    body: {
      drug_name: string;
      batch_number?: string;
      quantity_on_hand: number;
      reorder_level: number;
      unit?: string;
      expiry_date?: string;
    }
  ) =>
    apiRequest<{ item: PharmacyInventoryItem }>(
      `/api/v1/hospitals/${hospitalId}/pharmacy-inventory`,
      { method: "POST", body: JSON.stringify(body) }
    ),
  updateInventoryItem: (
    hospitalId: string,
    inventoryId: string,
    body: { quantity_on_hand?: number; reorder_level?: number }
  ) =>
    apiRequest<{ item: PharmacyInventoryItem }>(
      `/api/v1/hospitals/${hospitalId}/pharmacy-inventory/${inventoryId}`,
      { method: "PATCH", body: JSON.stringify(body) }
    ),
};

export interface ClinicalTemplate {
  id: string;
  hospital_id: string;
  name: string;
  subjective: string;
  objective: string;
  assessment: string;
  plan: string;
  created_at: string;
}

export interface PharmacyInventoryItem {
  id: string;
  hospital_id: string;
  drug_name: string;
  batch_number: string;
  quantity_on_hand: number;
  reorder_level: number;
  unit: string;
  expiry_date?: string | null;
  is_low_stock: boolean;
  is_expiring_soon: boolean;
  updated_at: string;
}

export type BillingCategory =
  | "consultation"
  | "lab"
  | "pharmacy"
  | "procedure"
  | "other";

export type InvoiceStatus =
  | "draft"
  | "issued"
  | "partially_paid"
  | "paid"
  | "void";

export type PaymentMethod = "cash" | "card" | "transfer" | "hmo" | "other";

export interface ServiceCatalogItem {
  id: string;
  hospital_id: string;
  code: string;
  name: string;
  category: BillingCategory;
  unit_price_cents: number;
  currency: string;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface InvoiceLineItem {
  id: string;
  invoice_id: string;
  service_catalog_id?: string | null;
  category: BillingCategory;
  description: string;
  quantity: number;
  unit_price_cents: number;
  line_total_cents: number;
  created_at: string;
}

export interface PaymentRecord {
  id: string;
  invoice_id: string;
  receipt_number: string;
  amount_cents: number;
  method: PaymentMethod;
  reference: string;
  notes: string;
  received_by_user_id: string;
  received_by_name: string;
  paid_at: string;
}

export interface Invoice {
  id: string;
  hospital_id: string;
  hospital_name?: string;
  hospital_patient_id: string;
  patient_name: string;
  patient_mrn: string;
  encounter_id?: string | null;
  appointment_id?: string | null;
  invoice_number: string;
  status: InvoiceStatus;
  currency: string;
  subtotal_cents: number;
  discount_cents: number;
  total_cents: number;
  paid_cents: number;
  balance_cents: number;
  payer_type?: "self_pay" | "hmo";
  hmo_provider?: string;
  hmo_member_id?: string;
  hmo_covered_cents?: number;
  notes: string;
  issued_at?: string | null;
  voided_at?: string | null;
  created_by_name: string;
  created_at: string;
  updated_at: string;
  items: InvoiceLineItem[];
  payments: PaymentRecord[];
}

export interface BillableEncounter {
  encounter_id: string;
  hospital_patient_id: string;
  patient_name: string;
  patient_mrn: string;
  doctor_name: string;
  status: string;
  started_at: string;
  signed_at?: string | null;
  has_invoice: boolean;
}

export const billingApi = {
  listCatalog: (hospitalId: string, includeInactive = false) =>
    apiRequest<{ items: ServiceCatalogItem[] }>(
      `/api/v1/hospitals/${hospitalId}/billing/catalog${includeInactive ? "?include_inactive=true" : ""}`
    ),
  createCatalogItem: (
    hospitalId: string,
    body: {
      code?: string;
      name: string;
      category: BillingCategory;
      unit_price_cents: number;
      currency?: string;
    }
  ) =>
    apiRequest<{ item: ServiceCatalogItem }>(
      `/api/v1/hospitals/${hospitalId}/billing/catalog`,
      { method: "POST", body: JSON.stringify(body) }
    ),
  updateCatalogItem: (
    hospitalId: string,
    catalogId: string,
    body: Partial<{
      code: string;
      name: string;
      category: BillingCategory;
      unit_price_cents: number;
      is_active: boolean;
    }>
  ) =>
    apiRequest<{ item: ServiceCatalogItem }>(
      `/api/v1/hospitals/${hospitalId}/billing/catalog/${catalogId}`,
      { method: "PATCH", body: JSON.stringify(body) }
    ),
  listInvoices: (
    hospitalId: string,
    filters: { status?: string; patient_chart_id?: string } = {}
  ) => {
    const params = new URLSearchParams();
    if (filters.status) params.set("status", filters.status);
    if (filters.patient_chart_id)
      params.set("patient_chart_id", filters.patient_chart_id);
    const qs = params.toString();
    return apiRequest<{ invoices: Invoice[] }>(
      `/api/v1/hospitals/${hospitalId}/billing/invoices${qs ? `?${qs}` : ""}`
    );
  },
  listBillableEncounters: (hospitalId: string) =>
    apiRequest<{ encounters: BillableEncounter[] }>(
      `/api/v1/hospitals/${hospitalId}/billing/billable-encounters`
    ),
  getInvoice: (hospitalId: string, invoiceId: string) =>
    apiRequest<{ invoice: Invoice }>(
      `/api/v1/hospitals/${hospitalId}/billing/invoices/${invoiceId}`
    ),
  createInvoice: (
    hospitalId: string,
    body: {
      hospital_patient_id: string;
      encounter_id?: string;
      discount_cents?: number;
      payer_type?: "self_pay" | "hmo";
      hmo_provider?: string;
      hmo_member_id?: string;
      hmo_covered_cents?: number;
      notes?: string;
      issue_immediately?: boolean;
      items: Array<{
        service_catalog_id?: string;
        category: BillingCategory;
        description: string;
        quantity: number;
        unit_price_cents: number;
      }>;
    }
  ) =>
    apiRequest<{ invoice: Invoice }>(
      `/api/v1/hospitals/${hospitalId}/billing/invoices`,
      { method: "POST", body: JSON.stringify(body) }
    ),
  listHMOClaims: (hospitalId: string) =>
    apiRequest<{ claims: Invoice[]; total_claimed_cents: number }>(
      `/api/v1/hospitals/${hospitalId}/billing/hmo-claims`
    ),
  generateFromEncounter: (hospitalId: string, encounterId: string) =>
    apiRequest<{ invoice: Invoice }>(
      `/api/v1/hospitals/${hospitalId}/billing/encounters/${encounterId}/invoice`,
      { method: "POST" }
    ),
  addInvoiceItem: (
    hospitalId: string,
    invoiceId: string,
    body: {
      service_catalog_id?: string;
      category: BillingCategory;
      description: string;
      quantity: number;
      unit_price_cents: number;
    }
  ) =>
    apiRequest<{ invoice: Invoice }>(
      `/api/v1/hospitals/${hospitalId}/billing/invoices/${invoiceId}/items`,
      { method: "POST", body: JSON.stringify(body) }
    ),
  removeInvoiceItem: (
    hospitalId: string,
    invoiceId: string,
    itemId: string
  ) =>
    apiRequest<{ invoice: Invoice }>(
      `/api/v1/hospitals/${hospitalId}/billing/invoices/${invoiceId}/items/${itemId}`,
      { method: "DELETE" }
    ),
  issueInvoice: (hospitalId: string, invoiceId: string) =>
    apiRequest<{ invoice: Invoice }>(
      `/api/v1/hospitals/${hospitalId}/billing/invoices/${invoiceId}/issue`,
      { method: "POST" }
    ),
  voidInvoice: (hospitalId: string, invoiceId: string) =>
    apiRequest<{ invoice: Invoice }>(
      `/api/v1/hospitals/${hospitalId}/billing/invoices/${invoiceId}/void`,
      { method: "POST" }
    ),
  recordPayment: (
    hospitalId: string,
    invoiceId: string,
    body: {
      amount_cents: number;
      method: PaymentMethod;
      reference?: string;
      notes?: string;
    }
  ) =>
    apiRequest<{ payment: PaymentRecord; invoice: Invoice }>(
      `/api/v1/hospitals/${hospitalId}/billing/invoices/${invoiceId}/payments`,
      { method: "POST", body: JSON.stringify(body) }
    ),
  getPatientInvoices: () =>
    apiRequest<{ invoices: Invoice[] }>("/api/v1/patient/invoices"),
};

export interface StaffNotification {
  id: string;
  kind:
    | "appointment_booked"
    | "patient_checked_in"
    | "triage_ready"
    | "lab_released"
    | "pharmacy_order"
    | "pharmacy_ready"
    | "invoice_issued"
    | "info";
  title: string;
  body: string;
  link_path: string;
  read_at?: string | null;
  created_at: string;
}

export const notificationApi = {
  list: (hospitalId: string) =>
    apiRequest<{
      notifications: StaffNotification[];
      unread_count: number;
    }>(`/api/v1/hospitals/${hospitalId}/notifications`),
  markRead: (hospitalId: string, notificationId: string) =>
    apiRequest<{ ok: boolean }>(
      `/api/v1/hospitals/${hospitalId}/notifications/${notificationId}/read`,
      { method: "POST" }
    ),
  markAllRead: (hospitalId: string) =>
    apiRequest<{ ok: boolean }>(
      `/api/v1/hospitals/${hospitalId}/notifications/read-all`,
      { method: "POST" }
    ),
  listPatient: () =>
    apiRequest<{
      notifications: StaffNotification[];
      unread_count: number;
    }>("/api/v1/patient/notifications"),
  markPatientRead: (notificationId: string) =>
    apiRequest<{ ok: boolean }>(
      `/api/v1/patient/notifications/${notificationId}/read`,
      { method: "POST" }
    ),
  markAllPatientRead: () =>
    apiRequest<{ ok: boolean }>("/api/v1/patient/notifications/read-all", {
      method: "POST",
    }),
};
