package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"careflow/backend/internal/audit"
	"careflow/backend/internal/auth"
)

type emergencyContact struct {
	Name         string `json:"name"`
	Phone        string `json:"phone"`
	Relationship string `json:"relationship"`
}

type hospitalPatientDTO struct {
	ID                uuid.UUID        `json:"id"`
	HospitalID        uuid.UUID        `json:"hospital_id"`
	PatientID         *uuid.UUID       `json:"patient_id,omitempty"`
	MRN               string           `json:"mrn"`
	FullName          string           `json:"full_name"`
	DateOfBirth       *string          `json:"date_of_birth,omitempty"`
	Sex               string           `json:"sex"`
	Phone             string           `json:"phone"`
	Email             string           `json:"email"`
	BloodGroup        string           `json:"blood_group"`
	Allergies         []string         `json:"allergies"`
	ChronicConditions []string         `json:"chronic_conditions"`
	EmergencyContact  emergencyContact `json:"emergency_contact"`
	CreatedAt         time.Time        `json:"created_at"`
	UpdatedAt         time.Time        `json:"updated_at"`
}

type upsertHospitalPatientRequest struct {
	MRN               string           `json:"mrn"`
	FullName          string           `json:"full_name"`
	DateOfBirth       string           `json:"date_of_birth"` // YYYY-MM-DD or ""
	Sex               string           `json:"sex"`
	Phone             string           `json:"phone"`
	Email             string           `json:"email"`
	BloodGroup        string           `json:"blood_group"`
	Allergies         []string         `json:"allergies"`
	ChronicConditions []string         `json:"chronic_conditions"`
	EmergencyContact  emergencyContact `json:"emergency_contact"`
}

func cleanStringList(items []string) []string {
	out := make([]string, 0, len(items))
	seen := make(map[string]bool)
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if !seen[key] {
			seen[key] = true
			out = append(out, trimmed)
		}
	}
	return out
}

func scanHospitalPatient(row pgx.Row) (hospitalPatientDTO, error) {
	var p hospitalPatientDTO
	var dob *time.Time
	var allergiesRaw, conditionsRaw, ecRaw []byte

	err := row.Scan(
		&p.ID, &p.HospitalID, &p.PatientID, &p.MRN, &p.FullName,
		&dob, &p.Sex, &p.Phone, &p.Email, &p.BloodGroup,
		&allergiesRaw, &conditionsRaw, &ecRaw,
		&p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return p, err
	}
	if dob != nil {
		s := dob.Format("2006-01-02")
		p.DateOfBirth = &s
	}
	p.Allergies = []string{}
	_ = json.Unmarshal(allergiesRaw, &p.Allergies)
	p.ChronicConditions = []string{}
	_ = json.Unmarshal(conditionsRaw, &p.ChronicConditions)
	_ = json.Unmarshal(ecRaw, &p.EmergencyContact)
	return p, nil
}

// ---------------------------------------------------------------------------
// Staff Hospital-Scoped Patient Registry & EMR Chart Endpoints
// ---------------------------------------------------------------------------

func (s *Server) handleStaffListPatients(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	pattern := "%" + strings.ToLower(q) + "%"

	patients := make([]hospitalPatientDTO, 0)
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `
			SELECT
				id, hospital_id, patient_id, mrn, full_name,
				date_of_birth, sex, phone, email, blood_group,
				allergies, chronic_conditions, emergency_contact,
				created_at, updated_at
			FROM hospital_patients
			WHERE ($1 = '' OR lower(full_name) LIKE $2 OR lower(mrn) LIKE $2 OR phone LIKE $2 OR lower(email) LIKE $2)
			ORDER BY updated_at DESC, full_name ASC
			LIMIT 100
		`, q, pattern)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			p, err := scanHospitalPatient(rows)
			if err != nil {
				return err
			}
			patients = append(patients, p)
		}
		return nil
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to list patients.", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"patients": patients})
}

