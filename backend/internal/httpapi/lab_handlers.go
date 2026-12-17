package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"careflow/backend/internal/audit"
	"careflow/backend/internal/auth"
)

type labResultDTO struct {
	ID              uuid.UUID `json:"id"`
	LabOrderID      uuid.UUID `json:"lab_order_id"`
	ParameterName   string    `json:"parameter_name"`
	ResultValue     string    `json:"result_value"`
	Unit            string    `json:"unit"`
	ReferenceRange  string    `json:"reference_range"`
	Flag            string    `json:"flag"`
	TechnicianNotes string    `json:"technician_notes"`
	RecordedByName  string    `json:"recorded_by_name"`
	CreatedAt       time.Time `json:"created_at"`
}

type labOrderDTO struct {
	ID                  uuid.UUID      `json:"id"`
	HospitalID          uuid.UUID      `json:"hospital_id"`
	HospitalName        string         `json:"hospital_name,omitempty"`
	EncounterID         uuid.UUID      `json:"encounter_id"`
	HospitalPatientID   uuid.UUID      `json:"hospital_patient_id"`
	PatientName         string         `json:"patient_name"`
	PatientMRN          string         `json:"patient_mrn"`
	PatientSex          string         `json:"patient_sex,omitempty"`
	PatientDOB          *string        `json:"patient_dob,omitempty"`
	PatientAllergies    []string       `json:"patient_allergies"`
	OrderedByName       string         `json:"ordered_by_name"`
	AssignedTechName    string         `json:"assigned_tech_name"`
	TestName            string         `json:"test_name"`
	TestCode            string         `json:"test_code"`
	Priority            string         `json:"priority"`
	ClinicalNotes       string         `json:"clinical_notes"`
	Status              string         `json:"status"`
	ReleasedToPatientAt *time.Time     `json:"released_to_patient_at,omitempty"`
	CreatedAt           time.Time      `json:"created_at"`
	UpdatedAt           time.Time      `json:"updated_at"`
	Results             []labResultDTO `json:"results"`
}

func canTransitionLabStatus(from, to string) bool {
	switch from {
	case "ordered":
		return to == "sample_collected" || to == "cancelled"
	case "sample_collected":
		return to == "in_progress" || to == "cancelled"
	case "in_progress":
		return to == "completed"
	default:
		return false
	}
}

type createLabOrderRequest struct {
	TestName      string `json:"test_name"`
	TestCode      string `json:"test_code"`
	Priority      string `json:"priority"`
	ClinicalNotes string `json:"clinical_notes"`
}

func (s *Server) handleStaffCreateLabOrder(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	encounterID, err := uuid.Parse(chi.URLParam(r, "encounterId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid encounter identifier.", nil)
		return
	}

	var req createLabOrderRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	req.TestName = strings.TrimSpace(req.TestName)
	req.TestCode = strings.TrimSpace(req.TestCode)
	req.Priority = strings.TrimSpace(req.Priority)
	req.ClinicalNotes = strings.TrimSpace(req.ClinicalNotes)
	if req.Priority == "" {
		req.Priority = "routine"
	}
	if req.TestName == "" {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Test name is required.", nil)
		return
	}
	if req.Priority != "routine" && req.Priority != "urgent" {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Priority must be 'routine' or 'urgent'.", nil)
		return
	}

	var orderID uuid.UUID
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var chartID uuid.UUID
		if err := tx.QueryRow(r.Context(), `
			SELECT hospital_patient_id FROM encounters WHERE id = $1
		`, encounterID).Scan(&chartID); err != nil {
			return err
		}
		return tx.QueryRow(r.Context(), `
			INSERT INTO lab_orders (
				hospital_id, encounter_id, hospital_patient_id, ordered_by_user_id,
				test_name, test_code, priority, clinical_notes
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING id
		`, hospitalID, encounterID, chartID, actor.UserID,
			req.TestName, req.TestCode, req.Priority, req.ClinicalNotes).Scan(&orderID)
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Encounter not found.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create lab order.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "lab_order.create",
		ResourceType: "lab_order",
		ResourceID:   orderID.String(),
	})

	writeJSON(w, http.StatusCreated, map[string]any{"id": orderID})
}

