package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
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

	"careflow/backend/internal/appointment"
	"careflow/backend/internal/audit"
	"careflow/backend/internal/auth"
)

type departmentOption struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type doctorOption struct {
	ID             uuid.UUID  `json:"id"`
	FullName       string     `json:"full_name"`
	DepartmentID   *uuid.UUID `json:"department_id,omitempty"`
	DepartmentName string     `json:"department_name"`
	LicenseNumber  string     `json:"license_number"`
}

type scheduleDTO struct {
	ID               uuid.UUID  `json:"id"`
	DoctorUserID     uuid.UUID  `json:"doctor_user_id"`
	DoctorName       string     `json:"doctor_name"`
	DepartmentID     *uuid.UUID `json:"department_id,omitempty"`
	DepartmentName   string     `json:"department_name"`
	DayOfWeek        int        `json:"day_of_week"`
	StartTime        string     `json:"start_time"`
	EndTime          string     `json:"end_time"`
	SlotDurationMins int        `json:"slot_duration_mins"`
	IsActive         bool       `json:"is_active"`
}

type appointmentDTO struct {
	ID                uuid.UUID  `json:"id"`
	HospitalID        uuid.UUID  `json:"hospital_id"`
	HospitalName      string     `json:"hospital_name"`
	HospitalTimezone  string     `json:"hospital_timezone"`
	HospitalPatientID uuid.UUID  `json:"hospital_patient_id"`
	PatientName       string     `json:"patient_name"`
	PatientMRN        string     `json:"patient_mrn"`
	PatientPhone      string     `json:"patient_phone"`
	DoctorUserID      uuid.UUID  `json:"doctor_user_id"`
	DoctorName        string     `json:"doctor_name"`
	DepartmentID      *uuid.UUID `json:"department_id,omitempty"`
	DepartmentName    string     `json:"department_name"`
	ScheduledStart    time.Time  `json:"scheduled_start"`
	ScheduledEnd      time.Time  `json:"scheduled_end"`
	Status            string     `json:"status"`
	ReasonForVisit    string     `json:"reason_for_visit"`
	CancelledReason   string     `json:"cancelled_reason,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
}

// ---------------------------------------------------------------------------
// Public / Shared Booking Discovery
// ---------------------------------------------------------------------------

func (s *Server) handleBookingOptions(w http.ResponseWriter, r *http.Request) {
	hospitalID, err := uuid.Parse(chi.URLParam(r, "hospitalId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_HOSPITAL_ID", "Invalid hospital identifier.", nil)
		return
	}

	var timezone string
	err = s.db.Pool.QueryRow(r.Context(), `
		SELECT timezone FROM hospitals WHERE id = $1 AND status = 'active'
	`, hospitalID).Scan(&timezone)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "HOSPITAL_NOT_FOUND", "Hospital not found.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load hospital.", nil)
		return
	}

	deptRows, err := s.db.Pool.Query(r.Context(), `
		SELECT id, name
		FROM departments
		WHERE hospital_id = $1 AND is_active = TRUE
		ORDER BY name ASC
	`, hospitalID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load departments.", nil)
		return
	}
	defer deptRows.Close()

	departments := make([]departmentOption, 0)
	for deptRows.Next() {
		var d departmentOption
		if err := deptRows.Scan(&d.ID, &d.Name); err == nil {
			departments = append(departments, d)
		}
	}

	docRows, err := s.db.Pool.Query(r.Context(), `
		SELECT u.id, u.full_name, m.department_id, COALESCE(d.name, ''), m.license_number
		FROM hospital_memberships m
		JOIN users u ON u.id = m.user_id
		LEFT JOIN departments d ON d.id = m.department_id
		WHERE m.hospital_id = $1
		  AND m.role = 'doctor'
		  AND m.is_active = TRUE
		  AND u.is_active = TRUE
		ORDER BY u.full_name ASC
	`, hospitalID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load doctors.", nil)
		return
	}
	defer docRows.Close()

	doctors := make([]doctorOption, 0)
	for docRows.Next() {
		var doc doctorOption
		if err := docRows.Scan(&doc.ID, &doc.FullName, &doc.DepartmentID, &doc.DepartmentName, &doc.LicenseNumber); err == nil {
			doctors = append(doctors, doc)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"hospital_id": hospitalID,
		"timezone":    timezone,
		"departments": departments,
		"doctors":     doctors,
	})
}

func (s *Server) handleDoctorSlots(w http.ResponseWriter, r *http.Request) {
	hospitalID, err := uuid.Parse(chi.URLParam(r, "hospitalId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_HOSPITAL_ID", "Invalid hospital identifier.", nil)
		return
	}
	doctorID, err := uuid.Parse(chi.URLParam(r, "doctorId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_DOCTOR_ID", "Invalid doctor identifier.", nil)
		return
	}
	dateStr := strings.TrimSpace(r.URL.Query().Get("date"))
	if dateStr == "" {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Query parameter 'date' (YYYY-MM-DD) is required.", nil)
		return
	}

	tz, slots, err := s.computeDoctorSlotsForDate(r.Context(), hospitalID, doctorID, dateStr)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_DATE", err.Error(), nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"date":     dateStr,
		"timezone": tz,
		"slots":    slots,
	})
}

func (s *Server) computeDoctorSlotsForDate(
	ctx context.Context,
	hospitalID, doctorID uuid.UUID,
	dateStr string,
) (string, []appointment.Slot, error) {
	parsedDate, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return "", nil, fmt.Errorf("date must be in YYYY-MM-DD format")
	}

	var tzName string
	err = s.db.Pool.QueryRow(ctx, `SELECT timezone FROM hospitals WHERE id = $1 AND status = 'active'`, hospitalID).Scan(&tzName)
	if err != nil {
		return "", nil, fmt.Errorf("hospital not found")
	}
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		loc = time.UTC
		tzName = "UTC"
	}

	dayStart := time.Date(parsedDate.Year(), parsedDate.Month(), parsedDate.Day(), 0, 0, 0, 0, loc)
	dayEnd := dayStart.AddDate(0, 0, 1)
	dow := int(dayStart.Weekday())

	var blocks []appointment.ScheduleBlock
	var busy []appointment.TimeRange

	err = s.db.WithPublicTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT to_char(start_time, 'HH24:MI'), to_char(end_time, 'HH24:MI'), slot_duration_mins
			FROM doctor_schedules
			WHERE hospital_id = $1
			  AND doctor_user_id = $2
			  AND day_of_week = $3
			  AND is_active = TRUE
			ORDER BY start_time ASC
		`, hospitalID, doctorID, dow)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var startStr, endStr string
			var dur int
			if err := rows.Scan(&startStr, &endStr, &dur); err != nil {
				return err
			}
			sh, sm, err1 := appointment.ParseClockHHMM(startStr)
			eh, em, err2 := appointment.ParseClockHHMM(endStr)
			if err1 == nil && err2 == nil {
				blocks = append(blocks, appointment.ScheduleBlock{
					StartHour:       sh,
					StartMin:        sm,
					EndHour:         eh,
					EndMin:          em,
					SlotDurationMin: dur,
				})
			}
		}

		// Time-off blocks
		offRows, err := tx.Query(ctx, `
			SELECT starts_at, ends_at
			FROM doctor_time_off
			WHERE hospital_id = $1
			  AND doctor_user_id = $2
			  AND starts_at < $3
			  AND ends_at > $4
		`, hospitalID, doctorID, dayEnd.UTC(), dayStart.UTC())
		if err != nil {
			return err
		}
		defer offRows.Close()
		for offRows.Next() {
			var st, en time.Time
			if err := offRows.Scan(&st, &en); err == nil {
				busy = append(busy, appointment.TimeRange{Start: st, End: en})
			}
		}

		// Booked slots via SECURITY DEFINER function (zero PHI exposure)
		bookedRows, err := tx.Query(ctx, `
			SELECT scheduled_start, scheduled_end
			FROM get_doctor_booked_slots($1, $2, $3, $4)
		`, hospitalID, doctorID, dayStart.UTC(), dayEnd.UTC())
		if err != nil {
			return err
		}
		defer bookedRows.Close()
		for bookedRows.Next() {
			var st, en time.Time
			if err := bookedRows.Scan(&st, &en); err == nil {
				busy = append(busy, appointment.TimeRange{Start: st, End: en})
			}
		}
		return nil
	})
	if err != nil {
		return "", nil, fmt.Errorf("failed to compute available slots")
	}

	slots := appointment.GenerateSlots(
		parsedDate.Year(),
		parsedDate.Month(),
		parsedDate.Day(),
		loc,
		blocks,
		busy,
		time.Now().UTC(),
	)
	if slots == nil {
		slots = make([]appointment.Slot, 0)
	}
	return tzName, slots, nil
}

