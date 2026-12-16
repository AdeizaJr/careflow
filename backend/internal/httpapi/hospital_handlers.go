package httpapi

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"hospital-app/backend/internal/audit"
	"hospital-app/backend/internal/auth"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type publicHospital struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Slug     string    `json:"slug"`
	Address  string    `json:"address"`
	Phone    string    `json:"phone"`
	Timezone string    `json:"timezone"`
}

func (s *Server) handleListPublicHospitals(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Pool.Query(r.Context(), `
		SELECT id, name, slug, address, phone, timezone
		FROM hospitals
		WHERE status = 'active'
		ORDER BY name ASC
		LIMIT 100
	`)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to list hospitals.", nil)
		return
	}
	defer rows.Close()

	list := make([]publicHospital, 0)
	for rows.Next() {
		var h publicHospital
		if err := rows.Scan(&h.ID, &h.Name, &h.Slug, &h.Address, &h.Phone, &h.Timezone); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read hospitals.", nil)
			return
		}
		list = append(list, h)
	}
	writeJSON(w, http.StatusOK, map[string]any{"hospitals": list})
}

type createHospitalRequest struct {
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	Address  string `json:"address"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
	Timezone string `json:"timezone"`
}

func (s *Server) handleCreateHospital(w http.ResponseWriter, r *http.Request) {
	var req createHospitalRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Slug = strings.ToLower(strings.TrimSpace(req.Slug))
	if req.Timezone == "" {
		req.Timezone = "UTC"
	} else if _, err := time.LoadLocation(req.Timezone); err != nil {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid IANA timezone (e.g. Africa/Lagos, UTC).", nil)
		return
	}

	if len(req.Name) < 2 {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Hospital name is required.", nil)
		return
	}
	if !slugPattern.MatchString(req.Slug) {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Slug must be lowercase alphanumeric with hyphens.", nil)
		return
	}

	var id uuid.UUID
	err := s.db.Pool.QueryRow(r.Context(), `
		INSERT INTO hospitals (name, slug, address, phone, email, timezone)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id
	`, req.Name, req.Slug, req.Address, req.Phone, req.Email, req.Timezone).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeAPIError(w, http.StatusConflict, "SLUG_TAKEN", "A hospital with that slug already exists.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to provision hospital.", nil)
		return
	}

	actor := auth.ActorFromContext(r.Context())
	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &id,
		ActorUserID:  &actor.UserID,
		ActorRole:    "platform_admin",
		Action:       "hospital.create",
		ResourceType: "hospital",
		ResourceID:   id.String(),
	})

	writeJSON(w, http.StatusCreated, map[string]any{
		"hospital": publicHospital{
			ID:       id,
			Name:     req.Name,
			Slug:     req.Slug,
			Address:  req.Address,
			Phone:    req.Phone,
			Timezone: req.Timezone,
		},
	})
}

func (s *Server) handleHospitalOverview(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	var patientCount int64
	var departmentCount int64
	var upcomingAppointments int64
	var pendingLabOrders int64
	var pendingPharmacyOrders int64
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `SELECT COUNT(*) FROM hospital_patients`).Scan(&patientCount); err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(), `SELECT COUNT(*) FROM departments WHERE hospital_id = $1 AND is_active = TRUE`, hospitalID).Scan(&departmentCount); err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(), `
			SELECT COUNT(*) FROM appointments
			WHERE status IN ('scheduled', 'checked_in', 'in_progress')
			  AND scheduled_start >= date_trunc('day', NOW())
		`).Scan(&upcomingAppointments); err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(), `
			SELECT COUNT(*) FROM lab_orders
			WHERE status IN ('ordered', 'sample_collected', 'in_progress')
		`).Scan(&pendingLabOrders); err != nil {
			return err
		}
		return tx.QueryRow(r.Context(), `
			SELECT COUNT(*) FROM pharmacy_orders
			WHERE status IN ('ordered', 'preparing', 'ready')
		`).Scan(&pendingPharmacyOrders)
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load hospital overview.", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"hospital_id": hospitalID,
		"roles":       roles,
		"stats": map[string]any{
			"registered_patients":     patientCount,
			"active_departments":      departmentCount,
			"upcoming_appointments":   upcomingAppointments,
			"pending_lab_orders":      pendingLabOrders,
			"pending_pharmacy_orders": pendingPharmacyOrders,
		},
	})
}