func (s *Server) handleStaffCreatePatient(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	var req upsertHospitalPatientRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}

	req.FullName = strings.TrimSpace(req.FullName)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Phone = strings.TrimSpace(req.Phone)
	req.MRN = strings.ToUpper(strings.TrimSpace(req.MRN))
	req.BloodGroup = strings.ToUpper(strings.TrimSpace(req.BloodGroup))

	if len(req.FullName) < 2 {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Patient full name must be at least 2 characters.", nil)
		return
	}
	if req.MRN == "" {
		req.MRN = generateMRN()
	}

	req.Sex = strings.TrimSpace(req.Sex)
	validSex := map[string]bool{"": true, "female": true, "male": true, "other": true, "prefer_not_to_say": true}
	if !validSex[req.Sex] {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid sex value.", nil)
		return
	}

	var dobPtr *time.Time
	if strings.TrimSpace(req.DateOfBirth) != "" {
		parsed, err := time.Parse("2006-01-02", strings.TrimSpace(req.DateOfBirth))
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "date_of_birth must be YYYY-MM-DD.", nil)
			return
		}
		dobPtr = &parsed
	}

	allergiesJSON, _ := json.Marshal(cleanStringList(req.Allergies))
	conditionsJSON, _ := json.Marshal(cleanStringList(req.ChronicConditions))
	ecJSON, _ := json.Marshal(req.EmergencyContact)

	var linkedPatientID *uuid.UUID
	if req.Email != "" {
		var pid uuid.UUID
		if lookupErr := s.db.Pool.QueryRow(r.Context(), `SELECT lookup_patient_id_by_email($1)`, req.Email).Scan(&pid); lookupErr == nil && pid != uuid.Nil {
			linkedPatientID = &pid
		}
	}

	var created hospitalPatientDTO
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		row := tx.QueryRow(r.Context(), `
			INSERT INTO hospital_patients (
				hospital_id, patient_id, mrn, full_name, date_of_birth, sex,
				phone, email, blood_group, allergies, chronic_conditions, emergency_contact
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			RETURNING
				id, hospital_id, patient_id, mrn, full_name,
				date_of_birth, sex, phone, email, blood_group,
				allergies, chronic_conditions, emergency_contact,
				created_at, updated_at
		`, hospitalID, linkedPatientID, req.MRN, req.FullName, dobPtr, req.Sex,
			req.Phone, req.Email, req.BloodGroup, allergiesJSON, conditionsJSON, ecJSON)
		var scanErr error
		created, scanErr = scanHospitalPatient(row)
		return scanErr
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeAPIError(w, http.StatusConflict, "MRN_EXISTS", "A patient with that MRN already exists at this hospital.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to register patient.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "patient.create",
		ResourceType: "hospital_patient",
		ResourceID:   created.ID.String(),
	})

	writeJSON(w, http.StatusCreated, map[string]any{"patient": created})
}

func (s *Server) handleStaffGetPatient(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	chartID, err := uuid.Parse(chi.URLParam(r, "patientChartId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid patient chart identifier.", nil)
		return
	}

	var chart hospitalPatientDTO
	recentAppts := make([]appointmentDTO, 0)

	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		row := tx.QueryRow(r.Context(), `
			SELECT
				id, hospital_id, patient_id, mrn, full_name,
				date_of_birth, sex, phone, email, blood_group,
				allergies, chronic_conditions, emergency_contact,
				created_at, updated_at
			FROM hospital_patients
			WHERE id = $1
		`, chartID)
		var scanErr error
		chart, scanErr = scanHospitalPatient(row)
		if scanErr != nil {
			return scanErr
		}

		rows, err := tx.Query(r.Context(), `
			SELECT
				a.id, a.hospital_id, h.name, h.timezone,
				a.hospital_patient_id, hp.full_name, hp.mrn, hp.phone,
				a.doctor_user_id, doc.full_name,
				a.department_id, COALESCE(d.name, ''),
				a.scheduled_start, a.scheduled_end, a.status,
				a.reason_for_visit, a.cancelled_reason, a.created_at
			FROM appointments a
			JOIN hospitals h ON h.id = a.hospital_id
			JOIN hospital_patients hp ON hp.id = a.hospital_patient_id
			JOIN users doc ON doc.id = a.doctor_user_id
			LEFT JOIN departments d ON d.id = a.department_id
			WHERE a.hospital_patient_id = $1
			ORDER BY a.scheduled_start DESC
			LIMIT 20
		`, chartID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var item appointmentDTO
			if err := rows.Scan(
				&item.ID, &item.HospitalID, &item.HospitalName, &item.HospitalTimezone,
				&item.HospitalPatientID, &item.PatientName, &item.PatientMRN, &item.PatientPhone,
				&item.DoctorUserID, &item.DoctorName,
				&item.DepartmentID, &item.DepartmentName,
				&item.ScheduledStart, &item.ScheduledEnd, &item.Status,
				&item.ReasonForVisit, &item.CancelledReason, &item.CreatedAt,
			); err != nil {
				return err
			}
			recentAppts = append(recentAppts, item)
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Patient chart not found.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load patient chart.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "patient.view",
		ResourceType: "hospital_patient",
		ResourceID:   chart.ID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"patient":      chart,
		"appointments": recentAppts,
	})
}

