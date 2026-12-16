package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"careflow/backend/internal/auth"
	"careflow/backend/internal/config"
	"careflow/backend/internal/database"
)

const devPassword = "Password123!"

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config", "err", err)
		os.Exit(1)
	}
	if cfg.Env == "production" {
		slog.Error("refusing to run dev seeder in production")
		os.Exit(1)
	}

	ctx := context.Background()

	// Ensure schema is up to date first
	if err := database.ApplyMigrations(ctx, cfg.MigrationDatabaseURL); err != nil {
		slog.Error("apply migrations", "err", err)
		os.Exit(1)
	}

	// Connect with migration owner so we can seed across hospitals cleanly
	db, err := database.Connect(ctx, cfg.MigrationDatabaseURL)
	if err != nil {
		slog.Error("connect db", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	pwHash, err := auth.HashPassword(devPassword)
	if err != nil {
		slog.Error("hash dev password", "err", err)
		os.Exit(1)
	}

	// 1. Hospitals
	cityID := upsertHospital(ctx, db, "City General Hospital", "city-general", "14 Broad Street, Lagos", "+234 800 111 2222", "info@citygeneral.dev", "Africa/Lagos")
	sunriseID := upsertHospital(ctx, db, "Sunrise Specialist Clinic", "sunrise-clinic", "22 Ahmadu Bello Way, Abuja", "+234 800 333 4444", "hello@sunriseclinic.dev", "Africa/Lagos")

	// 2. Departments
	genMedID := upsertDepartment(ctx, db, cityID, "General Medicine")
	_ = upsertDepartment(ctx, db, cityID, "Pediatrics")
	labDeptID := upsertDepartment(ctx, db, cityID, "Laboratory")
	pharmDeptID := upsertDepartment(ctx, db, cityID, "Pharmacy")
	outpatientID := upsertDepartment(ctx, db, sunriseID, "Outpatient Care")

	// 3. Users & Roles
	_ = upsertUser(ctx, db, "admin@careflow.dev", "+2348000000001", "Platform Admin", pwHash, true, false)

	hospAdminID := upsertUser(ctx, db, "hospadmin@citygeneral.dev", "+2348000000002", "Dr. Chidi Okafor", pwHash, false, false)
	upsertMembership(ctx, db, cityID, hospAdminID, auth.RoleHospitalAdmin, nil, "")

	// Doctor belongs to BOTH hospitals and also has a patient profile so you can test switching workspaces & hospitals!
	doctorID := upsertUser(ctx, db, "doctor@citygeneral.dev", "+2348000000003", "Dr. Amina Bello", pwHash, false, true)
	upsertMembership(ctx, db, cityID, doctorID, auth.RoleDoctor, &genMedID, "MDCN-48210")
	upsertMembership(ctx, db, sunriseID, doctorID, auth.RoleDoctor, &outpatientID, "MDCN-48210")

	nurseID := upsertUser(ctx, db, "nurse@citygeneral.dev", "+2348000000004", "Nurse Grace Adeyemi", pwHash, false, false)
	upsertMembership(ctx, db, cityID, nurseID, auth.RoleNurse, &genMedID, "NMCN-19304")

	receptionID := upsertUser(ctx, db, "reception@citygeneral.dev", "+2348000000005", "Tunde Balogun", pwHash, false, false)
	upsertMembership(ctx, db, cityID, receptionID, auth.RoleReceptionist, nil, "")

	labID := upsertUser(ctx, db, "lab@citygeneral.dev", "+2348000000006", "Ibrahim Musa", pwHash, false, false)
	upsertMembership(ctx, db, cityID, labID, auth.RoleLabTech, &labDeptID, "MLSCN-7741")

	pharmID := upsertUser(ctx, db, "pharmacy@citygeneral.dev", "+2348000000007", "Ngozi Eze", pwHash, false, false)
	upsertMembership(ctx, db, cityID, pharmID, auth.RolePharmacist, &pharmDeptID, "PCN-5502")

	patientUserID := upsertUser(ctx, db, "patient@example.com", "+2348000000008", "Ada Obi", pwHash, false, true)

	// Link sample patient chart at City General Hospital (using staff RLS tx because FORCE RLS applies even to table owner)
	var patientProfileID uuid.UUID
	var adaChartID uuid.UUID
	if err := db.Pool.QueryRow(ctx, `SELECT id FROM patients WHERE user_id = $1`, patientUserID).Scan(&patientProfileID); err == nil {
		err = db.WithStaffTx(ctx, cityID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `
				INSERT INTO hospital_patients (hospital_id, patient_id, mrn, full_name, phone, email, blood_group, allergies)
				VALUES ($1, $2, 'CGH-00001', 'Ada Obi', '+2348000000008', 'patient@example.com', 'O+', '["Penicillin"]'::jsonb)
				ON CONFLICT (hospital_id, mrn) DO UPDATE SET full_name = EXCLUDED.full_name
				RETURNING id
			`, cityID, patientProfileID).Scan(&adaChartID)
		})
		if err != nil {
			slog.Warn("seed sample hospital_patient", "err", err)
		}
	}

	// 4. Seed weekly doctor schedules (Mon-Sat 08:00-17:00 at City General; Mon-Fri 09:00-16:00 at Sunrise)
	seedDoctorSchedules(ctx, db, cityID, doctorID, genMedID, []int{1, 2, 3, 4, 5, 6}, "08:00", "17:00", 30)
	seedDoctorSchedules(ctx, db, sunriseID, doctorID, outpatientID, []int{1, 2, 3, 4, 5}, "09:00", "16:00", 30)

	// 5. Seed one sample upcoming appointment for Ada Obi tomorrow at 10:00 Africa/Lagos
	if adaChartID != uuid.Nil {
		loc, err := time.LoadLocation("Africa/Lagos")
		if err != nil {
			loc = time.UTC
		}
		tomorrow := time.Now().In(loc).AddDate(0, 0, 1)
		if tomorrow.Weekday() == time.Sunday {
			tomorrow = tomorrow.AddDate(0, 0, 1)
		}
		apptStart := time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 10, 0, 0, 0, loc).UTC()
		apptEnd := apptStart.Add(30 * time.Minute)
		_ = db.WithStaffTx(ctx, cityID, func(tx pgx.Tx) error {
			_, execErr := tx.Exec(ctx, `
				INSERT INTO appointments (
					hospital_id, hospital_patient_id, doctor_user_id, department_id,
					scheduled_start, scheduled_end, status, reason_for_visit, booked_by_user_id
				)
				VALUES ($1, $2, $3, $4, $5, $6, 'scheduled', 'Routine blood pressure follow-up', $7)
				ON CONFLICT DO NOTHING
			`, cityID, adaChartID, doctorID, genMedID, apptStart, apptEnd, patientUserID)
			return execErr
		})

		// 6. Seed one signed encounter with an active Lab Order & Pharmacy Order so Phase 3 & 4 queues are ready to test
		seedSampleClinicalOrders(ctx, db, cityID, adaChartID, doctorID, nurseID)
	}

	// 7. Seed default billing service catalog items for City General Hospital
	seedServiceCatalog(ctx, db, cityID)

	fmt.Println("\nSeed complete! Dev password for all accounts:", devPassword)
	fmt.Println("  Patient Portal:      patient@example.com")
	fmt.Println("  Doctor (2 clinics):  doctor@citygeneral.dev")
	fmt.Println("  Nurse:               nurse@citygeneral.dev")
	fmt.Println("  Receptionist:        reception@citygeneral.dev")
	fmt.Println("  Lab Technician:      lab@citygeneral.dev")
	fmt.Println("  Pharmacist:          pharmacy@citygeneral.dev")
	fmt.Println("  Hospital Admin:      hospadmin@citygeneral.dev")
	fmt.Println("  Platform Admin:      admin@careflow.dev")
}

