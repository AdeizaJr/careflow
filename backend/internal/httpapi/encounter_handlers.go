package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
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

type vitalsData struct {
	BPSystolic  string `json:"bp_systolic,omitempty"`
	BPDiastolic string `json:"bp_diastolic,omitempty"`
	TempC       string `json:"temp_c,omitempty"`
	PulseBPM    string `json:"pulse_bpm,omitempty"`
	RespRate    string `json:"resp_rate,omitempty"`
	SpO2Pct     string `json:"spo2_pct,omitempty"`
	WeightKg    string `json:"weight_kg,omitempty"`
	HeightCm    string `json:"height_cm,omitempty"`
	Notes       string `json:"notes,omitempty"`
	RecordedAt  string `json:"recorded_at,omitempty"`
}

type encounterSummaryDTO struct {
	ID                uuid.UUID  `json:"id"`
	HospitalID        uuid.UUID  `json:"hospital_id"`
	HospitalPatientID uuid.UUID  `json:"hospital_patient_id"`
	AppointmentID     *uuid.UUID `json:"appointment_id,omitempty"`
	PatientName       string     `json:"patient_name"`
	PatientMRN        string     `json:"patient_mrn"`
	PatientAllergies  []string   `json:"patient_allergies"`
	DoctorUserID      *uuid.UUID `json:"doctor_user_id,omitempty"`
	DoctorName        string     `json:"doctor_name"`
	TriageNurseName   string     `json:"triage_nurse_name"`
	ChiefComplaint    string     `json:"chief_complaint"`
	Status            string     `json:"status"`
	SignedAt          *time.Time `json:"signed_at,omitempty"`
	PrescriptionCount int        `json:"prescription_count"`
	LabOrderCount     int        `json:"lab_order_count"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type addendumDTO struct {
	ID         uuid.UUID `json:"id"`
	AuthorName string    `json:"author_name"`
	Content    string    `json:"content"`
	CreatedAt  time.Time `json:"created_at"`
}

type prescriptionDTO struct {
	ID                 uuid.UUID `json:"id"`
	EncounterID        uuid.UUID `json:"encounter_id"`
	HospitalName       string    `json:"hospital_name,omitempty"`
	DoctorName         string    `json:"doctor_name"`
	DrugName           string    `json:"drug_name"`
	Dosage             string    `json:"dosage"`
	Frequency          string    `json:"frequency"`
	Route              string    `json:"route"`
	Duration           string    `json:"duration"`
	Quantity           string    `json:"quantity"`
	Instructions       string    `json:"instructions"`
	FulfillmentChannel string    `json:"fulfillment_channel"`
	CreatedAt          time.Time `json:"created_at"`
}

type encounterDetailDTO struct {
	ID                uuid.UUID          `json:"id"`
	HospitalID        uuid.UUID          `json:"hospital_id"`
	HospitalPatientID uuid.UUID          `json:"hospital_patient_id"`
	AppointmentID     *uuid.UUID         `json:"appointment_id,omitempty"`
	DoctorUserID      *uuid.UUID         `json:"doctor_user_id,omitempty"`
	DoctorName        string             `json:"doctor_name"`
	TriageNurseName   string             `json:"triage_nurse_name"`
	SignedByName      string             `json:"signed_by_name"`
	Vitals            vitalsData         `json:"vitals"`
	ChiefComplaint    string             `json:"chief_complaint"`
	Subjective        string             `json:"subjective"`
	Objective         string             `json:"objective"`
	Assessment        string             `json:"assessment"`
	Plan              string             `json:"plan"`
	PatientSummary    string             `json:"patient_summary"`
	Status            string             `json:"status"`
	SignedAt          *time.Time         `json:"signed_at,omitempty"`
	CreatedAt         time.Time          `json:"created_at"`
	UpdatedAt         time.Time          `json:"updated_at"`
	Patient           hospitalPatientDTO `json:"patient"`
	Addenda           []addendumDTO      `json:"addenda"`
	Prescriptions     []prescriptionDTO  `json:"prescriptions"`
	LabOrders         []labOrderDTO      `json:"lab_orders"`
	PharmacyOrder     *pharmacyOrderDTO  `json:"pharmacy_order,omitempty"`
}

// ---------------------------------------------------------------------------
// Staff Clinical Encounters, Triage Vitals, SOAP Notes, Sign & Prescriptions
// ---------------------------------------------------------------------------

func (s *Server) handleStaffListEncounters(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	patientFilter := strings.TrimSpace(r.URL.Query().Get("patient_id"))

	list := make([]encounterSummaryDTO, 0)
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `
			SELECT
				e.id, e.hospital_id, e.hospital_patient_id, e.appointment_id,
				hp.full_name, hp.mrn, hp.allergies,
				e.doctor_user_id, COALESCE(doc.full_name, ''),
				COALESCE(nurse.full_name, ''),
				e.chief_complaint, e.status, e.signed_at,
				(SELECT COUNT(*) FROM prescriptions pr WHERE pr.encounter_id = e.id),
				(SELECT COUNT(*) FROM lab_orders lo WHERE lo.encounter_id = e.id),
				e.created_at, e.updated_at
			FROM encounters e
			JOIN hospital_patients hp ON hp.id = e.hospital_patient_id
			LEFT JOIN users doc ON doc.id = e.doctor_user_id
			LEFT JOIN users nurse ON nurse.id = e.triage_nurse_user_id
			WHERE ($1 = '' OR e.status = $1)
			  AND ($2 = '' OR e.hospital_patient_id::text = $2)
			ORDER BY (CASE WHEN e.status = 'draft' THEN 0 ELSE 1 END), e.updated_at DESC
			LIMIT 100
		`, statusFilter, patientFilter)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var item encounterSummaryDTO
			var allergiesRaw []byte
			if err := rows.Scan(
				&item.ID, &item.HospitalID, &item.HospitalPatientID, &item.AppointmentID,
				&item.PatientName, &item.PatientMRN, &allergiesRaw,
				&item.DoctorUserID, &item.DoctorName,
				&item.TriageNurseName,
				&item.ChiefComplaint, &item.Status, &item.SignedAt,
				&item.PrescriptionCount, &item.LabOrderCount,
				&item.CreatedAt, &item.UpdatedAt,
			); err != nil {
				return err
			}
			item.PatientAllergies = []string{}
			_ = json.Unmarshal(allergiesRaw, &item.PatientAllergies)
			list = append(list, item)
		}
		return nil
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to list encounters.", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"encounters": list})
}

type startEncounterRequest struct {
	AppointmentID     string `json:"appointment_id"`
	HospitalPatientID string `json:"hospital_patient_id"`
	ChiefComplaint    string `json:"chief_complaint"`
}

func (s *Server) handleStaffStartEncounter(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	var req startEncounterRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}

	var apptID *uuid.UUID
	var chartID uuid.UUID
	var doctorID *uuid.UUID
	var triageNurseID *uuid.UUID

	if hasRole(roles, auth.RoleDoctor) {
		id := actor.UserID
		doctorID = &id
	}
	if hasRole(roles, auth.RoleNurse) {
		id := actor.UserID
		triageNurseID = &id
	}

	if req.AppointmentID != "" {
		parsed, err := uuid.Parse(req.AppointmentID)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid appointment_id.", nil)
			return
		}
		apptID = &parsed
	} else if req.HospitalPatientID != "" {
		parsed, err := uuid.Parse(req.HospitalPatientID)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid hospital_patient_id.", nil)
			return
		}
		chartID = parsed
	} else {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Either appointment_id or hospital_patient_id is required.", nil)
		return
	}

	var encounterID uuid.UUID
	var existing bool

	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		if apptID != nil {
			// Return existing encounter if already started for this appointment
			err := tx.QueryRow(r.Context(), `
				SELECT id FROM encounters WHERE appointment_id = $1
			`, *apptID).Scan(&encounterID)
			if err == nil {
				existing = true
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}

			var apptDocID uuid.UUID
			var apptReason string
			var apptStatus string
			if err := tx.QueryRow(r.Context(), `
				SELECT hospital_patient_id, doctor_user_id, reason_for_visit, status
				FROM appointments
				WHERE id = $1
				FOR UPDATE
			`, *apptID).Scan(&chartID, &apptDocID, &apptReason, &apptStatus); err != nil {
				return err
			}
			if apptStatus == "cancelled" || apptStatus == "no_show" {
				return fmt.Errorf("appointment_closed")
			}
			if doctorID == nil {
				doctorID = &apptDocID
			}
			if strings.TrimSpace(req.ChiefComplaint) == "" {
				req.ChiefComplaint = apptReason
			}
			// Auto-advance checked_in/scheduled appointment to in_progress
			if apptStatus == "checked_in" || apptStatus == "scheduled" {
				if _, err := tx.Exec(r.Context(), `
					UPDATE appointments SET status = 'in_progress', updated_at = NOW() WHERE id = $1
				`, *apptID); err != nil {
					return err
				}
			}
		} else {
			var chartExists bool
			if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM hospital_patients WHERE id = $1)`, chartID).Scan(&chartExists); err != nil {
				return err
			}
			if !chartExists {
				return pgx.ErrNoRows
			}
		}

		return tx.QueryRow(r.Context(), `
			INSERT INTO encounters (
				hospital_id, hospital_patient_id, appointment_id,
				doctor_user_id, triage_nurse_user_id, chief_complaint
			)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id
		`, hospitalID, chartID, apptID, doctorID, triageNurseID, strings.TrimSpace(req.ChiefComplaint)).Scan(&encounterID)
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Appointment or patient chart not found.", nil)
			return
		}
		if err.Error() == "appointment_closed" {
			writeAPIError(w, http.StatusConflict, "INVALID_STATE", "Cannot start a clinical encounter for a cancelled or no-show appointment.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to start clinical encounter.", nil)
		return
	}

	if !existing {
		s.audit.Record(r.Context(), r, audit.Entry{
			HospitalID:   &hospitalID,
			ActorUserID:  &actor.UserID,
			ActorRole:    strings.Join(roles, ","),
			Action:       "encounter.create",
			ResourceType: "encounter",
			ResourceID:   encounterID.String(),
		})
	}

	status := http.StatusCreated
	if existing {
		status = http.StatusOK
	}
	writeJSON(w, status, map[string]any{"encounter_id": encounterID, "existing": existing})
}