func (s *Server) handleStaffListLabOrders(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	priorityFilter := strings.TrimSpace(r.URL.Query().Get("priority"))
	encounterFilter := strings.TrimSpace(r.URL.Query().Get("encounter_id"))

	orders := make([]labOrderDTO, 0)
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `
			SELECT
				lo.id, lo.hospital_id, lo.encounter_id, lo.hospital_patient_id,
				hp.full_name, hp.mrn, hp.sex, hp.date_of_birth, hp.allergies,
				doc.full_name, COALESCE(tech.full_name, ''),
				lo.test_name, lo.test_code, lo.priority, lo.clinical_notes,
				lo.status, lo.released_to_patient_at, lo.created_at, lo.updated_at
			FROM lab_orders lo
			JOIN hospital_patients hp ON hp.id = lo.hospital_patient_id
			JOIN users doc ON doc.id = lo.ordered_by_user_id
			LEFT JOIN users tech ON tech.id = lo.assigned_tech_user_id
			WHERE ($1 = '' OR lo.status = $1)
			  AND ($2 = '' OR lo.priority = $2)
			  AND ($3 = '' OR lo.encounter_id::text = $3)
			ORDER BY
				CASE lo.status
					WHEN 'ordered' THEN 0
					WHEN 'sample_collected' THEN 1
					WHEN 'in_progress' THEN 2
					WHEN 'completed' THEN 3
					ELSE 4
				END,
				CASE WHEN lo.priority = 'urgent' THEN 0 ELSE 1 END,
				lo.created_at ASC
			LIMIT 100
		`, statusFilter, priorityFilter, encounterFilter)
		if err != nil {
			return err
		}
		defer rows.Close()

		orderIDs := make([]uuid.UUID, 0)
		idxByID := make(map[uuid.UUID]int)
		for rows.Next() {
			var item labOrderDTO
			var dob *time.Time
			var allergiesRaw []byte
			if err := rows.Scan(
				&item.ID, &item.HospitalID, &item.EncounterID, &item.HospitalPatientID,
				&item.PatientName, &item.PatientMRN, &item.PatientSex, &dob, &allergiesRaw,
				&item.OrderedByName, &item.AssignedTechName,
				&item.TestName, &item.TestCode, &item.Priority, &item.ClinicalNotes,
				&item.Status, &item.ReleasedToPatientAt, &item.CreatedAt, &item.UpdatedAt,
			); err != nil {
				return err
			}
			if dob != nil {
				s := dob.Format("2006-01-02")
				item.PatientDOB = &s
			}
			item.PatientAllergies = []string{}
			_ = json.Unmarshal(allergiesRaw, &item.PatientAllergies)
			item.Results = make([]labResultDTO, 0)
			idxByID[item.ID] = len(orders)
			orderIDs = append(orderIDs, item.ID)
			orders = append(orders, item)
		}
		if err := rows.Err(); err != nil {
			return err
		}

		return attachLabResults(r.Context(), tx, orderIDs, orders, idxByID)
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to list lab orders.", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"lab_orders": orders})
}