func upsertHospital(ctx context.Context, db *database.DB, name, slug, address, phone, email, tz string) uuid.UUID {
	var id uuid.UUID
	err := db.Pool.QueryRow(ctx, `
		INSERT INTO hospitals (name, slug, address, phone, email, timezone)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name
		RETURNING id
	`, name, slug, address, phone, email, tz).Scan(&id)
	if err != nil {
		slog.Error("upsert hospital", "slug", slug, "err", err)
		os.Exit(1)
	}
	return id
}

func upsertDepartment(ctx context.Context, db *database.DB, hospitalID uuid.UUID, name string) uuid.UUID {
	var id uuid.UUID
	err := db.Pool.QueryRow(ctx, `
		INSERT INTO departments (hospital_id, name)
		VALUES ($1, $2)
		ON CONFLICT (hospital_id, name) DO UPDATE SET is_active = TRUE
		RETURNING id
	`, hospitalID, name).Scan(&id)
	if err != nil {
		slog.Error("upsert department", "name", name, "err", err)
		os.Exit(1)
	}
	return id
}

func upsertUser(ctx context.Context, db *database.DB, email, phone, fullName, pwHash string, isPlatformAdmin, createPatient bool) uuid.UUID {
	var id uuid.UUID
	err := db.Pool.QueryRow(ctx, `
		INSERT INTO users (email, phone, password_hash, full_name, is_platform_admin)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (email) DO UPDATE SET full_name = EXCLUDED.full_name, is_platform_admin = EXCLUDED.is_platform_admin
		RETURNING id
	`, email, phone, pwHash, fullName, isPlatformAdmin).Scan(&id)
	if err != nil {
		slog.Error("upsert user", "email", email, "err", err)
		os.Exit(1)
	}
	if createPatient {
		_, err = db.Pool.Exec(ctx, `
			INSERT INTO patients (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING
		`, id)
		if err != nil {
			slog.Error("upsert patient profile", "email", email, "err", err)
			os.Exit(1)
		}
	}
	return id
}