func (s *Server) handleStaffGetEncounter(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	encounterID, err := uuid.Parse(chi.URLParam(r, "encounterId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid encounter identifier.", nil)
		return
	}

	var detail encounterDetailDTO
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var vitalsRaw []byte
		if err := tx.QueryRow(r.Context(), `
			SELECT
				e.id, e.hospital_id, e.hospital_patient_id, e.appointment_id,
				e.doctor_user_id, COALESCE(doc.full_name, ''),
				COALESCE(nurse.full_name, ''), COALESCE(signer.full_name, ''),
				e.vitals, e.chief_complaint, e.subjective, e.objective,
				e.assessment, e.plan, e.patient_summary,
				e.status, e.signed_at, e.created_at, e.updated_at
			FROM encounters e
			LEFT JOIN users doc ON doc.id = e.doctor_user_id
			LEFT JOIN users nurse ON nurse.id = e.triage_nurse_user_id
			LEFT JOIN users signer ON signer.id = e.signed_by_user_id
			WHERE e.id = $1
		`, encounterID).Scan(
			&detail.ID, &detail.HospitalID, &detail.HospitalPatientID, &detail.AppointmentID,
			&detail.DoctorUserID, &detail.DoctorName,
			&detail.TriageNurseName, &detail.SignedByName,
			&vitalsRaw, &detail.ChiefComplaint, &detail.Subjective, &detail.Objective,
			&detail.Assessment, &detail.Plan, &detail.PatientSummary,
			&detail.Status, &detail.SignedAt, &detail.CreatedAt, &detail.UpdatedAt,
		); err != nil {
			return err
		}
		_ = json.Unmarshal(vitalsRaw, &detail.Vitals)

		// Load full hospital patient chart
		chartRow := tx.QueryRow(r.Context(), `
			SELECT
				id, hospital_id, patient_id, mrn, full_name,
				date_of_birth, sex, phone, email, blood_group,
				allergies, chronic_conditions, emergency_contact,
				created_at, updated_at
			FROM hospital_patients
			WHERE id = $1
		`, detail.HospitalPatientID)
		detail.Patient, err = scanHospitalPatient(chartRow)
		if err != nil {
			return err
		}

		// Load addenda
		detail.Addenda = make([]addendumDTO, 0)
		addRows, err := tx.Query(r.Context(), `
			SELECT a.id, u.full_name, a.content, a.created_at
			FROM encounter_addenda a
			JOIN users u ON u.id = a.author_user_id
			WHERE a.encounter_id = $1
			ORDER BY a.created_at ASC
		`, encounterID)
		if err != nil {
			return err
		}
		defer addRows.Close()
		for addRows.Next() {
			var a addendumDTO
			if err := addRows.Scan(&a.ID, &a.AuthorName, &a.Content, &a.CreatedAt); err != nil {
				return err
			}
			detail.Addenda = append(detail.Addenda, a)
		}

		// Load prescriptions
		detail.Prescriptions = make([]prescriptionDTO, 0)
		rxRows, err := tx.Query(r.Context(), `
			SELECT
				p.id, p.encounter_id, u.full_name,
				p.drug_name, p.dosage, p.frequency, p.route,
				p.duration, p.quantity, p.instructions, p.fulfillment_channel, p.created_at
			FROM prescriptions p
			JOIN users u ON u.id = p.doctor_user_id
			WHERE p.encounter_id = $1
			ORDER BY p.created_at ASC
		`, encounterID)
		if err != nil {
			return err
		}
		defer rxRows.Close()
		for rxRows.Next() {
			var rx prescriptionDTO
			if err := rxRows.Scan(
				&rx.ID, &rx.EncounterID, &rx.DoctorName,
				&rx.DrugName, &rx.Dosage, &rx.Frequency, &rx.Route,
				&rx.Duration, &rx.Quantity, &rx.Instructions, &rx.FulfillmentChannel, &rx.CreatedAt,
			); err != nil {
				return err
			}
			detail.Prescriptions = append(detail.Prescriptions, rx)
		}

		// Load lab orders and attached results for this encounter
		detail.LabOrders = make([]labOrderDTO, 0)
		loRows, err := tx.Query(r.Context(), `
			SELECT
				lo.id, lo.hospital_id, lo.encounter_id, lo.hospital_patient_id,
				hp.full_name, hp.mrn,
				doc.full_name, COALESCE(tech.full_name, ''),
				lo.test_name, lo.test_code, lo.priority, lo.clinical_notes,
				lo.status, lo.released_to_patient_at, lo.created_at, lo.updated_at
			FROM lab_orders lo
			JOIN hospital_patients hp ON hp.id = lo.hospital_patient_id
			JOIN users doc ON doc.id = lo.ordered_by_user_id
			LEFT JOIN users tech ON tech.id = lo.assigned_tech_user_id
			WHERE lo.encounter_id = $1
			ORDER BY lo.created_at ASC
		`, encounterID)
		if err != nil {
			return err
		}
		defer loRows.Close()
		loIDs := make([]uuid.UUID, 0)
		loIdx := make(map[uuid.UUID]int)
		for loRows.Next() {
			var lo labOrderDTO
			if err := loRows.Scan(
				&lo.ID, &lo.HospitalID, &lo.EncounterID, &lo.HospitalPatientID,
				&lo.PatientName, &lo.PatientMRN,
				&lo.OrderedByName, &lo.AssignedTechName,
				&lo.TestName, &lo.TestCode, &lo.Priority, &lo.ClinicalNotes,
				&lo.Status, &lo.ReleasedToPatientAt, &lo.CreatedAt, &lo.UpdatedAt,
			); err != nil {
				return err
			}
			lo.PatientAllergies = detail.Patient.Allergies
			lo.Results = make([]labResultDTO, 0)
			loIdx[lo.ID] = len(detail.LabOrders)
			loIDs = append(loIDs, lo.ID)
			detail.LabOrders = append(detail.LabOrders, lo)
		}
		if err := attachLabResults(r.Context(), tx, loIDs, detail.LabOrders, loIdx); err != nil {
			return err
		}

		// Load pharmacy order (if auto-generated upon signing)
		var po pharmacyOrderDTO
		poErr := tx.QueryRow(r.Context(), `
			SELECT
				po.id, po.hospital_id, po.encounter_id, po.hospital_patient_id,
				hp.full_name, hp.mrn,
				COALESCE(pharm.full_name, ''),
				po.status, po.notes, po.dispensed_at, po.created_at, po.updated_at
			FROM pharmacy_orders po
			JOIN hospital_patients hp ON hp.id = po.hospital_patient_id
			LEFT JOIN users pharm ON pharm.id = po.pharmacist_user_id
			WHERE po.encounter_id = $1
		`, encounterID).Scan(
			&po.ID, &po.HospitalID, &po.EncounterID, &po.HospitalPatientID,
			&po.PatientName, &po.PatientMRN,
			&po.PharmacistName,
			&po.Status, &po.Notes, &po.DispensedAt, &po.CreatedAt, &po.UpdatedAt,
		)
		if poErr == nil {
			po.DoctorName = detail.DoctorName
			po.PatientAllergies = detail.Patient.Allergies
			po.Items = make([]pharmacyOrderItemDTO, 0)
			poSlice := []pharmacyOrderDTO{po}
			if err := attachPharmacyOrderItems(r.Context(), tx, []uuid.UUID{po.ID}, poSlice, map[uuid.UUID]int{po.ID: 0}); err != nil {
				return err
			}
			detail.PharmacyOrder = &poSlice[0]
		} else if !errors.Is(poErr, pgx.ErrNoRows) {
			return poErr
		}

		return nil
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Encounter not found.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load encounter.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "encounter.view",
		ResourceType: "encounter",
		ResourceID:   detail.ID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{"encounter": detail})
}

