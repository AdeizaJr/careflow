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

type pharmacyOrderItemDTO struct {
	ID                 uuid.UUID `json:"id"`
	PharmacyOrderID    uuid.UUID `json:"pharmacy_order_id"`
	PrescriptionID     uuid.UUID `json:"prescription_id"`
	DrugName           string    `json:"drug_name"`
	Dosage             string    `json:"dosage"`
	Frequency          string    `json:"frequency"`
	Route              string    `json:"route"`
	Duration           string    `json:"duration"`
	PrescribedQuantity string    `json:"prescribed_quantity"`
	Instructions       string    `json:"instructions"`
	DispensedQuantity  string    `json:"dispensed_quantity"`
	Status             string    `json:"status"`
	CounselingNotes    string    `json:"counseling_notes"`
	UpdatedAt          time.Time `json:"updated_at"`
}

type pharmacyOrderDTO struct {
	ID                uuid.UUID              `json:"id"`
	HospitalID        uuid.UUID              `json:"hospital_id"`
	HospitalName      string                 `json:"hospital_name,omitempty"`
	EncounterID       uuid.UUID              `json:"encounter_id"`
	HospitalPatientID uuid.UUID              `json:"hospital_patient_id"`
	PatientName       string                 `json:"patient_name"`
	PatientMRN        string                 `json:"patient_mrn"`
	PatientAllergies  []string               `json:"patient_allergies"`
	DoctorName        string                 `json:"doctor_name"`
	PharmacistName    string                 `json:"pharmacist_name"`
	Status            string                 `json:"status"`
	Notes             string                 `json:"notes"`
	DispensedAt       *time.Time             `json:"dispensed_at,omitempty"`
	CreatedAt         time.Time              `json:"created_at"`
	UpdatedAt         time.Time              `json:"updated_at"`
	Items             []pharmacyOrderItemDTO `json:"items"`
}

func canTransitionPharmacyStatus(from, to string) bool {
	switch from {
	case "ordered":
		return to == "preparing" || to == "cancelled"
	case "preparing":
		return to == "ready" || to == "cancelled"
	case "ready":
		return to == "dispensed"
	default:
		return false
	}
}

func (s *Server) handleStaffListPharmacyOrders(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	encounterFilter := strings.TrimSpace(r.URL.Query().Get("encounter_id"))

	orders := make([]pharmacyOrderDTO, 0)
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `
			SELECT
				po.id, po.hospital_id, po.encounter_id, po.hospital_patient_id,
				hp.full_name, hp.mrn, hp.allergies,
				COALESCE(doc.full_name, ''), COALESCE(pharm.full_name, ''),
				po.status, po.notes, po.dispensed_at, po.created_at, po.updated_at
			FROM pharmacy_orders po
			JOIN hospital_patients hp ON hp.id = po.hospital_patient_id
			JOIN encounters e ON e.id = po.encounter_id
			LEFT JOIN users doc ON doc.id = COALESCE(e.signed_by_user_id, e.doctor_user_id)
			LEFT JOIN users pharm ON pharm.id = po.pharmacist_user_id
			WHERE ($1 = '' OR po.status = $1)
			  AND ($2 = '' OR po.encounter_id::text = $2)
			ORDER BY
				CASE po.status
					WHEN 'ordered' THEN 0
					WHEN 'preparing' THEN 1
					WHEN 'ready' THEN 2
					WHEN 'dispensed' THEN 3
					ELSE 4
				END,
				po.created_at ASC
			LIMIT 100
		`, statusFilter, encounterFilter)
		if err != nil {
			return err
		}
		defer rows.Close()

		orderIDs := make([]uuid.UUID, 0)
		idxByID := make(map[uuid.UUID]int)
		for rows.Next() {
			var item pharmacyOrderDTO
			var allergiesRaw []byte
			if err := rows.Scan(
				&item.ID, &item.HospitalID, &item.EncounterID, &item.HospitalPatientID,
				&item.PatientName, &item.PatientMRN, &allergiesRaw,
				&item.DoctorName, &item.PharmacistName,
				&item.Status, &item.Notes, &item.DispensedAt, &item.CreatedAt, &item.UpdatedAt,
			); err != nil {
				return err
			}
			item.PatientAllergies = []string{}
			_ = json.Unmarshal(allergiesRaw, &item.PatientAllergies)
			item.Items = make([]pharmacyOrderItemDTO, 0)
			idxByID[item.ID] = len(orders)
			orderIDs = append(orderIDs, item.ID)
			orders = append(orders, item)
		}
		if err := rows.Err(); err != nil {
			return err
		}

		return attachPharmacyOrderItems(r.Context(), tx, orderIDs, orders, idxByID)
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to list pharmacy orders.", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"pharmacy_orders": orders})
}