func (s *Server) handleStaffUpdatePatient(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	chartID, err := uuid.Parse(chi.URLParam(r, "patientChartId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid patient chart identifier.", nil)
		return
	}

	var req upsertHospitalPatientRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}

	req.FullName = strings.TrimSpace(req.FullName)
	if len(req.FullName) < 2 {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Patient full name must be at least 2 characters.", nil)
		return
	}
	req.Sex = strings.TrimSpace(req.Sex)
	validSex := map[string]bool{"": true, "female": true, "male": true, "other": true, "prefer_not_to_say": true}
	if !validSex[req.Sex] {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid sex value.", nil)
		return
	}

	var dobPtr *time.Time
	if strings.TrimSpace(req.DateOfBirth) != "" {
		parsed, err := time.Parse("2006-01-02", strings.TrimSpace(req.DateOfBirth))
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "date_of_birth must be YYYY-MM-DD.", nil)
			return
		}
		dobPtr = &parsed
	}

	allergiesJSON, _ := json.Marshal(cleanStringList(req.Allergies))
	conditionsJSON, _ := json.Marshal(cleanStringList(req.ChronicConditions))
	ecJSON, _ := json.Marshal(req.EmergencyContact)

	var updated hospitalPatientDTO
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		row := tx.QueryRow(r.Context(), `
			UPDATE hospital_patients
			SET full_name = $2,
			    date_of_birth = $3,
			    sex = $4,
			    phone = $5,
			    email = $6,
			    blood_group = $7,
			    allergies = $8,
			    chronic_conditions = $9,
			    emergency_contact = $10,
			    updated_at = NOW()
			WHERE id = $1
			RETURNING
				id, hospital_id, patient_id, mrn, full_name,
				date_of_birth, sex, phone, email, blood_group,
				allergies, chronic_conditions, emergency_contact,
				created_at, updated_at
		`, chartID, req.FullName, dobPtr, strings.TrimSpace(req.Sex),
			strings.TrimSpace(req.Phone), strings.ToLower(strings.TrimSpace(req.Email)),
			strings.ToUpper(strings.TrimSpace(req.BloodGroup)),
			allergiesJSON, conditionsJSON, ecJSON)
		var scanErr error
		updated, scanErr = scanHospitalPatient(row)
		return scanErr
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Patient chart not found.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update patient chart.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "patient.update",
		ResourceType: "hospital_patient",
		ResourceID:   updated.ID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{"patient": updated})
}

// ---------------------------------------------------------------------------
// Global Patient Profile & Linked Hospital Charts (/api/v1/patient/profile)
// ---------------------------------------------------------------------------

type patientProfileDTO struct {
	UserID                uuid.UUID `json:"user_id"`
	PatientID             uuid.UUID `json:"patient_id"`
	FullName              string    `json:"full_name"`
	Email                 string    `json:"email"`
	Phone                 string    `json:"phone"`
	DateOfBirth           *string   `json:"date_of_birth,omitempty"`
	Sex                   string    `json:"sex"`
	BloodGroup            string    `json:"blood_group"`
	EmergencyContactName  string    `json:"emergency_contact_name"`
	EmergencyContactPhone string    `json:"emergency_contact_phone"`
}

type linkedHospitalChartDTO struct {
	ChartID           uuid.UUID `json:"chart_id"`
	HospitalID        uuid.UUID `json:"hospital_id"`
	HospitalName      string    `json:"hospital_name"`
	MRN               string    `json:"mrn"`
	Allergies         []string  `json:"allergies"`
	ChronicConditions []string  `json:"chronic_conditions"`
	CreatedAt         time.Time `json:"created_at"`
}

func (s *Server) handleGetPatientProfile(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	if actor == nil || actor.PatientID == nil {
		writeAPIError(w, http.StatusForbidden, "PATIENT_PROFILE_REQUIRED", "A patient profile is required.", nil)
		return
	}

	var prof patientProfileDTO
	var dob *time.Time
	var phonePtr *string
	err := s.db.Pool.QueryRow(r.Context(), `
		SELECT
			u.id, p.id, u.full_name, u.email, u.phone,
			p.date_of_birth, p.sex, p.blood_group,
			p.emergency_contact_name, p.emergency_contact_phone
		FROM users u
		JOIN patients p ON p.user_id = u.id
		WHERE u.id = $1
	`, actor.UserID).Scan(
		&prof.UserID, &prof.PatientID, &prof.FullName, &prof.Email, &phonePtr,
		&dob, &prof.Sex, &prof.BloodGroup,
		&prof.EmergencyContactName, &prof.EmergencyContactPhone,
	)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load patient profile.", nil)
		return
	}
	if phonePtr != nil {
		prof.Phone = *phonePtr
	}
	if dob != nil {
		s := dob.Format("2006-01-02")
		prof.DateOfBirth = &s
	}

	charts := make([]linkedHospitalChartDTO, 0)
	err = s.db.WithPatientTx(r.Context(), *actor.PatientID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `
			SELECT hp.id, hp.hospital_id, h.name, hp.mrn, hp.allergies, hp.chronic_conditions, hp.created_at
			FROM hospital_patients hp
			JOIN hospitals h ON h.id = hp.hospital_id
			ORDER BY h.name ASC
		`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c linkedHospitalChartDTO
			var allergiesRaw, condRaw []byte
			if err := rows.Scan(&c.ChartID, &c.HospitalID, &c.HospitalName, &c.MRN, &allergiesRaw, &condRaw, &c.CreatedAt); err != nil {
				return err
			}
			c.Allergies = []string{}
			_ = json.Unmarshal(allergiesRaw, &c.Allergies)
			c.ChronicConditions = []string{}
			_ = json.Unmarshal(condRaw, &c.ChronicConditions)
			charts = append(charts, c)
		}
		return nil
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load linked hospital charts.", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"profile":       prof,
		"linked_charts": charts,
	})
}