type updateVitalsRequest struct {
	ChiefComplaint string     `json:"chief_complaint"`
	Vitals         vitalsData `json:"vitals"`
}

func (s *Server) handleStaffUpdateVitals(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	encounterID, err := uuid.Parse(chi.URLParam(r, "encounterId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid encounter identifier.", nil)
		return
	}

	var req updateVitalsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}

	req.Vitals.RecordedAt = time.Now().UTC().Format(time.RFC3339)
	vitalsJSON, _ := json.Marshal(req.Vitals)

	var doctorUserID *uuid.UUID
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		err := tx.QueryRow(r.Context(), `
			UPDATE encounters
			SET vitals = $2,
			    chief_complaint = $3,
			    triage_nurse_user_id = COALESCE(triage_nurse_user_id, $4),
			    updated_at = NOW()
			WHERE id = $1
			RETURNING doctor_user_id
		`, encounterID, vitalsJSON, strings.TrimSpace(req.ChiefComplaint), actor.UserID).Scan(&doctorUserID)
		return err
	})
	if err != nil {
		if isImmutableError(err) {
			writeAPIError(w, http.StatusConflict, "ENCOUNTER_LOCKED", "Signed clinical encounters cannot be edited. Add an addendum instead.", nil)
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Encounter not found.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to save vitals.", nil)
		return
	}

	if doctorUserID != nil && *doctorUserID != uuid.Nil && *doctorUserID != actor.UserID {
		s.notifyStaff(r.Context(), hospitalID, *doctorUserID, "triage_ready", "Triage vitals recorded", "Nurse triage vitals are ready for consultation.", "/app/encounters")
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "encounter.vitals_update",
		ResourceType: "encounter",
		ResourceID:   encounterID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type updateNotesRequest struct {
	ChiefComplaint string `json:"chief_complaint"`
	Subjective     string `json:"subjective"`
	Objective      string `json:"objective"`
	Assessment     string `json:"assessment"`
	Plan           string `json:"plan"`
	PatientSummary string `json:"patient_summary"`
}

func (s *Server) handleStaffUpdateNotes(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	encounterID, err := uuid.Parse(chi.URLParam(r, "encounterId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid encounter identifier.", nil)
		return
	}

	var req updateNotesRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}

	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `
			UPDATE encounters
			SET doctor_user_id = $2,
			    chief_complaint = $3,
			    subjective = $4,
			    objective = $5,
			    assessment = $6,
			    plan = $7,
			    patient_summary = $8,
			    updated_at = NOW()
			WHERE id = $1
		`, encounterID, actor.UserID,
			strings.TrimSpace(req.ChiefComplaint),
			strings.TrimSpace(req.Subjective),
			strings.TrimSpace(req.Objective),
			strings.TrimSpace(req.Assessment),
			strings.TrimSpace(req.Plan),
			strings.TrimSpace(req.PatientSummary))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return nil
	})
	if err != nil {
		if isImmutableError(err) {
			writeAPIError(w, http.StatusConflict, "ENCOUNTER_LOCKED", "Signed clinical encounters cannot be edited. Add an addendum instead.", nil)
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Encounter not found.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to save clinical note.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "encounter.notes_update",
		ResourceType: "encounter",
		ResourceID:   encounterID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleStaffSignEncounter(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	encounterID, err := uuid.Parse(chi.URLParam(r, "encounterId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid encounter identifier.", nil)
		return
	}

	var pharmacyOrderID uuid.UUID
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var status, assessment, subjective string
		var chartID uuid.UUID
		var apptID *uuid.UUID
		if err := tx.QueryRow(r.Context(), `
			SELECT status, assessment, subjective, hospital_patient_id, appointment_id
			FROM encounters
			WHERE id = $1
			FOR UPDATE
		`, encounterID).Scan(&status, &assessment, &subjective, &chartID, &apptID); err != nil {
			return err
		}
		if status == "signed" {
			return fmt.Errorf("already_signed")
		}
		if strings.TrimSpace(assessment) == "" && strings.TrimSpace(subjective) == "" {
			return fmt.Errorf("empty_note")
		}

		if _, err := tx.Exec(r.Context(), `
			UPDATE encounters
			SET status = 'signed',
			    doctor_user_id = COALESCE(doctor_user_id, $2),
			    signed_by_user_id = $2,
			    signed_at = NOW(),
			    updated_at = NOW()
			WHERE id = $1
		`, encounterID, actor.UserID); err != nil {
			return err
		}

		// Automatically mark any linked active appointment as completed
		if apptID != nil {
			_, _ = tx.Exec(r.Context(), `
				UPDATE appointments
				SET status = 'completed', updated_at = NOW()
				WHERE id = $1 AND status IN ('scheduled', 'checked_in', 'in_progress')
			`, *apptID)
		}

		// Auto-create a hospital pharmacy order when there are internal_pharmacy prescriptions
		rxRows, err := tx.Query(r.Context(), `
			SELECT id, quantity
			FROM prescriptions
			WHERE encounter_id = $1 AND fulfillment_channel = 'internal_pharmacy'
			ORDER BY created_at ASC
		`, encounterID)
		if err != nil {
			return err
		}
		type internalRx struct {
			id  uuid.UUID
			qty string
		}
		var internalRxs []internalRx
		for rxRows.Next() {
			var item internalRx
			if err := rxRows.Scan(&item.id, &item.qty); err != nil {
				rxRows.Close()
				return err
			}
			internalRxs = append(internalRxs, item)
		}
		rxRows.Close()
		if err := rxRows.Err(); err != nil {
			return err
		}

		if len(internalRxs) > 0 {
			if err := tx.QueryRow(r.Context(), `
				INSERT INTO pharmacy_orders (hospital_id, encounter_id, hospital_patient_id, status)
				VALUES ($1, $2, $3, 'ordered')
				ON CONFLICT (encounter_id) DO UPDATE SET updated_at = NOW()
				RETURNING id
			`, hospitalID, encounterID, chartID).Scan(&pharmacyOrderID); err != nil {
				return err
			}
			for _, item := range internalRxs {
				if _, err := tx.Exec(r.Context(), `
					INSERT INTO pharmacy_order_items (hospital_id, pharmacy_order_id, prescription_id, dispensed_quantity, status)
					VALUES ($1, $2, $3, $4, 'pending')
					ON CONFLICT (prescription_id) DO NOTHING
				`, hospitalID, pharmacyOrderID, item.id, item.qty); err != nil {
					return err
				}
			}
		}

		return nil
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Encounter not found.", nil)
			return
		}
		if err.Error() == "already_signed" {
			writeAPIError(w, http.StatusConflict, "ALREADY_SIGNED", "This encounter is already signed and locked.", nil)
			return
		}
		if err.Error() == "empty_note" {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Please document at least Subjective or Assessment before signing.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to sign encounter.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "encounter.sign",
		ResourceType: "encounter",
		ResourceID:   encounterID.String(),
	})

	if pharmacyOrderID != uuid.Nil {
		s.notifyHospitalRole(r.Context(), hospitalID, auth.RolePharmacist, "pharmacy_order", "New pharmacy order", "A signed encounter generated a new internal pharmacy order.", "/app/pharmacy")
		s.audit.Record(r.Context(), r, audit.Entry{
			HospitalID:   &hospitalID,
			ActorUserID:  &actor.UserID,
			ActorRole:    strings.Join(roles, ","),
			Action:       "pharmacy_order.create",
			ResourceType: "pharmacy_order",
			ResourceID:   pharmacyOrderID.String(),
			Metadata:     map[string]any{"encounter_id": encounterID.String()},
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                     true,
		"status":                 "signed",
		"pharmacy_order_created": pharmacyOrderID != uuid.Nil,
	})
}

type createAddendumRequest struct {
	Content string `json:"content"`
}

func (s *Server) handleStaffAddAddendum(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	encounterID, err := uuid.Parse(chi.URLParam(r, "encounterId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid encounter identifier.", nil)
		return
	}

	var req createAddendumRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	content := strings.TrimSpace(req.Content)
	if len(content) < 3 {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Addendum content is required.", nil)
		return
	}

	var addendumID uuid.UUID
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(r.Context(), `SELECT status FROM encounters WHERE id = $1`, encounterID).Scan(&status); err != nil {
			return err
		}
		if status != "signed" {
			return fmt.Errorf("not_signed")
		}
		return tx.QueryRow(r.Context(), `
			INSERT INTO encounter_addenda (hospital_id, encounter_id, author_user_id, content)
			VALUES ($1, $2, $3, $4)
			RETURNING id
		`, hospitalID, encounterID, actor.UserID, content).Scan(&addendumID)
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Encounter not found.", nil)
			return
		}
		if err.Error() == "not_signed" {
			writeAPIError(w, http.StatusConflict, "ENCOUNTER_DRAFT", "Addenda are only for signed encounters; edit the draft note directly.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to save addendum.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "encounter.addendum_create",
		ResourceType: "encounter_addendum",
		ResourceID:   addendumID.String(),
	})

	writeJSON(w, http.StatusCreated, map[string]any{"id": addendumID})
}