func (s *Server) handleStaffGetPharmacyOrder(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	orderID, err := uuid.Parse(chi.URLParam(r, "pharmacyOrderId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid pharmacy order identifier.", nil)
		return
	}

	var order pharmacyOrderDTO
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var allergiesRaw []byte
		if err := tx.QueryRow(r.Context(), `
			SELECT
				po.id, po.hospital_id, po.encounter_id, po.hospital_patient_id,
				hp.full_name, hp.mrn, hp.allergies,
				COALESCE(doc.full_name, ''), COALESCE(pharm.full_name, ''),
				po.status, po.notes, po.dispensed_at, po.created_at, po.updated_at
			FROM pharmacy_orders po
			JOIN hospital_patients hp ON hp.id = po.hospital_patient_id
			JOIN encounters e ON e.id = po.encounter_id
			LEFT JOIN users doc ON doc.id = COALESCE(e.signed_by_user_id, e.doctor_user_id)
			LEFT JOIN users pharm ON pharm.id = po.pharmacist_user_id
			WHERE po.id = $1
		`, orderID).Scan(
			&order.ID, &order.HospitalID, &order.EncounterID, &order.HospitalPatientID,
			&order.PatientName, &order.PatientMRN, &allergiesRaw,
			&order.DoctorName, &order.PharmacistName,
			&order.Status, &order.Notes, &order.DispensedAt, &order.CreatedAt, &order.UpdatedAt,
		); err != nil {
			return err
		}
		order.PatientAllergies = []string{}
		_ = json.Unmarshal(allergiesRaw, &order.PatientAllergies)
		order.Items = make([]pharmacyOrderItemDTO, 0)

		slice := []pharmacyOrderDTO{order}
		if err := attachPharmacyOrderItems(r.Context(), tx, []uuid.UUID{order.ID}, slice, map[uuid.UUID]int{order.ID: 0}); err != nil {
			return err
		}
		order = slice[0]
		return nil
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Pharmacy order not found.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load pharmacy order.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "pharmacy_order.view",
		ResourceType: "pharmacy_order",
		ResourceID:   order.ID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{"pharmacy_order": order})
}

type updatePharmacyOrderStatusRequest struct {
	Status string `json:"status"`
	Notes  string `json:"notes"`
}

func (s *Server) handleStaffUpdatePharmacyOrderStatus(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	orderID, err := uuid.Parse(chi.URLParam(r, "pharmacyOrderId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid pharmacy order identifier.", nil)
		return
	}

	var req updatePharmacyOrderStatusRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	targetStatus := strings.TrimSpace(req.Status)
	notes := strings.TrimSpace(req.Notes)

	var currentStatus string
	var patientChartID uuid.UUID
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `
			SELECT status, hospital_patient_id FROM pharmacy_orders WHERE id = $1 FOR UPDATE
		`, orderID).Scan(&currentStatus, &patientChartID); err != nil {
			return err
		}
		if !canTransitionPharmacyStatus(currentStatus, targetStatus) {
			return fmt.Errorf("invalid_transition")
		}

		if targetStatus == "dispensed" {
			// Mark any still-pending line items as dispensed while preserving explicitly marked items
			if _, err := tx.Exec(r.Context(), `
				UPDATE pharmacy_order_items poi
				SET status = 'dispensed',
				    dispensed_quantity = CASE
				        WHEN length(trim(poi.dispensed_quantity)) > 0 THEN poi.dispensed_quantity
				        ELSE p.quantity
				    END,
				    updated_at = NOW()
				FROM prescriptions p
				WHERE poi.pharmacy_order_id = $1
				  AND poi.prescription_id = p.id
				  AND poi.status = 'pending'
			`, orderID); err != nil {
				return err
			}

			_, err := tx.Exec(r.Context(), `
				UPDATE pharmacy_orders
				SET status = 'dispensed',
				    pharmacist_user_id = $2,
				    notes = CASE WHEN $3 <> '' THEN $3 ELSE notes END,
				    dispensed_at = NOW(),
				    updated_at = NOW()
				WHERE id = $1
			`, orderID, actor.UserID, notes)
			return err
		}

		_, err := tx.Exec(r.Context(), `
			UPDATE pharmacy_orders
			SET status = $2,
			    pharmacist_user_id = $3,
			    notes = CASE WHEN $4 <> '' THEN $4 ELSE notes END,
			    updated_at = NOW()
			WHERE id = $1
		`, orderID, targetStatus, actor.UserID, notes)
		return err
	})
	if err != nil {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Pharmacy order not found.", nil)
		case err.Error() == "invalid_transition":
			writeAPIError(w, http.StatusConflict, "INVALID_TRANSITION", "That status change is not allowed for this pharmacy order.", nil)
		default:
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update pharmacy order status.", nil)
		}
		return
	}

	if targetStatus == "ready" {
		s.notifyPatient(r.Context(), hospitalID, patientChartID, "pharmacy_ready", "Medication ready for pickup", "Your prescription is ready at the hospital pharmacy.", "/app/records")
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "pharmacy_order.status_update",
		ResourceType: "pharmacy_order",
		ResourceID:   orderID.String(),
		Metadata:     map[string]any{"status": targetStatus},
	})

	writeJSON(w, http.StatusOK, map[string]any{"id": orderID, "status": targetStatus})
}