type updatePatientProfileRequest struct {
	FullName              string `json:"full_name"`
	Phone                 string `json:"phone"`
	DateOfBirth           string `json:"date_of_birth"`
	Sex                   string `json:"sex"`
	BloodGroup            string `json:"blood_group"`
	EmergencyContactName  string `json:"emergency_contact_name"`
	EmergencyContactPhone string `json:"emergency_contact_phone"`
}

func (s *Server) handleUpdatePatientProfile(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	if actor == nil || actor.PatientID == nil {
		writeAPIError(w, http.StatusForbidden, "PATIENT_PROFILE_REQUIRED", "A patient profile is required.", nil)
		return
	}

	var req updatePatientProfileRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	req.FullName = strings.TrimSpace(req.FullName)
	if len(req.FullName) < 2 {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Full name must be at least 2 characters.", nil)
		return
	}

	validSex := map[string]bool{"": true, "female": true, "male": true, "other": true, "prefer_not_to_say": true}
	if !validSex[req.Sex] {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid sex value.", nil)
		return
	}

	var dobPtr *time.Time
	if strings.TrimSpace(req.DateOfBirth) != "" {
		parsed, err := time.Parse("2006-01-02", strings.TrimSpace(req.DateOfBirth))
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "date_of_birth must be YYYY-MM-DD.", nil)
			return
		}
		dobPtr = &parsed
	}

	var phonePtr *string
	if trimmed := strings.TrimSpace(req.Phone); trimmed != "" {
		phonePtr = &trimmed
	}

	tx, err := s.db.Pool.Begin(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to start transaction.", nil)
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	if _, err := tx.Exec(r.Context(), `
		UPDATE users SET full_name = $2, phone = $3, updated_at = NOW() WHERE id = $1
	`, actor.UserID, req.FullName, phonePtr); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeAPIError(w, http.StatusConflict, "PHONE_TAKEN", "That phone number is already used by another account.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update account.", nil)
		return
	}

	if _, err := tx.Exec(r.Context(), `
		UPDATE patients
		SET date_of_birth = $2,
		    sex = $3,
		    blood_group = $4,
		    emergency_contact_name = $5,
		    emergency_contact_phone = $6,
		    updated_at = NOW()
		WHERE id = $1
	`, *actor.PatientID, dobPtr, req.Sex, strings.ToUpper(strings.TrimSpace(req.BloodGroup)),
		strings.TrimSpace(req.EmergencyContactName), strings.TrimSpace(req.EmergencyContactPhone)); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update patient profile.", nil)
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to save profile.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		ActorUserID:  &actor.UserID,
		ActorRole:    "patient",
		Action:       "patient.profile_update",
		ResourceType: "patient",
		ResourceID:   actor.PatientID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handlePatientClaimChart(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	if actor.PatientID == nil {
		writeAPIError(w, http.StatusForbidden, "PATIENT_ONLY", "Patient profile required to claim a hospital chart.", nil)
		return
	}

	var req struct {
		HospitalID   uuid.UUID `json:"hospital_id"`
		MRN          string    `json:"mrn"`
		Verification string    `json:"verification"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	req.MRN = strings.TrimSpace(req.MRN)
	req.Verification = strings.TrimSpace(req.Verification)
	if req.HospitalID == uuid.Nil || req.MRN == "" || req.Verification == "" {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Hospital, MRN, and verification (Date of Birth, Phone, or Email) are required.", nil)
		return
	}

	var chartID uuid.UUID
	var fullName string
	err := s.db.Pool.QueryRow(r.Context(), `
		SELECT chart_id, full_name
		FROM claim_hospital_patient_chart($1, $2, $3, $4)
	`, *actor.PatientID, req.HospitalID, req.MRN, req.Verification).Scan(&chartID, &fullName)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "CHART_NOT_FOUND", "No unlinked chart matched that Hospital, MRN, and verification detail.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to link hospital chart.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &req.HospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    "patient",
		Action:       "patient.chart_claimed",
		ResourceType: "hospital_patient",
		ResourceID:   chartID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"chart_id":  chartID,
		"full_name": fullName,
	})
}