type createPrescriptionRequest struct {
	DrugName           string `json:"drug_name"`
	Dosage             string `json:"dosage"`
	Frequency          string `json:"frequency"`
	Route              string `json:"route"`
	Duration           string `json:"duration"`
	Quantity           string `json:"quantity"`
	Instructions       string `json:"instructions"`
	FulfillmentChannel string `json:"fulfillment_channel"`
}

func (s *Server) handleStaffAddPrescription(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	encounterID, err := uuid.Parse(chi.URLParam(r, "encounterId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid encounter identifier.", nil)
		return
	}

	var req createPrescriptionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	req.DrugName = strings.TrimSpace(req.DrugName)
	req.Dosage = strings.TrimSpace(req.Dosage)
	req.Frequency = strings.TrimSpace(req.Frequency)
	req.Route = strings.TrimSpace(req.Route)
	if req.Route == "" {
		req.Route = "Oral"
	}
	if req.FulfillmentChannel == "" {
		req.FulfillmentChannel = "internal_pharmacy"
	}

	if req.DrugName == "" || req.Dosage == "" || req.Frequency == "" {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Drug name, dosage, and frequency are required.", nil)
		return
	}
	if req.FulfillmentChannel != "internal_pharmacy" && req.FulfillmentChannel != "external_pharmacy" {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid fulfillment_channel.", nil)
		return
	}

	var rxID uuid.UUID
	var allergyWarnings []string
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var chartID uuid.UUID
		var allergiesRaw []byte
		if err := tx.QueryRow(r.Context(), `
			SELECT e.hospital_patient_id, hp.allergies
			FROM encounters e
			JOIN hospital_patients hp ON hp.id = e.hospital_patient_id
			WHERE e.id = $1
		`, encounterID).Scan(&chartID, &allergiesRaw); err != nil {
			return err
		}
		var allergies []string
		_ = json.Unmarshal(allergiesRaw, &allergies)
		allergyWarnings = checkDrugAllergies(req.DrugName, allergies)
		return tx.QueryRow(r.Context(), `
			INSERT INTO prescriptions (
				hospital_id, encounter_id, hospital_patient_id, doctor_user_id,
				drug_name, dosage, frequency, route, duration, quantity,
				instructions, fulfillment_channel
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			RETURNING id
		`, hospitalID, encounterID, chartID, actor.UserID,
			req.DrugName, req.Dosage, req.Frequency, req.Route,
			strings.TrimSpace(req.Duration), strings.TrimSpace(req.Quantity),
			strings.TrimSpace(req.Instructions), req.FulfillmentChannel).Scan(&rxID)
	})
	if err != nil {
		if isImmutableError(err) {
			writeAPIError(w, http.StatusConflict, "ENCOUNTER_LOCKED", "Cannot add prescriptions to a signed encounter.", nil)
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Encounter not found.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to add prescription.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "prescription.create",
		ResourceType: "prescription",
		ResourceID:   rxID.String(),
	})

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":               rxID,
		"allergy_warnings": allergyWarnings,
	})
}