func (s *Server) handleStaffGetLabOrder(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	orderID, err := uuid.Parse(chi.URLParam(r, "labOrderId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid lab order identifier.", nil)
		return
	}

	var order labOrderDTO
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var dob *time.Time
		var allergiesRaw []byte
		if err := tx.QueryRow(r.Context(), `
			SELECT
				lo.id, lo.hospital_id, lo.encounter_id, lo.hospital_patient_id,
				hp.full_name, hp.mrn, hp.sex, hp.date_of_birth, hp.allergies,
				doc.full_name, COALESCE(tech.full_name, ''),
				lo.test_name, lo.test_code, lo.priority, lo.clinical_notes,
				lo.status, lo.released_to_patient_at, lo.created_at, lo.updated_at
			FROM lab_orders lo
			JOIN hospital_patients hp ON hp.id = lo.hospital_patient_id
			JOIN users doc ON doc.id = lo.ordered_by_user_id
			LEFT JOIN users tech ON tech.id = lo.assigned_tech_user_id
			WHERE lo.id = $1
		`, orderID).Scan(
			&order.ID, &order.HospitalID, &order.EncounterID, &order.HospitalPatientID,
			&order.PatientName, &order.PatientMRN, &order.PatientSex, &dob, &allergiesRaw,
			&order.OrderedByName, &order.AssignedTechName,
			&order.TestName, &order.TestCode, &order.Priority, &order.ClinicalNotes,
			&order.Status, &order.ReleasedToPatientAt, &order.CreatedAt, &order.UpdatedAt,
		); err != nil {
			return err
		}
		if dob != nil {
			s := dob.Format("2006-01-02")
			order.PatientDOB = &s
		}
		order.PatientAllergies = []string{}
		_ = json.Unmarshal(allergiesRaw, &order.PatientAllergies)
		order.Results = make([]labResultDTO, 0)

		slice := []labOrderDTO{order}
		if err := attachLabResults(r.Context(), tx, []uuid.UUID{order.ID}, slice, map[uuid.UUID]int{order.ID: 0}); err != nil {
			return err
		}
		order = slice[0]
		return nil
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Lab order not found.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load lab order.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "lab_order.view",
		ResourceType: "lab_order",
		ResourceID:   order.ID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{"lab_order": order})
}

type updateLabOrderStatusRequest struct {
	Status string `json:"status"`
}

func (s *Server) handleStaffUpdateLabOrderStatus(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	orderID, err := uuid.Parse(chi.URLParam(r, "labOrderId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid lab order identifier.", nil)
		return
	}

	var req updateLabOrderStatusRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	targetStatus := strings.TrimSpace(req.Status)
	isLabTech := auth.HasPermission(roles, auth.PermLabResultWrite)
	if !isLabTech && targetStatus != "cancelled" {
		writeAPIError(w, http.StatusForbidden, "INSUFFICIENT_PERMISSION", "Only a Lab Technician can advance lab order processing status.", nil)
		return
	}

	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var currentStatus string
		if err := tx.QueryRow(r.Context(), `
			SELECT status FROM lab_orders WHERE id = $1 FOR UPDATE
		`, orderID).Scan(&currentStatus); err != nil {
			return err
		}
		if !isLabTech && currentStatus != "ordered" {
			return fmt.Errorf("doctor_cancel_only_ordered")
		}
		if !canTransitionLabStatus(currentStatus, targetStatus) {
			return fmt.Errorf("invalid_transition")
		}
		if targetStatus == "completed" {
			var resultCount int
			if err := tx.QueryRow(r.Context(), `SELECT COUNT(*) FROM lab_results WHERE lab_order_id = $1`, orderID).Scan(&resultCount); err != nil {
				return err
			}
			if resultCount == 0 {
				return fmt.Errorf("results_required")
			}
		}

		if isLabTech {
			_, err = tx.Exec(r.Context(), `
				UPDATE lab_orders
				SET status = $2,
				    assigned_tech_user_id = COALESCE(assigned_tech_user_id, $3),
				    updated_at = NOW()
				WHERE id = $1
			`, orderID, targetStatus, actor.UserID)
		} else {
			_, err = tx.Exec(r.Context(), `
				UPDATE lab_orders
				SET status = $2,
				    updated_at = NOW()
				WHERE id = $1
			`, orderID, targetStatus)
		}
		return err
	})
	if err != nil {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Lab order not found.", nil)
		case err.Error() == "doctor_cancel_only_ordered":
			writeAPIError(w, http.StatusConflict, "INVALID_TRANSITION", "Doctors can only cancel lab orders before sample collection.", nil)
		case err.Error() == "invalid_transition":
			writeAPIError(w, http.StatusConflict, "INVALID_TRANSITION", "That status change is not allowed for this lab order.", nil)
		case err.Error() == "results_required":
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Add at least one lab result parameter before marking completed.", nil)
		default:
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update lab order status.", nil)
		}
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "lab_order.status_update",
		ResourceType: "lab_order",
		ResourceID:   orderID.String(),
		Metadata:     map[string]any{"status": targetStatus},
	})

	writeJSON(w, http.StatusOK, map[string]any{"id": orderID, "status": targetStatus})
}