// ---------------------------------------------------------------------------
// Patient Portal Appointment Endpoints (/api/v1/patient/...)
// ---------------------------------------------------------------------------

func (s *Server) handlePatientListAppointments(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	if actor == nil || actor.PatientID == nil {
		writeAPIError(w, http.StatusForbidden, "PATIENT_PROFILE_REQUIRED", "A patient profile is required.", nil)
		return
	}

	list := make([]appointmentDTO, 0)
	err := s.db.WithPatientTx(r.Context(), *actor.PatientID, func(tx pgx.Tx) error {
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
			ORDER BY a.scheduled_start DESC
			LIMIT 100
		`)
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
			list = append(list, item)
		}
		return nil
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load appointments.", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"appointments": list})
}

type patientBookRequest struct {
	HospitalID     string `json:"hospital_id"`
	DoctorUserID   string `json:"doctor_user_id"`
	ScheduledStart string `json:"scheduled_start"` // RFC3339
	ReasonForVisit string `json:"reason_for_visit"`
}

func (s *Server) handlePatientBookAppointment(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	if actor == nil || actor.PatientID == nil {
		writeAPIError(w, http.StatusForbidden, "PATIENT_PROFILE_REQUIRED", "A patient profile is required to book appointments.", nil)
		return
	}

	var req patientBookRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}

	hospitalID, err := uuid.Parse(req.HospitalID)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Valid hospital_id is required.", nil)
		return
	}
	doctorID, err := uuid.Parse(req.DoctorUserID)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Valid doctor_user_id is required.", nil)
		return
	}
	requestedStart, err := time.Parse(time.RFC3339, req.ScheduledStart)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "scheduled_start must be an RFC3339 timestamp.", nil)
		return
	}
	reason := strings.TrimSpace(req.ReasonForVisit)
	if len(reason) > 500 {
		reason = reason[:500]
	}

	// Verify slot is valid & open against the doctor's schedule
	matchedSlot, deptID, err := s.validateOpenSlot(r.Context(), hospitalID, doctorID, requestedStart)
	if err != nil {
		writeAPIError(w, http.StatusConflict, "SLOT_UNAVAILABLE", err.Error(), nil)
		return
	}

	var apptID uuid.UUID
	var hospitalPatientID uuid.UUID

	err = s.db.WithPatientTx(r.Context(), *actor.PatientID, func(tx pgx.Tx) error {
		// Find or auto-create this patient's hospital-scoped chart, copying global profile demographics
		err := tx.QueryRow(r.Context(), `
			SELECT id FROM hospital_patients
			WHERE hospital_id = $1 AND patient_id = $2
		`, hospitalID, *actor.PatientID).Scan(&hospitalPatientID)
		if errors.Is(err, pgx.ErrNoRows) {
			phone := ""
			if actor.Phone != nil {
				phone = *actor.Phone
			}
			var dob *time.Time
			var sex, bloodGroup, ecName, ecPhone string
			_ = tx.QueryRow(r.Context(), `
				SELECT date_of_birth, sex, blood_group, emergency_contact_name, emergency_contact_phone
				FROM patients
				WHERE id = $1
			`, *actor.PatientID).Scan(&dob, &sex, &bloodGroup, &ecName, &ecPhone)
			ecJSON, _ := json.Marshal(emergencyContact{Name: ecName, Phone: ecPhone})
			mrn := generateMRN()
			err = tx.QueryRow(r.Context(), `
				INSERT INTO hospital_patients (
					hospital_id, patient_id, mrn, full_name, date_of_birth, sex,
					phone, email, blood_group, emergency_contact
				)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
				RETURNING id
			`, hospitalID, *actor.PatientID, mrn, actor.FullName, dob, sex, phone, actor.Email, bloodGroup, ecJSON).Scan(&hospitalPatientID)
			if err != nil {
				return err
			}
		} else if err != nil {
			return err
		}

		return tx.QueryRow(r.Context(), `
			INSERT INTO appointments (
				hospital_id, hospital_patient_id, doctor_user_id, department_id,
				scheduled_start, scheduled_end, status, reason_for_visit, booked_by_user_id
			)
			VALUES ($1, $2, $3, $4, $5, $6, 'scheduled', $7, $8)
			RETURNING id
		`, hospitalID, hospitalPatientID, doctorID, deptID,
			matchedSlot.Start, matchedSlot.End, reason, actor.UserID).Scan(&apptID)
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Patient chart not found at this hospital.", nil)
			return
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeAPIError(w, http.StatusConflict, "SLOT_UNAVAILABLE", "The selected appointment time is no longer available.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to book appointment.", nil)
		return
	}

	s.notifyStaff(
		r.Context(),
		hospitalID,
		doctorID,
		"appointment_booked",
		"New appointment booked",
		fmt.Sprintf("%s booked a visit for %s", actor.FullName, matchedSlot.Start.Local().Format("Mon 02 Jan, 15:04")),
		"/app/appointments",
	)

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    "patient",
		Action:       "appointment.book",
		ResourceType: "appointment",
		ResourceID:   apptID.String(),
	})

	writeJSON(w, http.StatusCreated, map[string]any{
		"appointment": map[string]any{
			"id":                  apptID,
			"hospital_id":         hospitalID,
			"hospital_patient_id": hospitalPatientID,
			"doctor_user_id":      doctorID,
			"scheduled_start":     matchedSlot.Start,
			"scheduled_end":       matchedSlot.End,
			"status":              appointment.StatusScheduled,
		},
	})
}

type cancelRequest struct {
	Reason string `json:"reason"`
}

func (s *Server) handlePatientCancelAppointment(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	if actor == nil || actor.PatientID == nil {
		writeAPIError(w, http.StatusForbidden, "PATIENT_PROFILE_REQUIRED", "A patient profile is required.", nil)
		return
	}
	apptID, err := uuid.Parse(chi.URLParam(r, "appointmentId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid appointment identifier.", nil)
		return
	}

	var req cancelRequest
	_ = decodeJSON(r, &req)
	reason := strings.TrimSpace(req.Reason)

	var hospitalID uuid.UUID
	var currentStatus string
	err = s.db.WithPatientTx(r.Context(), *actor.PatientID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `
			SELECT hospital_id, status FROM appointments WHERE id = $1 FOR UPDATE
		`, apptID).Scan(&hospitalID, &currentStatus); err != nil {
			return err
		}
		if currentStatus != appointment.StatusScheduled {
			return fmt.Errorf("cannot_cancel")
		}
		_, err := tx.Exec(r.Context(), `
			UPDATE appointments
			SET status = 'cancelled', cancelled_reason = $2, updated_at = NOW()
			WHERE id = $1
		`, apptID, reason)
		return err
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Appointment not found.", nil)
			return
		}
		if err.Error() == "cannot_cancel" {
			writeAPIError(w, http.StatusConflict, "INVALID_TRANSITION", "Only scheduled appointments can be cancelled online.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to cancel appointment.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    "patient",
		Action:       "appointment.cancel",
		ResourceType: "appointment",
		ResourceID:   apptID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": appointment.StatusCancelled})
}

// ---------------------------------------------------------------------------
// Hospital Staff Scheduling & Queue Endpoints (/api/v1/hospitals/{hospitalId}/...)
// ---------------------------------------------------------------------------

func (s *Server) handleStaffListSchedules(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	list := make([]scheduleDTO, 0)

	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `
			SELECT
				sc.id, sc.doctor_user_id, u.full_name,
				sc.department_id, COALESCE(d.name, ''),
				sc.day_of_week, to_char(sc.start_time, 'HH24:MI'), to_char(sc.end_time, 'HH24:MI'),
				sc.slot_duration_mins, sc.is_active
			FROM doctor_schedules sc
			JOIN users u ON u.id = sc.doctor_user_id
			LEFT JOIN departments d ON d.id = sc.department_id
			WHERE sc.is_active = TRUE
			ORDER BY u.full_name ASC, sc.day_of_week ASC, sc.start_time ASC
		`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var item scheduleDTO
			if err := rows.Scan(
				&item.ID, &item.DoctorUserID, &item.DoctorName,
				&item.DepartmentID, &item.DepartmentName,
				&item.DayOfWeek, &item.StartTime, &item.EndTime,
				&item.SlotDurationMins, &item.IsActive,
			); err != nil {
				return err
			}
			list = append(list, item)
		}
		return nil
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load doctor schedules.", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"schedules": list})
}

type createScheduleRequest struct {
	DoctorUserID     string  `json:"doctor_user_id"`
	DepartmentID     *string `json:"department_id"`
	DayOfWeek        int     `json:"day_of_week"`
	StartTime        string  `json:"start_time"` // HH:MM
	EndTime          string  `json:"end_time"`   // HH:MM
	SlotDurationMins int     `json:"slot_duration_mins"`
}

func (s *Server) handleStaffCreateSchedule(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	var req createScheduleRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}

	doctorID, err := uuid.Parse(req.DoctorUserID)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Valid doctor_user_id is required.", nil)
		return
	}

	// Doctors without admin/reception role may only edit their own schedule
	canManageAny := auth.HasPermission(roles, auth.PermHospitalManage) || hasRole(roles, auth.RoleReceptionist)
	if !canManageAny && doctorID != actor.UserID {
		writeAPIError(w, http.StatusForbidden, "FORBIDDEN", "Doctors may only manage their own schedule.", nil)
		return
	}

	if req.DayOfWeek < 0 || req.DayOfWeek > 6 {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "day_of_week must be between 0 (Sunday) and 6 (Saturday).", nil)
		return
	}
	if req.SlotDurationMins == 0 {
		req.SlotDurationMins = 30
	}
	if req.SlotDurationMins < 10 || req.SlotDurationMins > 120 {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "slot_duration_mins must be between 10 and 120.", nil)
		return
	}

	sh, sm, err1 := appointment.ParseClockHHMM(req.StartTime)
	eh, em, err2 := appointment.ParseClockHHMM(req.EndTime)
	if err1 != nil || err2 != nil || (eh*60+em) <= (sh*60+sm) {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Valid start_time and end_time (HH:MM) with end_time > start_time are required.", nil)
		return
	}

	var deptID *uuid.UUID
	if req.DepartmentID != nil && *req.DepartmentID != "" {
		parsed, err := uuid.Parse(*req.DepartmentID)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid department_id.", nil)
			return
		}
		deptID = &parsed
	}

	var scheduleID uuid.UUID
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		// Verify doctor belongs to this hospital and inherit their department if omitted
		var memberDeptID *uuid.UUID
		if err := tx.QueryRow(r.Context(), `
			SELECT department_id FROM hospital_memberships
			WHERE hospital_id = $1 AND user_id = $2 AND role = 'doctor' AND is_active = TRUE
			LIMIT 1
		`, hospitalID, doctorID).Scan(&memberDeptID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("not_a_doctor")
			}
			return err
		}
		if deptID != nil {
			var deptExists bool
			if err := tx.QueryRow(r.Context(), `
				SELECT EXISTS(SELECT 1 FROM departments WHERE id = $1 AND hospital_id = $2)
			`, *deptID, hospitalID).Scan(&deptExists); err != nil {
				return err
			}
			if !deptExists {
				return fmt.Errorf("invalid_department")
			}
		} else {
			deptID = memberDeptID
		}

		return tx.QueryRow(r.Context(), `
			INSERT INTO doctor_schedules (
				hospital_id, doctor_user_id, department_id, day_of_week,
				start_time, end_time, slot_duration_mins
			)
			VALUES ($1, $2, $3, $4, $5::time, $6::time, $7)
			ON CONFLICT (hospital_id, doctor_user_id, day_of_week, start_time)
			DO UPDATE SET department_id = COALESCE(EXCLUDED.department_id, doctor_schedules.department_id),
			              end_time = EXCLUDED.end_time,
			              slot_duration_mins = EXCLUDED.slot_duration_mins,
			              is_active = TRUE
			RETURNING id
		`, hospitalID, doctorID, deptID, req.DayOfWeek,
			fmt.Sprintf("%02d:%02d", sh, sm), fmt.Sprintf("%02d:%02d", eh, em), req.SlotDurationMins).Scan(&scheduleID)
	})
	if err != nil {
		if err.Error() == "not_a_doctor" {
			writeAPIError(w, http.StatusBadRequest, "INVALID_DOCTOR", "Selected user is not an active doctor at this hospital.", nil)
			return
		}
		if err.Error() == "invalid_department" {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Department does not belong to this hospital.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to save schedule.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "schedule.upsert",
		ResourceType: "doctor_schedule",
		ResourceID:   scheduleID.String(),
	})

	writeJSON(w, http.StatusCreated, map[string]any{"id": scheduleID})
}

func (s *Server) handleStaffDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	scheduleID, err := uuid.Parse(chi.URLParam(r, "scheduleId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid schedule identifier.", nil)
		return
	}

	canManageAny := auth.HasPermission(roles, auth.PermHospitalManage) || hasRole(roles, auth.RoleReceptionist)

	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var ownerDoctorID uuid.UUID
		if err := tx.QueryRow(r.Context(), `SELECT doctor_user_id FROM doctor_schedules WHERE id = $1`, scheduleID).Scan(&ownerDoctorID); err != nil {
			return err
		}
		if !canManageAny && ownerDoctorID != actor.UserID {
			return fmt.Errorf("forbidden")
		}
		_, err := tx.Exec(r.Context(), `DELETE FROM doctor_schedules WHERE id = $1`, scheduleID)
		return err
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Schedule not found.", nil)
			return
		}
		if err.Error() == "forbidden" {
			writeAPIError(w, http.StatusForbidden, "FORBIDDEN", "Doctors may only remove their own schedule.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to delete schedule.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "schedule.delete",
		ResourceType: "doctor_schedule",
		ResourceID:   scheduleID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleStaffSearchPatients(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	q := strings.TrimSpace(r.URL.Query().Get("q"))

	type patientHit struct {
		ID       uuid.UUID `json:"id"`
		MRN      string    `json:"mrn"`
		FullName string    `json:"full_name"`
		Phone    string    `json:"phone"`
	}

	hits := make([]patientHit, 0)
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		pattern := "%" + strings.ToLower(q) + "%"
		rows, err := tx.Query(r.Context(), `
			SELECT id, mrn, full_name, phone
			FROM hospital_patients
			WHERE ($1 = '' OR lower(full_name) LIKE $2 OR lower(mrn) LIKE $2 OR phone LIKE $2)
			ORDER BY full_name ASC
			LIMIT 25
		`, q, pattern)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p patientHit
			if err := rows.Scan(&p.ID, &p.MRN, &p.FullName, &p.Phone); err != nil {
				return err
			}
			hits = append(hits, p)
		}
		return nil
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to search patients.", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"patients": hits})
}

func (s *Server) handleStaffListAppointments(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())

	var tzName string
	_ = s.db.Pool.QueryRow(r.Context(), `SELECT timezone FROM hospitals WHERE id = $1`, hospitalID).Scan(&tzName)
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		loc = time.UTC
	}

	dateStr := strings.TrimSpace(r.URL.Query().Get("date"))
	if dateStr == "" {
		dateStr = time.Now().In(loc).Format("2006-01-02")
	}
	parsedDate, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_DATE", "date must be YYYY-MM-DD.", nil)
		return
	}
	dayStart := time.Date(parsedDate.Year(), parsedDate.Month(), parsedDate.Day(), 0, 0, 0, 0, loc).UTC()
	dayEnd := dayStart.AddDate(0, 0, 1)

	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	doctorFilter := strings.TrimSpace(r.URL.Query().Get("doctor_id"))

	list := make([]appointmentDTO, 0)
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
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
			WHERE a.scheduled_start >= $1
			  AND a.scheduled_start < $2
			  AND ($3 = '' OR a.status = $3)
			  AND ($4 = '' OR a.doctor_user_id::text = $4)
			ORDER BY a.scheduled_start ASC
		`, dayStart, dayEnd, statusFilter, doctorFilter)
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
			list = append(list, item)
		}
		return nil
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load daily appointments.", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"date":         dateStr,
		"timezone":     tzName,
		"appointments": list,
	})
}

