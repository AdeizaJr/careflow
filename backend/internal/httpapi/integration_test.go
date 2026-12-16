package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hospital-app/backend/internal/auth"
	"hospital-app/backend/internal/config"
	"hospital-app/backend/internal/database"
)

// TestEndToEndRBACAndCrossTenantWorkflow boots the full HTTP API against PostgreSQL (as app_user)
// and verifies every RBAC role, cross-tenant boundary, session revocation, clinical immutability,
// unreleased lab privacy, auto-generated pharmacy orders, and immutable audit logging.
//
// Runs when TEST_DATABASE_URL (connected as restricted app_user) is set.
func TestEndToEndRBACAndCrossTenantWorkflow(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("set TEST_DATABASE_URL (as app_user) to run full E2E RBAC & RLS integration test")
	}

	ctx := context.Background()
	db, err := database.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect db: %v", err)
	}
	defer db.Close()

	cfg := config.Config{
		Port:         "0",
		Env:          "test",
		AppOrigin:    "http://localhost:5173",
		DatabaseURL:  dbURL,
		CookieSecure: false,
		SessionTTL:   24 * time.Hour,
	}
	srv := NewServer(cfg, db)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Seed isolated test tenants & role accounts directly in PostgreSQL, cleaned up after test
	pwHash, err := auth.HashPassword("TestPass123!")
	if err != nil {
		t.Fatalf("hash test password: %v", err)
	}

	suffix := uuid.New().String()[:8]
	hospA := uuid.New()
	hospB := uuid.New()
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO hospitals (id, name, slug, timezone)
		VALUES ($1, 'E2E Hospital A', $2, 'UTC'), ($3, 'E2E Hospital B', $4, 'UTC')
	`, hospA, "e2e-a-"+suffix, hospB, "e2e-b-"+suffix)
	if err != nil {
		t.Fatalf("insert hospitals: %v", err)
	}

	createdUsers := make([]uuid.UUID, 0)
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM hospitals WHERE id IN ($1, $2)`, hospA, hospB)
		if len(createdUsers) > 0 {
			_, _ = db.Pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, createdUsers)
		}
	})

	createStaff := func(role string, hospitalID uuid.UUID) (uuid.UUID, string) {
		uid := uuid.New()
		email := fmt.Sprintf("%s-%s@e2e.local", role, uid.String()[:8])
		if _, err := db.Pool.Exec(ctx, `
			INSERT INTO users (id, email, password_hash, full_name)
			VALUES ($1, $2, $3, $4)
		`, uid, email, pwHash, "E2E "+role); err != nil {
			t.Fatalf("insert user %s: %v", role, err)
		}
		if _, err := db.Pool.Exec(ctx, `
			INSERT INTO hospital_memberships (hospital_id, user_id, role, is_active)
			VALUES ($1, $2, $3, TRUE)
		`, hospitalID, uid, role); err != nil {
			t.Fatalf("insert membership %s: %v", role, err)
		}
		createdUsers = append(createdUsers, uid)
		return uid, email
	}

	_, adminEmail := createStaff(auth.RoleHospitalAdmin, hospA)
	_, recepEmail := createStaff(auth.RoleReceptionist, hospA)
	_, nurseEmail := createStaff(auth.RoleNurse, hospA)
	_, doctorEmail := createStaff(auth.RoleDoctor, hospA)
	_, labEmail := createStaff(auth.RoleLabTech, hospA)
	_, pharmEmail := createStaff(auth.RolePharmacist, hospA)
	_, hospBDocEmail := createStaff(auth.RoleDoctor, hospB)

	newClient := func() *testHTTPClient {
		jar, _ := cookiejar.New(nil)
		return &testHTTPClient{t: t, baseURL: ts.URL, origin: cfg.AppOrigin, http: &http.Client{Jar: jar}}
	}

	login := func(email string) *testHTTPClient {
		c := newClient()
		resp, body := c.do(http.MethodPost, "/api/v1/auth/login", map[string]any{
			"email":    email,
			"password": "TestPass123!",
		})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("login %s failed (%d): %s", email, resp.StatusCode, body)
		}
		return c
	}

	adminClient := login(adminEmail)
	recepClient := login(recepEmail)
	nurseClient := login(nurseEmail)
	doctorClient := login(doctorEmail)
	labClient := login(labEmail)
	pharmClient := login(pharmEmail)
	hospBClient := login(hospBDocEmail)

	// 1. Register two global patients via public endpoint (Patient A & Patient B)
	patientAClient := newClient()
	ptAEmail := "pta-" + suffix + "@e2e.local"
	resp, body := patientAClient.do(http.MethodPost, "/api/v1/auth/register", map[string]any{
		"full_name": "Patient Alpha",
		"email":     ptAEmail,
		"password":  "TestPass123!",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register patient A failed (%d): %s", resp.StatusCode, body)
	}
	var regA struct {
		User struct {
			ID        uuid.UUID `json:"id"`
			PatientID uuid.UUID `json:"patient_id"`
		} `json:"user"`
	}
	_ = json.Unmarshal(body, &regA)
	createdUsers = append(createdUsers, regA.User.ID)

	patientBClient := newClient()
	ptBEmail := "ptb-" + suffix + "@e2e.local"
	resp, body = patientBClient.do(http.MethodPost, "/api/v1/auth/register", map[string]any{
		"full_name": "Patient Beta",
		"email":     ptBEmail,
		"password":  "TestPass123!",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register patient B failed (%d): %s", resp.StatusCode, body)
	}
	var regB struct {
		User struct {
			ID uuid.UUID `json:"id"`
		} `json:"user"`
	}
	_ = json.Unmarshal(body, &regB)
	createdUsers = append(createdUsers, regB.User.ID)

	// 2. Receptionist registers Patient Alpha at Hospital A (auto-linked by email)
	resp, body = recepClient.do(http.MethodPost, fmt.Sprintf("/api/v1/hospitals/%s/patients", hospA), map[string]any{
		"full_name":   "Patient Alpha",
		"email":       ptAEmail,
		"phone":       "+2348009990001",
		"blood_group": "O+",
		"allergies":   []string{"Penicillin"},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("receptionist register patient failed (%d): %s", resp.StatusCode, body)
	}
	var chartResp struct {
		Patient struct {
			ID string `json:"id"`
		} `json:"patient"`
	}
	_ = json.Unmarshal(body, &chartResp)
	chartID := chartResp.Patient.ID
	// Link Patient Alpha's global portal account to their Hospital A chart (as happens on online booking/claim)
	if err := db.WithStaffTx(ctx, hospA, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `UPDATE hospital_patients SET patient_id = $2 WHERE id = $1`, chartID, regA.User.PatientID)
		return execErr
	}); err != nil {
		t.Fatalf("link patient A chart: %v", err)
	}

	// Verify Receptionist CANNOT read encounters or audit logs
	if r, _ := recepClient.do(http.MethodGet, fmt.Sprintf("/api/v1/hospitals/%s/encounters", hospA), nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("RBAC BREACH: receptionist read encounters (%d)", r.StatusCode)
	}
	if r, _ := recepClient.do(http.MethodGet, fmt.Sprintf("/api/v1/hospitals/%s/audit-logs", hospA), nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("RBAC BREACH: receptionist read audit logs (%d)", r.StatusCode)
	}

	// Verify Cross-Tenant Isolation: Hospital B Doctor CANNOT access Hospital A patients
	if r, _ := hospBClient.do(http.MethodGet, fmt.Sprintf("/api/v1/hospitals/%s/patients", hospA), nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("TENANT BREACH: Hospital B doctor accessed Hospital A patients (%d)", r.StatusCode)
	}

	// 3. Nurse starts encounter & captures triage vitals; CANNOT write SOAP notes or sign
	resp, body = nurseClient.do(http.MethodPost, fmt.Sprintf("/api/v1/hospitals/%s/encounters", hospA), map[string]any{
		"hospital_patient_id": chartID,
		"chief_complaint":     "Fever and cough",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("nurse start encounter failed (%d): %s", resp.StatusCode, body)
	}
	var encCreate struct {
		EncounterID string `json:"encounter_id"`
	}
	_ = json.Unmarshal(body, &encCreate)
	encID := encCreate.EncounterID

	if r, b := nurseClient.do(http.MethodPatch, fmt.Sprintf("/api/v1/hospitals/%s/encounters/%s/vitals", hospA, encID), map[string]any{
		"chief_complaint": "Fever and cough",
		"vitals":          map[string]any{"bp_systolic": "118", "bp_diastolic": "76", "temp_c": "38.2"},
	}); r.StatusCode != http.StatusOK {
		t.Fatalf("nurse save vitals failed (%d): %s", r.StatusCode, b)
	}

	if r, _ := nurseClient.do(http.MethodPatch, fmt.Sprintf("/api/v1/hospitals/%s/encounters/%s/notes", hospA, encID), map[string]any{
		"assessment": "Nurse should not edit SOAP",
	}); r.StatusCode != http.StatusForbidden {
		t.Fatalf("RBAC BREACH: nurse edited SOAP note (%d)", r.StatusCode)
	}
	if r, _ := nurseClient.do(http.MethodPost, fmt.Sprintf("/api/v1/hospitals/%s/encounters/%s/sign", hospA, encID), nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("RBAC BREACH: nurse signed encounter (%d)", r.StatusCode)
	}

	// 4. Doctor writes SOAP draft, adds internal Rx & urgent Lab Order
	if r, b := doctorClient.do(http.MethodPatch, fmt.Sprintf("/api/v1/hospitals/%s/encounters/%s/notes", hospA, encID), map[string]any{
		"chief_complaint": "Fever and cough",
		"subjective":      "2-day fever and dry cough",
		"objective":       "Temp 38.2C, clear chest",
		"assessment":      "Viral URI — rule out bacterial infection",
		"plan":            "Paracetamol 500mg + CBC lab test",
		"patient_summary": "Rest, hydrate, take Paracetamol if fever persists.",
	}); r.StatusCode != http.StatusOK {
		t.Fatalf("doctor save SOAP failed (%d): %s", r.StatusCode, b)
	}

	if r, b := doctorClient.do(http.MethodPost, fmt.Sprintf("/api/v1/hospitals/%s/encounters/%s/prescriptions", hospA, encID), map[string]any{
		"drug_name":           "Paracetamol",
		"dosage":              "500mg",
		"frequency":           "Every 8 hours PRN",
		"route":               "Oral",
		"duration":            "5 days",
		"quantity":            "15 tablets",
		"fulfillment_channel": "internal_pharmacy",
	}); r.StatusCode != http.StatusCreated {
		t.Fatalf("doctor add prescription failed (%d): %s", r.StatusCode, b)
	}

	resp, body = doctorClient.do(http.MethodPost, fmt.Sprintf("/api/v1/hospitals/%s/encounters/%s/lab-orders", hospA, encID), map[string]any{
		"test_name":      "Complete Blood Count",
		"test_code":      "CBC",
		"priority":       "urgent",
		"clinical_notes": "Rule out leukocytosis",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("doctor create lab order failed (%d): %s", resp.StatusCode, body)
	}
	var labCreate struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(body, &labCreate)
	labOrderID := labCreate.ID

	// Patient A MUST NOT see unsigned draft visit yet
	_, body = patientAClient.do(http.MethodGet, "/api/v1/patient/records", nil)
	var preSignRecords struct {
		Visits []any `json:"visits"`
	}
	_ = json.Unmarshal(body, &preSignRecords)
	if len(preSignRecords.Visits) != 0 {
		t.Fatalf("PRIVACY BREACH: patient saw %d unsigned visit(s)", len(preSignRecords.Visits))
	}

	// 5. Doctor signs encounter -> locks SOAP & auto-creates pharmacy order
	resp, body = doctorClient.do(http.MethodPost, fmt.Sprintf("/api/v1/hospitals/%s/encounters/%s/sign", hospA, encID), nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("doctor sign failed (%d): %s", resp.StatusCode, body)
	}
	var signResp struct {
		PharmacyOrderCreated bool `json:"pharmacy_order_created"`
	}
	_ = json.Unmarshal(body, &signResp)
	if !signResp.PharmacyOrderCreated {
		t.Fatal("expected pharmacy_order_created=true when signing encounter with internal_pharmacy Rx")
	}

	// Editing signed note MUST fail (409 ENCOUNTER_LOCKED), while addendum succeeds
	if r, _ := doctorClient.do(http.MethodPatch, fmt.Sprintf("/api/v1/hospitals/%s/encounters/%s/notes", hospA, encID), map[string]any{
		"assessment": "Tampered",
	}); r.StatusCode != http.StatusConflict {
		t.Fatalf("IMMUTABILITY BREACH: editing signed encounter returned %d, want 409", r.StatusCode)
	}
	if r, b := doctorClient.do(http.MethodPost, fmt.Sprintf("/api/v1/hospitals/%s/encounters/%s/addenda", hospA, encID), map[string]any{
		"content": "Patient advised to return if fever > 39C.",
	}); r.StatusCode != http.StatusCreated {
		t.Fatalf("doctor addendum failed (%d): %s", r.StatusCode, b)
	}

	// Doctor CANNOT record lab results or dispense pharmacy or read audit logs
	if r, _ := doctorClient.do(http.MethodPost, fmt.Sprintf("/api/v1/hospitals/%s/lab-orders/%s/results", hospA, labOrderID), map[string]any{
		"parameter_name": "WBC", "result_value": "7.5", "flag": "normal",
	}); r.StatusCode != http.StatusForbidden {
		t.Fatalf("RBAC BREACH: doctor recorded lab result (%d)", r.StatusCode)
	}
	if r, _ := doctorClient.do(http.MethodGet, fmt.Sprintf("/api/v1/hospitals/%s/audit-logs", hospA), nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("RBAC BREACH: doctor read audit logs (%d)", r.StatusCode)
	}

	// 6. Lab Tech processes order, enters result; verify Patient A cannot see unreleased result, then release
	if r, _ := labClient.do(http.MethodGet, fmt.Sprintf("/api/v1/hospitals/%s/encounters", hospA), nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("RBAC BREACH: lab_tech read full encounters (%d)", r.StatusCode)
	}
	if r, _ := labClient.do(http.MethodGet, fmt.Sprintf("/api/v1/hospitals/%s/patients", hospA), nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("RBAC BREACH: lab_tech listed hospital patients (%d)", r.StatusCode)
	}
	if r, _ := labClient.do(http.MethodGet, fmt.Sprintf("/api/v1/hospitals/%s/appointments", hospA), nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("RBAC BREACH: lab_tech listed hospital appointments (%d)", r.StatusCode)
	}
	if r, b := labClient.do(http.MethodPatch, fmt.Sprintf("/api/v1/hospitals/%s/lab-orders/%s/status", hospA, labOrderID), map[string]any{
		"status": "sample_collected",
	}); r.StatusCode != http.StatusOK {
		t.Fatalf("lab collect sample failed (%d): %s", r.StatusCode, b)
	}
	if r, b := labClient.do(http.MethodPost, fmt.Sprintf("/api/v1/hospitals/%s/lab-orders/%s/results", hospA, labOrderID), map[string]any{
		"parameter_name":  "WBC",
		"result_value":    "12.4",
		"unit":            "x10^9/L",
		"reference_range": "4.0-11.0",
		"flag":            "abnormal",
	}); r.StatusCode != http.StatusCreated {
		t.Fatalf("lab add result failed (%d): %s", r.StatusCode, b)
	}

	// Before release, Patient A MUST see 0 results on this lab order
	_, body = patientAClient.do(http.MethodGet, "/api/v1/patient/records", nil)
	var midRecords struct {
		LabOrders []struct {
			ID      string `json:"id"`
			Results []any  `json:"results"`
		} `json:"lab_orders"`
	}
	_ = json.Unmarshal(body, &midRecords)
	if len(midRecords.LabOrders) != 1 || len(midRecords.LabOrders[0].Results) != 0 {
		t.Fatalf("PRIVACY BREACH: expected 1 lab order with 0 unreleased results, got %s", body)
	}

	// Release to patient
	if r, b := labClient.do(http.MethodPost, fmt.Sprintf("/api/v1/hospitals/%s/lab-orders/%s/release", hospA, labOrderID), nil); r.StatusCode != http.StatusOK {
		t.Fatalf("lab release failed (%d): %s", r.StatusCode, b)
	}

	// 7. Pharmacist lists auto-created order, verifies allergy banner data, updates item & dispenses
	if r, _ := pharmClient.do(http.MethodGet, fmt.Sprintf("/api/v1/hospitals/%s/encounters", hospA), nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("RBAC BREACH: pharmacist read full encounters (%d)", r.StatusCode)
	}
	if r, _ := pharmClient.do(http.MethodGet, fmt.Sprintf("/api/v1/hospitals/%s/patients", hospA), nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("RBAC BREACH: pharmacist listed hospital patients (%d)", r.StatusCode)
	}
	if r, _ := pharmClient.do(http.MethodGet, fmt.Sprintf("/api/v1/hospitals/%s/appointments", hospA), nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("RBAC BREACH: pharmacist listed hospital appointments (%d)", r.StatusCode)
	}
	resp, body = pharmClient.do(http.MethodGet, fmt.Sprintf("/api/v1/hospitals/%s/pharmacy-orders", hospA), nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("pharmacist list orders failed (%d): %s", resp.StatusCode, body)
	}
	var pharmList struct {
		PharmacyOrders []struct {
			ID               string   `json:"id"`
			PatientAllergies []string `json:"patient_allergies"`
			Items            []struct {
				ID string `json:"id"`
			} `json:"items"`
		} `json:"pharmacy_orders"`
	}
	_ = json.Unmarshal(body, &pharmList)
	if len(pharmList.PharmacyOrders) != 1 || len(pharmList.PharmacyOrders[0].Items) != 1 {
		t.Fatalf("expected 1 auto-created pharmacy order with 1 item, got %s", body)
	}
	if len(pharmList.PharmacyOrders[0].PatientAllergies) != 1 || pharmList.PharmacyOrders[0].PatientAllergies[0] != "Penicillin" {
		t.Fatalf("expected Penicillin allergy on pharmacy order, got %v", pharmList.PharmacyOrders[0].PatientAllergies)
	}
	pharmOrderID := pharmList.PharmacyOrders[0].ID
	pharmItemID := pharmList.PharmacyOrders[0].Items[0].ID

	// Update item (auto-advances ordered -> preparing), then mark ready -> dispensed
	if r, b := pharmClient.do(http.MethodPatch, fmt.Sprintf("/api/v1/hospitals/%s/pharmacy-orders/%s/items/%s", hospA, pharmOrderID, pharmItemID), map[string]any{
		"status":             "dispensed",
		"dispensed_quantity": "15 tablets",
		"counseling_notes":   "Take with water after meals",
	}); r.StatusCode != http.StatusOK {
		t.Fatalf("pharmacist update item failed (%d): %s", r.StatusCode, b)
	}
	if r, b := pharmClient.do(http.MethodPatch, fmt.Sprintf("/api/v1/hospitals/%s/pharmacy-orders/%s/status", hospA, pharmOrderID), map[string]any{
		"status": "ready",
	}); r.StatusCode != http.StatusOK {
		t.Fatalf("pharmacist mark ready failed (%d): %s", r.StatusCode, b)
	}
	if r, b := pharmClient.do(http.MethodPatch, fmt.Sprintf("/api/v1/hospitals/%s/pharmacy-orders/%s/status", hospA, pharmOrderID), map[string]any{
		"status": "dispensed",
	}); r.StatusCode != http.StatusOK {
		t.Fatalf("pharmacist mark dispensed failed (%d): %s", r.StatusCode, b)
	}

	// 8. Patient A sees complete released record; Patient B sees ZERO rows
	_, body = patientAClient.do(http.MethodGet, "/api/v1/patient/records", nil)
	var finalA struct {
		Visits         []any `json:"visits"`
		Prescriptions  []any `json:"prescriptions"`
		LabOrders      []struct {
			Results []any `json:"results"`
		} `json:"lab_orders"`
		PharmacyOrders []struct {
			Status string `json:"status"`
		} `json:"pharmacy_orders"`
	}
	_ = json.Unmarshal(body, &finalA)
	if len(finalA.Visits) != 1 || len(finalA.Prescriptions) != 1 || len(finalA.LabOrders) != 1 || len(finalA.LabOrders[0].Results) != 1 || len(finalA.PharmacyOrders) != 1 || finalA.PharmacyOrders[0].Status != "dispensed" {
		t.Fatalf("unexpected final patient A records: %s", body)
	}

	_, bodyB := patientBClient.do(http.MethodGet, "/api/v1/patient/records", nil)
	var finalB struct {
		Visits         []any `json:"visits"`
		Prescriptions  []any `json:"prescriptions"`
		LabOrders      []any `json:"lab_orders"`
		PharmacyOrders []any `json:"pharmacy_orders"`
	}
	_ = json.Unmarshal(bodyB, &finalB)
	if len(finalB.Visits) != 0 || len(finalB.Prescriptions) != 0 || len(finalB.LabOrders) != 0 || len(finalB.PharmacyOrders) != 0 {
		t.Fatalf("PATIENT ISOLATION BREACH: Patient B saw Patient A's records: %s", bodyB)
	}

	// 9. Hospital Admin can read & filter immutable audit logs (and Hospital B cannot)
	resp, body = adminClient.do(http.MethodGet, fmt.Sprintf("/api/v1/hospitals/%s/audit-logs?resource_type=lab_order", hospA), nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin read audit logs failed (%d): %s", resp.StatusCode, body)
	}
	var auditResp struct {
		AuditLogs []struct {
			Action string `json:"action"`
		} `json:"audit_logs"`
	}
	_ = json.Unmarshal(body, &auditResp)
	if len(auditResp.AuditLogs) == 0 {
		t.Fatal("expected hospital admin to see recorded lab_order audit entries")
	}
	if r, _ := hospBClient.do(http.MethodGet, fmt.Sprintf("/api/v1/hospitals/%s/audit-logs", hospA), nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("TENANT BREACH: Hospital B accessed Hospital A audit logs (%d)", r.StatusCode)
	}

	// 10. Session Revocation: logout-all invalidates all active sessions for the user
	secondSession := login(doctorEmail)
	if r, _ := secondSession.do(http.MethodPost, "/api/v1/auth/logout-all", nil); r.StatusCode != http.StatusOK {
		t.Fatalf("logout-all failed (%d)", r.StatusCode)
	}
	if r, _ := doctorClient.do(http.MethodGet, "/api/v1/auth/me", nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("SESSION REVOCATION BREACH: first session still accepted after logout-all (%d)", r.StatusCode)
	}
}

type testHTTPClient struct {
	t       *testing.T
	baseURL string
	origin  string
	http    *http.Client
}

func (c *testHTTPClient) do(method, path string, payload any) (*http.Response, []byte) {
	c.t.Helper()
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			c.t.Fatalf("marshal payload: %v", err)
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.baseURL+path, bodyReader)
	if err != nil {
		c.t.Fatalf("new request: %v", err)
	}
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Origin", c.origin)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s failed: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp, data
}