type createLabResultRequest struct {
	ParameterName   string `json:"parameter_name"`
	ResultValue     string `json:"result_value"`
	Unit            string `json:"unit"`
	ReferenceRange  string `json:"reference_range"`
	Flag            string `json:"flag"`
	TechnicianNotes string `json:"technician_notes"`
}

func (s *Server) handleStaffAddLabResult(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	orderID, err := uuid.Parse(chi.URLParam(r, "labOrderId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid lab order identifier.", nil)
		return
	}

	var req createLabResultRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	req.ParameterName = strings.TrimSpace(req.ParameterName)
	req.ResultValue = strings.TrimSpace(req.ResultValue)
	req.Unit = strings.TrimSpace(req.Unit)
	req.ReferenceRange = strings.TrimSpace(req.ReferenceRange)
	req.Flag = strings.TrimSpace(req.Flag)
	req.TechnicianNotes = strings.TrimSpace(req.TechnicianNotes)
	if req.Flag == "" {
		req.Flag = "normal"
	}
	if req.ParameterName == "" || req.ResultValue == "" {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Parameter name and result value are required.", nil)
		return
	}
	if req.Flag != "normal" && req.Flag != "abnormal" && req.Flag != "critical" {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Flag must be 'normal', 'abnormal', or 'critical'.", nil)
		return
	}

	var resultID uuid.UUID
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var status string
		var releasedAt *time.Time
		if err := tx.QueryRow(r.Context(), `
			SELECT status, released_to_patient_at
			FROM lab_orders
			WHERE id = $1
			FOR UPDATE
		`, orderID).Scan(&status, &releasedAt); err != nil {
			return err
		}
		if status == "cancelled" {
			return fmt.Errorf("order_cancelled")
		}
		if status == "completed" || releasedAt != nil {
			return fmt.Errorf("order_completed")
		}

		if err := tx.QueryRow(r.Context(), `
			INSERT INTO lab_results (
				hospital_id, lab_order_id, parameter_name, result_value,
				unit, reference_range, flag, technician_notes, recorded_by_user_id
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			RETURNING id
		`, hospitalID, orderID, req.ParameterName, req.ResultValue,
			req.Unit, req.ReferenceRange, req.Flag, req.TechnicianNotes, actor.UserID).Scan(&resultID); err != nil {
			return err
		}

		// Automatically advance ordered/sample_collected to in_progress when results start being entered
		if status == "ordered" || status == "sample_collected" {
			if _, err := tx.Exec(r.Context(), `
				UPDATE lab_orders
				SET status = 'in_progress',
				    assigned_tech_user_id = COALESCE(assigned_tech_user_id, $2),
				    updated_at = NOW()
				WHERE id = $1
			`, orderID, actor.UserID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Lab order not found.", nil)
		case err.Error() == "order_cancelled":
			writeAPIError(w, http.StatusConflict, "ORDER_CANCELLED", "Cannot add results to a cancelled lab order.", nil)
		case err.Error() == "order_completed":
			writeAPIError(w, http.StatusConflict, "ORDER_COMPLETED", "Verified lab orders are locked; results cannot be edited.", nil)
		default:
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to record lab result.", nil)
		}
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "lab_result.create",
		ResourceType: "lab_result",
		ResourceID:   resultID.String(),
		Metadata:     map[string]any{"lab_order_id": orderID.String(), "flag": req.Flag},
	})

	writeJSON(w, http.StatusCreated, map[string]any{"id": resultID})
}