type staffBookRequest struct {
	HospitalPatientID string `json:"hospital_patient_id"`
	WalkInName        string `json:"walkin_name"`
	WalkInPhone       string `json:"walkin_phone"`
	DoctorUserID      string `json:"doctor_user_id"`
	ScheduledStart    string `json:"scheduled_start"` // RFC3339
	ReasonForVisit    string `json:"reason_for_visit"`
}

func (s *Server) handleStaffBookAppointment(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	var req staffBookRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}

	doctorID, err := uuid.Parse(req.DoctorUserID)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Valid doctor_user_id is required.", nil)
		return
	}
	requestedStart, err := time.Parse(time.RFC3339, req.ScheduledStart)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "scheduled_start must be an RFC3339 timestamp.", nil)
		return
	}

	matchedSlot, deptID, err := s.validateOpenSlot(r.Context(), hospitalID, doctorID, requestedStart)
	if err != nil {
		writeAPIError(w, http.StatusConflict, "SLOT_UNAVAILABLE", err.Error(), nil)
		return
	}

	var patientChartID uuid.UUID
	if req.HospitalPatientID != "" {
		patientChartID, err = uuid.Parse(req.HospitalPatientID)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid hospital_patient_id.", nil)
			return
		}
	} else if len(strings.TrimSpace(req.WalkInName)) < 2 {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Select an existing patient or enter a walk-in patient name.", nil)
		return
	}

	var apptID uuid.UUID
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		if patientChartID == uuid.Nil {
			mrn := generateMRN()
			if err := tx.QueryRow(r.Context(), `
				INSERT INTO hospital_patients (hospital_id, mrn, full_name, phone)
				VALUES ($1, $2, $3, $4)
				RETURNING id
			`, hospitalID, mrn, strings.TrimSpace(req.WalkInName), strings.TrimSpace(req.WalkInPhone)).Scan(&patientChartID); err != nil {
				return err
			}
		} else {
			var chartExists bool
			if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM hospital_patients WHERE id = $1)`, patientChartID).Scan(&chartExists); err != nil {
				return err
			}
			if !chartExists {
				return pgx.ErrNoRows
			}
		}

		return tx.QueryRow(r.Context(), `
			INSERT INTO appointments (
				hospital_id, hospital_patient_id, doctor_user_id, department_id,
				scheduled_start, scheduled_end, status, reason_for_visit, booked_by_user_id
			)
			VALUES ($1, $2, $3, $4, $5, $6, 'scheduled', $7, $8)
			RETURNING id
		`, hospitalID, patientChartID, doctorID, deptID,
			matchedSlot.Start, matchedSlot.End, strings.TrimSpace(req.ReasonForVisit), actor.UserID).Scan(&apptID)
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Patient chart not found at this hospital.", nil)
			return
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeAPIError(w, http.StatusConflict, "SLOT_UNAVAILABLE", "The selected appointment time is no longer available.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to book appointment.", nil)
		return
	}

	s.notifyStaff(
		r.Context(),
		hospitalID,
		doctorID,
		"appointment_booked",
		"New appointment scheduled",
		fmt.Sprintf("Visit scheduled for %s", matchedSlot.Start.Local().Format("Mon 02 Jan, 15:04")),
		"/app/appointments",
	)

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "appointment.book_staff",
		ResourceType: "appointment",
		ResourceID:   apptID.String(),
	})

	writeJSON(w, http.StatusCreated, map[string]any{
		"appointment": map[string]any{
			"id":                  apptID,
			"hospital_patient_id": patientChartID,
			"scheduled_start":     matchedSlot.Start,
			"scheduled_end":       matchedSlot.End,
			"status":              appointment.StatusScheduled,
		},
	})
}

type updateAppointmentStatusRequest struct {
	Status          string `json:"status"`
	CancelledReason string `json:"cancelled_reason"`
}

func (s *Server) handleStaffUpdateAppointmentStatus(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	apptID, err := uuid.Parse(chi.URLParam(r, "appointmentId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid appointment identifier.", nil)
		return
	}

	var req updateAppointmentStatusRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}

	target := strings.TrimSpace(req.Status)
	var currentStatus string
	var doctorUserID uuid.UUID
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `
			SELECT status, doctor_user_id FROM appointments WHERE id = $1 FOR UPDATE
		`, apptID).Scan(&currentStatus, &doctorUserID); err != nil {
			return err
		}
		if !appointment.CanTransition(currentStatus, target) {
			return fmt.Errorf("invalid_transition")
		}
		_, err := tx.Exec(r.Context(), `
			UPDATE appointments
			SET status = $2,
			    cancelled_reason = CASE WHEN $2 = 'cancelled' THEN $3 ELSE cancelled_reason END,
			    updated_at = NOW()
			WHERE id = $1
		`, apptID, target, strings.TrimSpace(req.CancelledReason))
		return err
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Appointment not found.", nil)
			return
		}
		if err.Error() == "invalid_transition" {
			writeAPIError(w, http.StatusConflict, "INVALID_TRANSITION", fmt.Sprintf("Cannot move appointment from %s to %s.", currentStatus, target), nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update appointment status.", nil)
		return
	}

	if target == appointment.StatusCheckedIn {
		s.notifyStaff(
			r.Context(),
			hospitalID,
			doctorUserID,
			"patient_checked_in",
			"Patient checked in",
			"A patient has checked in at reception and is waiting.",
			"/app/appointments",
		)
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "appointment.status_" + target,
		ResourceType: "appointment",
		ResourceID:   apptID.String(),
		Metadata:     map[string]any{"from": currentStatus, "to": target},
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"id":     apptID,
		"status": target,
	})
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func (s *Server) validateOpenSlot(
	ctx context.Context,
	hospitalID, doctorID uuid.UUID,
	requestedStart time.Time,
) (appointment.Slot, *uuid.UUID, error) {
	var tzName string
	if err := s.db.Pool.QueryRow(ctx, `SELECT timezone FROM hospitals WHERE id = $1 AND status = 'active'`, hospitalID).Scan(&tzName); err != nil {
		return appointment.Slot{}, nil, fmt.Errorf("hospital not found")
	}
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		loc = time.UTC
	}
	dateStr := requestedStart.In(loc).Format("2006-01-02")

	_, slots, err := s.computeDoctorSlotsForDate(ctx, hospitalID, doctorID, dateStr)
	if err != nil {
		return appointment.Slot{}, nil, err
	}

	var matched *appointment.Slot
	for i := range slots {
		if slots[i].Start.Equal(requestedStart.UTC()) {
			matched = &slots[i]
			break
		}
	}
	if matched == nil || !matched.Available {
		return appointment.Slot{}, nil, fmt.Errorf("the selected appointment time is no longer available")
	}

	// Look up doctor's department in this hospital (optional)
	var deptID *uuid.UUID
	_ = s.db.Pool.QueryRow(ctx, `
		SELECT department_id FROM hospital_memberships
		WHERE hospital_id = $1 AND user_id = $2 AND role = 'doctor' AND is_active = TRUE
		LIMIT 1
	`, hospitalID, doctorID).Scan(&deptID)

	return *matched, deptID, nil
}

func generateMRN() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return "MRN-" + strings.ToUpper(hex.EncodeToString(b))
}

func hasRole(roles []string, want string) bool {
	for _, r := range roles {
		if r == want {
			return true
		}
	}
	return false
}
