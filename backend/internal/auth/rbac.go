package auth

// Staff roles scoped to a specific hospital_id.
const (
	RoleHospitalAdmin = "hospital_admin"
	RoleReceptionist  = "receptionist"
	RoleNurse         = "nurse"
	RoleDoctor        = "doctor"
	RoleLabTech       = "lab_tech"
	RolePharmacist    = "pharmacist"
)

// Explicit capabilities enforced by handlers (least privilege).
type Permission string

const (
	PermHospitalManage     Permission = "hospital.manage"
	PermStaffManage        Permission = "staff.manage"
	PermScheduleManage     Permission = "schedule.manage"
	PermPatientRegister    Permission = "patient.register"
	PermChartRead          Permission = "chart.read"
	PermAppointmentManage  Permission = "appointment.manage"
	PermAppointmentCheckIn Permission = "appointment.checkin"
	PermVitalsWrite        Permission = "vitals.write"
	PermEncounterWrite     Permission = "encounter.write"
	PermEncounterSign      Permission = "encounter.sign"
	PermPrescriptionWrite  Permission = "prescription.write"
	PermLabOrderWrite      Permission = "lab_order.write"
	PermLabResultWrite     Permission = "lab_result.write"
	PermPharmacyDispense   Permission = "pharmacy.dispense"
	PermBillingRead        Permission = "billing.read"
	PermBillingWrite       Permission = "billing.write"
	PermAuditRead          Permission = "audit.read"
)

var rolePermissions = map[string]map[Permission]bool{
	RoleHospitalAdmin: {
		PermHospitalManage:     true,
		PermStaffManage:        true,
		PermScheduleManage:     true,
		PermPatientRegister:    true,
		PermAppointmentManage:  true,
		PermAppointmentCheckIn: true,
		PermBillingRead:        true,
		PermBillingWrite:       true,
		PermAuditRead:          true,
	},
	RoleReceptionist: {
		PermScheduleManage:     true,
		PermPatientRegister:    true,
		PermAppointmentManage:  true,
		PermAppointmentCheckIn: true,
		PermBillingRead:        true,
		PermBillingWrite:       true,
	},
	RoleNurse: {
		PermPatientRegister:    true,
		PermChartRead:          true,
		PermAppointmentManage:  true,
		PermAppointmentCheckIn: true,
		PermVitalsWrite:        true,
	},
	RoleDoctor: {
		PermScheduleManage:     true,
		PermPatientRegister:    true,
		PermChartRead:          true,
		PermAppointmentManage:  true,
		PermAppointmentCheckIn: true,
		PermVitalsWrite:        true,
		PermEncounterWrite:     true,
		PermEncounterSign:      true,
		PermPrescriptionWrite:  true,
		PermLabOrderWrite:      true,
	},
	RoleLabTech: {
		PermLabResultWrite: true,
	},
	RolePharmacist: {
		PermPharmacyDispense: true,
	},
}

// HasPermission returns true if any of the user's roles in the active hospital grants perm.
func HasPermission(roles []string, perm Permission) bool {
	for _, r := range roles {
		if perms, ok := rolePermissions[r]; ok && perms[perm] {
			return true
		}
	}
	return false
}