func (s *Server) handleStaffDeleteLabResult(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())
	orderID, err1 := uuid.Parse(chi.URLParam(r, "labOrderId"))
	resultID, err2 := uuid.Parse(chi.URLParam(r, "resultId"))
	if err1 != nil || err2 != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid identifier.", nil)
		return
	}

	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var status string
		var releasedAt *time.Time
		if err := tx.QueryRow(r.Context(), `
			SELECT status, released_to_patient_at FROM lab_orders WHERE id = $1 FOR UPDATE
		`, orderID).Scan(&status, &releasedAt); err != nil {
			return err
		}
		if status == "completed" || status == "cancelled" || releasedAt != nil {
			return fmt.Errorf("order_locked")
		}
		tag, err := tx.Exec(r.Context(), `
			DELETE FROM lab_results WHERE id = $1 AND lab_order_id = $2
		`, resultID, orderID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Lab result not found.", nil)
			return
		}
		if err.Error() == "order_locked" {
			writeAPIError(w, http.StatusConflict, "ORDER_COMPLETED", "Cannot delete results on a completed or cancelled lab order.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to remove lab result.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "lab_result.delete",
		ResourceType: "lab_result",
		ResourceID:   resultID.String(),
		Metadata:     map[string]any{"lab_order_id": orderID.String()},
	})

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleStaffReleaseLabOrder(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	orderID, err := uuid.Parse(chi.URLParam(r, "labOrderId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid lab order identifier.", nil)
		return
	}

	var orderedByUserID, patientChartID uuid.UUID
	var testName string
	var hasCritical bool
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(r.Context(), `
			SELECT status, ordered_by_user_id, hospital_patient_id, test_name FROM lab_orders WHERE id = $1 FOR UPDATE
		`, orderID).Scan(&status, &orderedByUserID, &patientChartID, &testName); err != nil {
			return err
		}
		if status == "cancelled" {
			return fmt.Errorf("order_cancelled")
		}

		var resultCount int
		if err := tx.QueryRow(r.Context(), `SELECT COUNT(*) FROM lab_results WHERE lab_order_id = $1`, orderID).Scan(&resultCount); err != nil {
			return err
		}
		_ = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM lab_results WHERE lab_order_id = $1 AND flag IN ('critical', 'abnormal'))`, orderID).Scan(&hasCritical)
		if resultCount == 0 {
			return fmt.Errorf("results_required")
		}

		_, err := tx.Exec(r.Context(), `
			UPDATE lab_orders
			SET status = 'completed',
			    assigned_tech_user_id = COALESCE(assigned_tech_user_id, $2),
			    released_to_patient_at = COALESCE(released_to_patient_at, NOW()),
			    updated_at = NOW()
			WHERE id = $1
		`, orderID, actor.UserID)
		return err
	})
	if err != nil {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Lab order not found.", nil)
		case err.Error() == "order_cancelled":
			writeAPIError(w, http.StatusConflict, "ORDER_CANCELLED", "Cancelled lab orders cannot be released.", nil)
		case err.Error() == "results_required":
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Record at least one result parameter before completing and releasing.", nil)
		default:
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to release lab results.", nil)
		}
		return
	}

	title := "Lab results released"
	if hasCritical {
		title = "Abnormal/Critical lab results released"
	}
	s.notifyStaff(r.Context(), hospitalID, orderedByUserID, "lab_released", title, testName+" results are ready for review.", "/app/lab")
	s.notifyPatient(r.Context(), hospitalID, patientChartID, "lab_released", "Lab results ready", "Your "+testName+" results have been verified and released.", "/app/records")

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "lab_order.release",
		ResourceType: "lab_order",
		ResourceID:   orderID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": "completed"})
}

func attachLabResults(ctx context.Context, tx pgx.Tx, orderIDs []uuid.UUID, orders []labOrderDTO, idxByID map[uuid.UUID]int) error {
	if len(orderIDs) == 0 {
		return nil
	}
	resRows, err := tx.Query(ctx, `
		SELECT
			r.id, r.lab_order_id, r.parameter_name, r.result_value,
			r.unit, r.reference_range, r.flag, r.technician_notes,
			u.full_name, r.created_at
		FROM lab_results r
		JOIN users u ON u.id = r.recorded_by_user_id
		WHERE r.lab_order_id = ANY($1)
		ORDER BY r.created_at ASC
	`, orderIDs)
	if err != nil {
		return err
	}
	defer resRows.Close()

	for resRows.Next() {
		var res labResultDTO
		if err := resRows.Scan(
			&res.ID, &res.LabOrderID, &res.ParameterName, &res.ResultValue,
			&res.Unit, &res.ReferenceRange, &res.Flag, &res.TechnicianNotes,
			&res.RecordedByName, &res.CreatedAt,
		); err != nil {
			return err
		}
		if idx, ok := idxByID[res.LabOrderID]; ok {
			orders[idx].Results = append(orders[idx].Results, res)
		}
	}
	return resRows.Err()
}
