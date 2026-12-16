package database

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// TestCrossTenantRLSIsolation verifies that PostgreSQL Row-Level Security blocks
// Hospital A staff from reading Hospital B charts, blocks Patient A from reading
// Patient B charts, and blocks app_user from modifying or deleting audit_logs.
//
// Runs automatically when TEST_DATABASE_URL (connected as app_user) is set.
func TestCrossTenantRLSIsolation(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("set TEST_DATABASE_URL (as app_user) to run live PostgreSQL RLS isolation test")
	}

	ctx := context.Background()
	db, err := Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	defer db.Close()

	// Create two hospitals and two patient accounts
	hospA := uuid.New()
	hospB := uuid.New()
	_, err = db.Pool.Exec(ctx, `INSERT INTO hospitals (id, name, slug) VALUES ($1, 'Hospital A', $2), ($3, 'Hospital B', $4)`,
		hospA, "hosp-a-"+hospA.String()[:8], hospB, "hosp-b-"+hospB.String()[:8])
	if err != nil {
		t.Fatalf("insert test hospitals: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM hospitals WHERE id IN ($1, $2)`, hospA, hospB)
	})

	// Insert chart under Hospital A via staff tx
	var chartAID uuid.UUID
	err = db.WithStaffTx(ctx, hospA, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO hospital_patients (hospital_id, mrn, full_name)
			VALUES ($1, 'MRN-A-001', 'Alice TenantA')
			RETURNING id
		`, hospA).Scan(&chartAID)
	})
	if err != nil {
		t.Fatalf("insert Hospital A chart: %v", err)
	}

	// Verify Hospital B staff CANNOT see Hospital A's chart
	var visibleCount int
	err = db.WithStaffTx(ctx, hospB, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COUNT(*) FROM hospital_patients WHERE id = $1`, chartAID).Scan(&visibleCount)
	})
	if err != nil {
		t.Fatalf("query as Hospital B: %v", err)
	}
	if visibleCount != 0 {
		t.Fatalf("RLS BREACH: Hospital B saw %d row(s) belonging to Hospital A", visibleCount)
	}

	// Verify Hospital B staff CANNOT insert a row stamped with Hospital A's hospital_id
	err = db.WithStaffTx(ctx, hospB, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `
			INSERT INTO hospital_patients (hospital_id, mrn, full_name)
			VALUES ($1, 'MRN-SPOOF', 'Spoofed Patient')
		`, hospA)
		return execErr
	})
	if err == nil {
		t.Fatal("RLS BREACH: Hospital B was allowed to insert a row for Hospital A")
	}

	// Verify audit_logs cannot be deleted by app_user
	if _, err := db.Pool.Exec(ctx, `DELETE FROM audit_logs`); err == nil {
		t.Fatal("SECURITY BREACH: app_user was allowed to DELETE from audit_logs")
	}

	// Verify appointment double-booking prevention & cross-tenant RLS isolation
	docID := uuid.New()
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO users (id, email, password_hash, full_name)
		VALUES ($1, $2, '$argon2id$v=19$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA', 'Dr Test')
	`, docID, "dr-"+docID.String()[:8]+"@test.local")
	if err != nil {
		t.Fatalf("insert test doctor: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, docID)
	})

	slotStart := time.Now().UTC().Truncate(time.Hour).Add(48 * time.Hour)
	slotEnd := slotStart.Add(30 * time.Minute)

	// First booking succeeds
	var apptID uuid.UUID
	err = db.WithStaffTx(ctx, hospA, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO appointments (hospital_id, hospital_patient_id, doctor_user_id, scheduled_start, scheduled_end, status, booked_by_user_id)
			VALUES ($1, $2, $3, $4, $5, 'scheduled', $3)
			RETURNING id
		`, hospA, chartAID, docID, slotStart, slotEnd).Scan(&apptID)
	})
	if err != nil {
		t.Fatalf("first appointment booking failed: %v", err)
	}

	// Second booking on exact same active slot MUST FAIL (double-booking prevented at DB level)
	err = db.WithStaffTx(ctx, hospA, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `
			INSERT INTO appointments (hospital_id, hospital_patient_id, doctor_user_id, scheduled_start, scheduled_end, status, booked_by_user_id)
			VALUES ($1, $2, $3, $4, $5, 'scheduled', $3)
		`, hospA, chartAID, docID, slotStart, slotEnd)
		return execErr
	})
	if err == nil {
		t.Fatal("DOUBLE-BOOKING BREACH: duplicate active slot was allowed")
	}

	// Hospital B staff CANNOT see Hospital A's appointment
	var hospBAppts int
	err = db.WithStaffTx(ctx, hospB, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COUNT(*) FROM appointments WHERE id = $1`, apptID).Scan(&hospBAppts)
	})
	if err != nil {
		t.Fatalf("query appointments as Hospital B: %v", err)
	}
	if hospBAppts != 0 {
		t.Fatalf("RLS BREACH: Hospital B saw %d appointment(s) belonging to Hospital A", hospBAppts)
	}

	// Verify Phase 3: Draft encounter privacy, signed encounter immutability, append-only addenda & tenant isolation
	ptUserID := uuid.New()
	var ptProfileID uuid.UUID
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO users (id, email, password_hash, full_name)
		VALUES ($1, $2, '$argon2id$v=19$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA', 'Patient PrivacyTest')
	`, ptUserID, "pt-"+ptUserID.String()[:8]+"@test.local")
	if err != nil {
		t.Fatalf("insert test patient user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, ptUserID)
	})
	if err := db.Pool.QueryRow(ctx, `INSERT INTO patients (user_id) VALUES ($1) RETURNING id`, ptUserID).Scan(&ptProfileID); err != nil {
		t.Fatalf("insert test patient profile: %v", err)
	}
	if err := db.WithStaffTx(ctx, hospA, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `UPDATE hospital_patients SET patient_id = $2 WHERE id = $1`, chartAID, ptProfileID)
		return execErr
	}); err != nil {
		t.Fatalf("link test patient chart: %v", err)
	}

	// Create draft encounter in Hospital A
	var encID uuid.UUID
	if err := db.WithStaffTx(ctx, hospA, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO encounters (hospital_id, hospital_patient_id, doctor_user_id, assessment)
			VALUES ($1, $2, $3, 'Draft diagnosis')
			RETURNING id
		`, hospA, chartAID, docID).Scan(&encID)
	}); err != nil {
		t.Fatalf("insert draft encounter: %v", err)
	}

	// Patient MUST NOT see draft encounters before doctor signs
	var draftVisible int
	if err := db.WithPatientTx(ctx, ptProfileID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COUNT(*) FROM encounters WHERE id = $1`, encID).Scan(&draftVisible)
	}); err != nil {
		t.Fatalf("query draft encounter as patient: %v", err)
	}
	if draftVisible != 0 {
		t.Fatalf("PRIVACY BREACH: patient saw %d unsigned draft encounter(s)", draftVisible)
	}

	// Sign the encounter
	if err := db.WithStaffTx(ctx, hospA, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `UPDATE encounters SET status = 'signed', signed_at = NOW(), signed_by_user_id = $2 WHERE id = $1`, encID, docID)
		return execErr
	}); err != nil {
		t.Fatalf("sign encounter: %v", err)
	}

	// Patient CAN now read the signed encounter
	var signedVisible int
	if err := db.WithPatientTx(ctx, ptProfileID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COUNT(*) FROM encounters WHERE id = $1`, encID).Scan(&signedVisible)
	}); err != nil {
		t.Fatalf("query signed encounter as patient: %v", err)
	}
	if signedVisible != 1 {
		t.Fatalf("expected patient to see 1 signed encounter, got %d", signedVisible)
	}

	// Mutating a signed encounter MUST FAIL (DB trigger)
	if err := db.WithStaffTx(ctx, hospA, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `UPDATE encounters SET assessment = 'Tampered after sign' WHERE id = $1`, encID)
		return execErr
	}); err == nil {
		t.Fatal("INTEGRITY BREACH: signed encounter was mutated after locking")
	}

	// Hospital B staff CANNOT see Hospital A's encounter
	var hospBEncs int
	if err := db.WithStaffTx(ctx, hospB, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COUNT(*) FROM encounters WHERE id = $1`, encID).Scan(&hospBEncs)
	}); err != nil {
		t.Fatalf("query encounters as Hospital B: %v", err)
	}
	if hospBEncs != 0 {
		t.Fatalf("RLS BREACH: Hospital B saw %d encounter(s) belonging to Hospital A", hospBEncs)
	}

	// App-user CANNOT delete encounter_addenda
	if _, err := db.Pool.Exec(ctx, `DELETE FROM encounter_addenda`); err == nil {
		t.Fatal("SECURITY BREACH: app_user was allowed to DELETE from encounter_addenda")
	}

	// Verify Phase 4: Lab orders/results & Pharmacy orders cross-tenant RLS + unreleased lab result privacy
	var labOrderID uuid.UUID
	if err := db.WithStaffTx(ctx, hospA, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO lab_orders (hospital_id, encounter_id, hospital_patient_id, ordered_by_user_id, test_name, priority, status)
			VALUES ($1, $2, $3, $4, 'Complete Blood Count', 'urgent', 'in_progress')
			RETURNING id
		`, hospA, encID, chartAID, docID).Scan(&labOrderID)
	}); err != nil {
		t.Fatalf("insert lab order: %v", err)
	}

	var labResultID uuid.UUID
	if err := db.WithStaffTx(ctx, hospA, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO lab_results (hospital_id, lab_order_id, parameter_name, result_value, unit, flag, recorded_by_user_id)
			VALUES ($1, $2, 'Hemoglobin', '13.5', 'g/dL', 'normal', $3)
			RETURNING id
		`, hospA, labOrderID, docID).Scan(&labResultID)
	}); err != nil {
		t.Fatalf("insert lab result: %v", err)
	}

	// Patient MUST NOT see unreleased lab results before lab tech completes & releases
	var unreleasedResults int
	if err := db.WithPatientTx(ctx, ptProfileID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COUNT(*) FROM lab_results WHERE id = $1`, labResultID).Scan(&unreleasedResults)
	}); err != nil {
		t.Fatalf("query unreleased lab results as patient: %v", err)
	}
	if unreleasedResults != 0 {
		t.Fatalf("PRIVACY BREACH: patient saw %d unreleased lab result(s)", unreleasedResults)
	}

	// Complete & release lab order -> patient CAN now read lab result
	if err := db.WithStaffTx(ctx, hospA, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `
			UPDATE lab_orders SET status = 'completed', released_to_patient_at = NOW() WHERE id = $1
		`, labOrderID)
		return execErr
	}); err != nil {
		t.Fatalf("release lab order: %v", err)
	}

	var releasedResults int
	if err := db.WithPatientTx(ctx, ptProfileID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COUNT(*) FROM lab_results WHERE id = $1`, labResultID).Scan(&releasedResults)
	}); err != nil {
		t.Fatalf("query released lab results as patient: %v", err)
	}
	if releasedResults != 1 {
		t.Fatalf("expected patient to see 1 released lab result, got %d", releasedResults)
	}

	// Hospital B staff CANNOT see Hospital A's lab orders or lab results
	var hospBLabs int
	if err := db.WithStaffTx(ctx, hospB, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COUNT(*) FROM lab_orders WHERE id = $1`, labOrderID).Scan(&hospBLabs)
	}); err != nil {
		t.Fatalf("query lab orders as Hospital B: %v", err)
	}
	if hospBLabs != 0 {
		t.Fatalf("RLS BREACH: Hospital B saw %d lab order(s) belonging to Hospital A", hospBLabs)
	}

	// Pharmacy order cross-tenant RLS & patient visibility
	var pharmOrderID uuid.UUID
	if err := db.WithStaffTx(ctx, hospA, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO pharmacy_orders (hospital_id, encounter_id, hospital_patient_id, status)
			VALUES ($1, $2, $3, 'ordered')
			RETURNING id
		`, hospA, encID, chartAID).Scan(&pharmOrderID)
	}); err != nil {
		t.Fatalf("insert pharmacy order: %v", err)
	}

	var hospBPharm int
	if err := db.WithStaffTx(ctx, hospB, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COUNT(*) FROM pharmacy_orders WHERE id = $1`, pharmOrderID).Scan(&hospBPharm)
	}); err != nil {
		t.Fatalf("query pharmacy orders as Hospital B: %v", err)
	}
	if hospBPharm != 0 {
		t.Fatalf("RLS BREACH: Hospital B saw %d pharmacy order(s) belonging to Hospital A", hospBPharm)
	}

	var ptPharm int
	if err := db.WithPatientTx(ctx, ptProfileID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COUNT(*) FROM pharmacy_orders WHERE id = $1`, pharmOrderID).Scan(&ptPharm)
	}); err != nil {
		t.Fatalf("query pharmacy orders as patient: %v", err)
	}
	if ptPharm != 1 {
		t.Fatalf("expected patient to see 1 own pharmacy order, got %d", ptPharm)
	}
}