type updatePharmacyItemRequest struct {
	Status            string `json:"status"`
	DispensedQuantity string `json:"dispensed_quantity"`
	CounselingNotes   string `json:"counseling_notes"`
}

func (s *Server) handleStaffUpdatePharmacyItem(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	orderID, err1 := uuid.Parse(chi.URLParam(r, "pharmacyOrderId"))
	itemID, err2 := uuid.Parse(chi.URLParam(r, "itemId"))
	if err1 != nil || err2 != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid identifier.", nil)
		return
	}

	var req updatePharmacyItemRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	req.Status = strings.TrimSpace(req.Status)
	if req.Status != "pending" && req.Status != "dispensed" && req.Status != "unavailable" {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Item status must be 'pending', 'dispensed', or 'unavailable'.", nil)
		return
	}

	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var orderStatus string
		if err := tx.QueryRow(r.Context(), `
			SELECT status FROM pharmacy_orders WHERE id = $1 FOR UPDATE
		`, orderID).Scan(&orderStatus); err != nil {
			return err
		}
		if orderStatus == "dispensed" || orderStatus == "cancelled" {
			return fmt.Errorf("order_locked")
		}

		tag, err := tx.Exec(r.Context(), `
			UPDATE pharmacy_order_items
			SET status = $3,
			    dispensed_quantity = $4,
			    counseling_notes = $5,
			    updated_at = NOW()
			WHERE id = $1 AND pharmacy_order_id = $2
		`, itemID, orderID, req.Status, strings.TrimSpace(req.DispensedQuantity), strings.TrimSpace(req.CounselingNotes))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}

		// Auto-advance newly picked-up orders from ordered -> preparing
		if orderStatus == "ordered" {
			if _, err := tx.Exec(r.Context(), `
				UPDATE pharmacy_orders
				SET status = 'preparing',
				    pharmacist_user_id = $2,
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
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Pharmacy order item not found.", nil)
		case err.Error() == "order_locked":
			writeAPIError(w, http.StatusConflict, "ORDER_LOCKED", "Dispensed or cancelled pharmacy orders cannot be modified.", nil)
		default:
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update pharmacy item.", nil)
		}
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "pharmacy_item.update",
		ResourceType: "pharmacy_order_item",
		ResourceID:   itemID.String(),
		Metadata:     map[string]any{"pharmacy_order_id": orderID.String(), "status": req.Status},
	})

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func attachPharmacyOrderItems(ctx context.Context, tx pgx.Tx, orderIDs []uuid.UUID, orders []pharmacyOrderDTO, idxByID map[uuid.UUID]int) error {
	if len(orderIDs) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `
		SELECT
			poi.id, poi.pharmacy_order_id, poi.prescription_id,
			p.drug_name, p.dosage, p.frequency, p.route, p.duration,
			p.quantity, p.instructions,
			poi.dispensed_quantity, poi.status, poi.counseling_notes, poi.updated_at
		FROM pharmacy_order_items poi
		JOIN prescriptions p ON p.id = poi.prescription_id
		WHERE poi.pharmacy_order_id = ANY($1)
		ORDER BY p.created_at ASC
	`, orderIDs)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var it pharmacyOrderItemDTO
		if err := rows.Scan(
			&it.ID, &it.PharmacyOrderID, &it.PrescriptionID,
			&it.DrugName, &it.Dosage, &it.Frequency, &it.Route, &it.Duration,
			&it.PrescribedQuantity, &it.Instructions,
			&it.DispensedQuantity, &it.Status, &it.CounselingNotes, &it.UpdatedAt,
		); err != nil {
			return err
		}
		if idx, ok := idxByID[it.PharmacyOrderID]; ok {
			orders[idx].Items = append(orders[idx].Items, it)
		}
	}
	return rows.Err()
}
