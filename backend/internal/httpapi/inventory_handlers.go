package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"careflow/backend/internal/auth"
)

type pharmacyInventoryDTO struct {
	ID             uuid.UUID `json:"id"`
	HospitalID     uuid.UUID `json:"hospital_id"`
	DrugName       string    `json:"drug_name"`
	BatchNumber    string    `json:"batch_number"`
	QuantityOnHand int       `json:"quantity_on_hand"`
	ReorderLevel   int       `json:"reorder_level"`
	Unit           string    `json:"unit"`
	ExpiryDate     *string   `json:"expiry_date,omitempty"`
	IsLowStock     bool      `json:"is_low_stock"`
	IsExpiringSoon bool      `json:"is_expiring_soon"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (s *Server) handleStaffListPharmacyInventory(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())

	items := make([]pharmacyInventoryDTO, 0)
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `
			SELECT id, hospital_id, drug_name, batch_number, quantity_on_hand, reorder_level, unit, expiry_date, updated_at
			FROM pharmacy_inventory
			ORDER BY drug_name ASC, expiry_date ASC NULLS LAST
		`)
		if err != nil {
			return err
		}
		defer rows.Close()

		soon := time.Now().UTC().AddDate(0, 0, 30)
		for rows.Next() {
			var it pharmacyInventoryDTO
			var exp *time.Time
			if err := rows.Scan(
				&it.ID, &it.HospitalID, &it.DrugName, &it.BatchNumber,
				&it.QuantityOnHand, &it.ReorderLevel, &it.Unit, &exp, &it.UpdatedAt,
			); err != nil {
				return err
			}
			if exp != nil {
				sExp := exp.Format("2006-01-02")
				it.ExpiryDate = &sExp
				it.IsExpiringSoon = !exp.After(soon)
			}
			it.IsLowStock = it.QuantityOnHand <= it.ReorderLevel
			items = append(items, it)
		}
		return rows.Err()
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Unable to load pharmacy inventory.", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleStaffCreatePharmacyInventoryItem(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())

	var req struct {
		DrugName       string `json:"drug_name"`
		BatchNumber    string `json:"batch_number"`
		QuantityOnHand int    `json:"quantity_on_hand"`
		ReorderLevel   int    `json:"reorder_level"`
		Unit           string `json:"unit"`
		ExpiryDate     string `json:"expiry_date"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	req.DrugName = strings.TrimSpace(req.DrugName)
	req.BatchNumber = strings.TrimSpace(req.BatchNumber)
	req.Unit = strings.TrimSpace(req.Unit)
	if req.Unit == "" {
		req.Unit = "tablets"
	}
	if req.DrugName == "" || req.QuantityOnHand < 0 || req.ReorderLevel < 0 {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Drug name and non-negative quantities are required.", nil)
		return
	}
	var expPtr *time.Time
	if strings.TrimSpace(req.ExpiryDate) != "" {
		parsed, err := time.Parse("2006-01-02", strings.TrimSpace(req.ExpiryDate))
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "expiry_date must be YYYY-MM-DD.", nil)
			return
		}
		expPtr = &parsed
	}

	var it pharmacyInventoryDTO
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var exp *time.Time
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO pharmacy_inventory (hospital_id, drug_name, batch_number, quantity_on_hand, reorder_level, unit, expiry_date)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id, hospital_id, drug_name, batch_number, quantity_on_hand, reorder_level, unit, expiry_date, updated_at
		`, hospitalID, req.DrugName, req.BatchNumber, req.QuantityOnHand, req.ReorderLevel, req.Unit, expPtr).Scan(
			&it.ID, &it.HospitalID, &it.DrugName, &it.BatchNumber,
			&it.QuantityOnHand, &it.ReorderLevel, &it.Unit, &exp, &it.UpdatedAt,
		); err != nil {
			return err
		}
		if exp != nil {
			sExp := exp.Format("2006-01-02")
			it.ExpiryDate = &sExp
		}
		it.IsLowStock = it.QuantityOnHand <= it.ReorderLevel
		return nil
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Unable to add inventory batch.", nil)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"item": it})
}

func (s *Server) handleStaffUpdatePharmacyInventoryItem(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	invID, err := uuid.Parse(chi.URLParam(r, "inventoryId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid inventory id.", nil)
		return
	}

	var req struct {
		QuantityOnHand *int `json:"quantity_on_hand"`
		ReorderLevel   *int `json:"reorder_level"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	if (req.QuantityOnHand != nil && *req.QuantityOnHand < 0) || (req.ReorderLevel != nil && *req.ReorderLevel < 0) {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Quantities cannot be negative.", nil)
		return
	}

	var it pharmacyInventoryDTO
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var exp *time.Time
		if err := tx.QueryRow(r.Context(), `
			UPDATE pharmacy_inventory
			SET quantity_on_hand = COALESCE($2, quantity_on_hand),
			    reorder_level = COALESCE($3, reorder_level),
			    updated_at = NOW()
			WHERE id = $1
			RETURNING id, hospital_id, drug_name, batch_number, quantity_on_hand, reorder_level, unit, expiry_date, updated_at
		`, invID, req.QuantityOnHand, req.ReorderLevel).Scan(
			&it.ID, &it.HospitalID, &it.DrugName, &it.BatchNumber,
			&it.QuantityOnHand, &it.ReorderLevel, &it.Unit, &exp, &it.UpdatedAt,
		); err != nil {
			return err
		}
		if exp != nil {
			sExp := exp.Format("2006-01-02")
			it.ExpiryDate = &sExp
		}
		it.IsLowStock = it.QuantityOnHand <= it.ReorderLevel
		return nil
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Inventory item not found.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Unable to update inventory.", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"item": it})
}