func (s *Server) handleStaffDeletePrescription(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())
	encounterID, err1 := uuid.Parse(chi.URLParam(r, "encounterId"))
	rxID, err2 := uuid.Parse(chi.URLParam(r, "prescriptionId"))
	if err1 != nil || err2 != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid identifier.", nil)
		return
	}

	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `
			DELETE FROM prescriptions WHERE id = $1 AND encounter_id = $2
		`, rxID, encounterID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return nil
	})
	if err != nil {
		if isImmutableError(err) {
			writeAPIError(w, http.StatusConflict, "ENCOUNTER_LOCKED", "Cannot delete prescriptions on a signed encounter.", nil)
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Prescription not found.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to remove prescription.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "prescription.delete",
		ResourceType: "prescription",
		ResourceID:   rxID.String(),
		Metadata:     map[string]any{"encounter_id": encounterID.String()},
	})

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------------------------------------------------------------------------
// Patient Portal Released Visit Summaries & Prescriptions (/api/v1/patient/records)
// ---------------------------------------------------------------------------

type patientVisitSummaryDTO struct {
	EncounterID    uuid.UUID     `json:"encounter_id"`
	HospitalID     uuid.UUID     `json:"hospital_id"`
	HospitalName   string        `json:"hospital_name"`
	PatientMRN     string        `json:"patient_mrn"`
	DoctorName     string        `json:"doctor_name"`
	ChiefComplaint string        `json:"chief_complaint"`
	Assessment     string        `json:"assessment"`
	PatientSummary string        `json:"patient_summary"`
	Vitals         vitalsData    `json:"vitals"`
	SignedAt       *time.Time    `json:"signed_at,omitempty"`
	Addenda        []addendumDTO `json:"addenda"`
}

