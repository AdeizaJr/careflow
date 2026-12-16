package auth

import "testing"

func TestRBACPermissions(t *testing.T) {
	cases := []struct {
		name  string
		roles []string
		perm  Permission
		want  bool
	}{
		{"doctor can sign encounter", []string{RoleDoctor}, PermEncounterSign, true},
		{"nurse cannot sign encounter", []string{RoleNurse}, PermEncounterSign, false},
		{"nurse can write vitals", []string{RoleNurse}, PermVitalsWrite, true},
		{"receptionist cannot read clinical chart", []string{RoleReceptionist}, PermChartRead, false},
		{"receptionist can check in patients", []string{RoleReceptionist}, PermAppointmentCheckIn, true},
		{"lab tech can write lab results", []string{RoleLabTech}, PermLabResultWrite, true},
		{"lab tech cannot dispense pharmacy", []string{RoleLabTech}, PermPharmacyDispense, false},
		{"pharmacist can dispense", []string{RolePharmacist}, PermPharmacyDispense, true},
		{"hospital admin can read audit logs", []string{RoleHospitalAdmin}, PermAuditRead, true},
		{"hospital admin can write billing", []string{RoleHospitalAdmin}, PermBillingWrite, true},
		{"receptionist can write billing", []string{RoleReceptionist}, PermBillingWrite, true},
		{"nurse cannot write billing", []string{RoleNurse}, PermBillingWrite, false},
		{"doctor cannot read audit logs", []string{RoleDoctor}, PermAuditRead, false},
		{"multi-role grants union", []string{RoleDoctor, RoleHospitalAdmin}, PermStaffManage, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := HasPermission(tc.roles, tc.perm); got != tc.want {
				t.Fatalf("HasPermission(%v, %s) = %v, want %v", tc.roles, tc.perm, got, tc.want)
			}
		})
	}
}