func upsertMembership(ctx context.Context, db *database.DB, hospitalID, userID uuid.UUID, role string, deptID *uuid.UUID, license string) {
	_, err := db.Pool.Exec(ctx, `
		INSERT INTO hospital_memberships (hospital_id, user_id, role, department_id, license_number)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (hospital_id, user_id, role) DO UPDATE SET is_active = TRUE
	`, hospitalID, userID, role, deptID, license)
	if err != nil {
		slog.Error("upsert membership", "role", role, "err", err)
		os.Exit(1)
	}
}

func seedDoctorSchedules(ctx context.Context, db *database.DB, hospitalID, doctorID, deptID uuid.UUID, days []int, startTime, endTime string, slotMins int) {
	err := db.WithStaffTx(ctx, hospitalID, func(tx pgx.Tx) error {
		for _, dow := range days {
			if _, err := tx.Exec(ctx, `
				INSERT INTO doctor_schedules (hospital_id, doctor_user_id, department_id, day_of_week, start_time, end_time, slot_duration_mins)
				VALUES ($1, $2, $3, $4, $5::time, $6::time, $7)
				ON CONFLICT (hospital_id, doctor_user_id, day_of_week, start_time) DO NOTHING
			`, hospitalID, doctorID, deptID, dow, startTime, endTime, slotMins); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		slog.Error("seed doctor schedules", "err", err)
		os.Exit(1)
	}
}

func seedSampleClinicalOrders(ctx context.Context, db *database.DB, hospitalID, chartID, doctorID, nurseID uuid.UUID) {
	err := db.WithStaffTx(ctx, hospitalID, func(tx pgx.Tx) error {
		var existingCount int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM encounters WHERE hospital_patient_id = $1`, chartID).Scan(&existingCount); err != nil {
			return err
		}
		if existingCount > 0 {
			return nil
		}

		// 1. Insert draft encounter with triage vitals & SOAP note
		var encID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO encounters (
				hospital_id, hospital_patient_id, doctor_user_id, triage_nurse_user_id,
				vitals, chief_complaint, subjective, objective, assessment, plan, patient_summary, status
			)
			VALUES (
				$1, $2, $3, $4,
				'{"bp_systolic":"142","bp_diastolic":"88","temp_c":"36.7","pulse_bpm":"78","spo2_pct":"98","weight_kg":"68"}'::jsonb,
				'Mild morning headache and elevated home BP readings',
				'Patient reports intermittent occipital headaches over 5 days; home BP averaging 140/88 mmHg. No chest pain or visual changes.',
				'Alert, well-appearing. BP 142/88 mmHg seated, HR 78 bpm regular, lungs clear.',
				'Essential hypertension (stage 1), suboptimal control',
				'Start Amlodipine 5mg OD via hospital pharmacy. Order baseline Complete Blood Count & Renal Panel. Follow up in 2 weeks.',
				'Start Amlodipine 5mg once daily after breakfast. Reduce salt intake, monitor BP at home, and return in 2 weeks or sooner if severe headache/chest pain occurs.',
				'draft'
			)
			RETURNING id
		`, hospitalID, chartID, doctorID, nurseID).Scan(&encID); err != nil {
			return err
		}

		// 2. Insert internal hospital pharmacy prescription before signing
		var rxID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO prescriptions (
				hospital_id, encounter_id, hospital_patient_id, doctor_user_id,
				drug_name, dosage, frequency, route, duration, quantity, instructions, fulfillment_channel
			)
			VALUES (
				$1, $2, $3, $4,
				'Amlodipine', '5mg', 'Once daily', 'Oral', '30 days', '30 tablets',
				'Take 1 tablet every morning after breakfast', 'internal_pharmacy'
			)
			RETURNING id
		`, hospitalID, encID, chartID, doctorID).Scan(&rxID); err != nil {
			return err
		}

		// 3. Sign & lock encounter
		if _, err := tx.Exec(ctx, `
			UPDATE encounters
			SET status = 'signed', signed_by_user_id = $2, signed_at = NOW(), updated_at = NOW()
			WHERE id = $1
		`, encID, doctorID); err != nil {
			return err
		}

		// 4. Create active pharmacy order + line item
		var pharmOrderID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO pharmacy_orders (hospital_id, encounter_id, hospital_patient_id, status)
			VALUES ($1, $2, $3, 'ordered')
			RETURNING id
		`, hospitalID, encID, chartID).Scan(&pharmOrderID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO pharmacy_order_items (hospital_id, pharmacy_order_id, prescription_id, dispensed_quantity, status)
			VALUES ($1, $2, $3, '30 tablets', 'pending')
		`, hospitalID, pharmOrderID, rxID); err != nil {
			return err
		}

		// 5. Create sample urgent lab order
		_, err := tx.Exec(ctx, `
			INSERT INTO lab_orders (
				hospital_id, encounter_id, hospital_patient_id, ordered_by_user_id,
				test_name, test_code, priority, clinical_notes, status
			)
			VALUES (
				$1, $2, $3, $4,
				'Complete Blood Count (CBC)', 'CBC', 'urgent',
				'Baseline hematology workup prior to antihypertensive therapy', 'ordered'
			)
		`, hospitalID, encID, chartID, doctorID)
		return err
	})
	if err != nil {
		slog.Warn("seed sample clinical orders", "err", err)
	}
}

func seedServiceCatalog(ctx context.Context, db *database.DB, hospitalID uuid.UUID) {
	items := []struct {
		code, name, category string
		priceCents           int64
	}{
		{"CONS-GEN", "General Consultation", "consultation", 1500000},     // NGN 15,000.00
		{"CONS-SPEC", "Specialist Consultation", "consultation", 2500000}, // NGN 25,000.00
		{"LAB-CBC", "Complete Blood Count (CBC)", "lab", 850000},          // NGN 8,500.00
		{"LAB-MAL", "Malaria Parasite RDT", "lab", 350000},                // NGN 3,500.00
		{"RX-AML5", "Amlodipine", "pharmacy", 450000},                     // NGN 4,500.00
		{"PROC-DRESS", "Wound Dressing", "procedure", 500000},             // NGN 5,000.00
	}
	err := db.WithStaffTx(ctx, hospitalID, func(tx pgx.Tx) error {
		for _, it := range items {
			if _, err := tx.Exec(ctx, `
				INSERT INTO service_catalog (hospital_id, code, name, category, unit_price_cents, currency)
				VALUES ($1, $2, $3, $4, $5, 'NGN')
				ON CONFLICT (hospital_id, name) DO NOTHING
			`, hospitalID, it.code, it.name, it.category, it.priceCents); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		slog.Warn("seed service catalog", "err", err)
	}
}