func (s *Server) handlePatientRecords(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	if actor == nil || actor.PatientID == nil {
		writeAPIError(w, http.StatusForbidden, "PATIENT_PROFILE_REQUIRED", "A patient profile is required.", nil)
		return
	}

	visits := make([]patientVisitSummaryDTO, 0)
	prescriptions := make([]prescriptionDTO, 0)
	labOrders := make([]labOrderDTO, 0)
	pharmacyOrders := make([]pharmacyOrderDTO, 0)

	err := s.db.WithPatientTx(r.Context(), *actor.PatientID, func(tx pgx.Tx) error {
		// RLS guarantees ONLY status = 'signed' encounters for this patient are returned
		rows, err := tx.Query(r.Context(), `
			SELECT
				e.id, e.hospital_id, h.name, hp.mrn,
				COALESCE(doc.full_name, 'Attending Clinician'),
				e.chief_complaint, e.assessment, e.patient_summary,
				e.vitals, e.signed_at
			FROM encounters e
			JOIN hospitals h ON h.id = e.hospital_id
			JOIN hospital_patients hp ON hp.id = e.hospital_patient_id
			LEFT JOIN users doc ON doc.id = COALESCE(e.signed_by_user_id, e.doctor_user_id)
			ORDER BY e.signed_at DESC NULLS LAST, e.created_at DESC
			LIMIT 50
		`)
		if err != nil {
			return err
		}
		defer rows.Close()

		visitIndex := make(map[uuid.UUID]int)
		for rows.Next() {
			var v patientVisitSummaryDTO
			var vitalsRaw []byte
			if err := rows.Scan(
				&v.EncounterID, &v.HospitalID, &v.HospitalName, &v.PatientMRN,
				&v.DoctorName, &v.ChiefComplaint, &v.Assessment, &v.PatientSummary,
				&vitalsRaw, &v.SignedAt,
			); err != nil {
				return err
			}
			_ = json.Unmarshal(vitalsRaw, &v.Vitals)
			v.Addenda = make([]addendumDTO, 0)
			visitIndex[v.EncounterID] = len(visits)
			visits = append(visits, v)
		}

		// Load addenda for released visits
		addRows, err := tx.Query(r.Context(), `
			SELECT a.id, a.encounter_id, u.full_name, a.content, a.created_at
			FROM encounter_addenda a
			JOIN users u ON u.id = a.author_user_id
			ORDER BY a.created_at ASC
		`)
		if err != nil {
			return err
		}
		defer addRows.Close()
		for addRows.Next() {
			var encID uuid.UUID
			var ad addendumDTO
			if err := addRows.Scan(&ad.ID, &encID, &ad.AuthorName, &ad.Content, &ad.CreatedAt); err != nil {
				return err
			}
			if idx, ok := visitIndex[encID]; ok {
				visits[idx].Addenda = append(visits[idx].Addenda, ad)
			}
		}

		// Load prescriptions linked to signed encounters (enforced by RLS)
		rxRows, err := tx.Query(r.Context(), `
			SELECT
				p.id, p.encounter_id, h.name, u.full_name,
				p.drug_name, p.dosage, p.frequency, p.route,
				p.duration, p.quantity, p.instructions, p.fulfillment_channel, p.created_at
			FROM prescriptions p
			JOIN hospitals h ON h.id = p.hospital_id
			JOIN users u ON u.id = p.doctor_user_id
			ORDER BY p.created_at DESC
			LIMIT 100
		`)
		if err != nil {
			return err
		}
		defer rxRows.Close()
		for rxRows.Next() {
			var rx prescriptionDTO
			if err := rxRows.Scan(
				&rx.ID, &rx.EncounterID, &rx.HospitalName, &rx.DoctorName,
				&rx.DrugName, &rx.Dosage, &rx.Frequency, &rx.Route,
				&rx.Duration, &rx.Quantity, &rx.Instructions, &rx.FulfillmentChannel, &rx.CreatedAt,
			); err != nil {
				return err
			}
			prescriptions = append(prescriptions, rx)
		}

		// Load patient's lab orders (RLS restricts to signed encounters or released orders)
		// and released lab results (RLS strictly blocks unreleased results)
		loRows, err := tx.Query(r.Context(), `
			SELECT
				lo.id, lo.hospital_id, h.name, lo.encounter_id, lo.hospital_patient_id,
				hp.full_name, hp.mrn,
				doc.full_name, COALESCE(tech.full_name, ''),
				lo.test_name, lo.test_code, lo.priority, lo.clinical_notes,
				lo.status, lo.released_to_patient_at, lo.created_at, lo.updated_at
			FROM lab_orders lo
			JOIN hospitals h ON h.id = lo.hospital_id
			JOIN hospital_patients hp ON hp.id = lo.hospital_patient_id
			JOIN users doc ON doc.id = lo.ordered_by_user_id
			LEFT JOIN users tech ON tech.id = lo.assigned_tech_user_id
			ORDER BY lo.created_at DESC
			LIMIT 100
		`)
		if err != nil {
			return err
		}
		defer loRows.Close()
		loIDs := make([]uuid.UUID, 0)
		loIdx := make(map[uuid.UUID]int)
		for loRows.Next() {
			var lo labOrderDTO
			if err := loRows.Scan(
				&lo.ID, &lo.HospitalID, &lo.HospitalName, &lo.EncounterID, &lo.HospitalPatientID,
				&lo.PatientName, &lo.PatientMRN,
				&lo.OrderedByName, &lo.AssignedTechName,
				&lo.TestName, &lo.TestCode, &lo.Priority, &lo.ClinicalNotes,
				&lo.Status, &lo.ReleasedToPatientAt, &lo.CreatedAt, &lo.UpdatedAt,
			); err != nil {
				return err
			}
			lo.PatientAllergies = []string{}
			lo.Results = make([]labResultDTO, 0)
			loIdx[lo.ID] = len(labOrders)
			loIDs = append(loIDs, lo.ID)
			labOrders = append(labOrders, lo)
		}
		if err := attachLabResults(r.Context(), tx, loIDs, labOrders, loIdx); err != nil {
			return err
		}

		// Load patient's hospital pharmacy orders & items
		poRows, err := tx.Query(r.Context(), `
			SELECT
				po.id, po.hospital_id, h.name, po.encounter_id, po.hospital_patient_id,
				hp.full_name, hp.mrn,
				COALESCE(doc.full_name, 'Attending Clinician'),
				COALESCE(pharm.full_name, ''),
				po.status, po.notes, po.dispensed_at, po.created_at, po.updated_at
			FROM pharmacy_orders po
			JOIN hospitals h ON h.id = po.hospital_id
			JOIN hospital_patients hp ON hp.id = po.hospital_patient_id
			JOIN encounters e ON e.id = po.encounter_id
			LEFT JOIN users doc ON doc.id = COALESCE(e.signed_by_user_id, e.doctor_user_id)
			LEFT JOIN users pharm ON pharm.id = po.pharmacist_user_id
			ORDER BY po.created_at DESC
			LIMIT 50
		`)
		if err != nil {
			return err
		}
		defer poRows.Close()
		poIDs := make([]uuid.UUID, 0)
		poIdx := make(map[uuid.UUID]int)
		for poRows.Next() {
			var po pharmacyOrderDTO
			if err := poRows.Scan(
				&po.ID, &po.HospitalID, &po.HospitalName, &po.EncounterID, &po.HospitalPatientID,
				&po.PatientName, &po.PatientMRN,
				&po.DoctorName, &po.PharmacistName,
				&po.Status, &po.Notes, &po.DispensedAt, &po.CreatedAt, &po.UpdatedAt,
			); err != nil {
				return err
			}
			po.PatientAllergies = []string{}
			po.Items = make([]pharmacyOrderItemDTO, 0)
			poIdx[po.ID] = len(pharmacyOrders)
			poIDs = append(poIDs, po.ID)
			pharmacyOrders = append(pharmacyOrders, po)
		}
		if err := attachPharmacyOrderItems(r.Context(), tx, poIDs, pharmacyOrders, poIdx); err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load medical records.", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"visits":          visits,
		"prescriptions":   prescriptions,
		"lab_orders":      labOrders,
		"pharmacy_orders": pharmacyOrders,
	})
}

func isImmutableError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "55000"
}
