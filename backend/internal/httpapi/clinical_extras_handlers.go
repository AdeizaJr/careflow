package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"careflow/backend/internal/auth"
)

type clinicalTemplateDTO struct {
	ID         uuid.UUID `json:"id"`
	HospitalID uuid.UUID `json:"hospital_id"`
	Name       string    `json:"name"`
	Subjective string    `json:"subjective"`
	Objective  string    `json:"objective"`
	Assessment string    `json:"assessment"`
	Plan       string    `json:"plan"`
	CreatedAt  time.Time `json:"created_at"`
}

func (s *Server) handleStaffListClinicalTemplates(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())

	templates := make([]clinicalTemplateDTO, 0)
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `
			SELECT id, hospital_id, name, subjective, objective, assessment, plan, created_at
			FROM clinical_templates
			ORDER BY name ASC
		`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t clinicalTemplateDTO
			if err := rows.Scan(&t.ID, &t.HospitalID, &t.Name, &t.Subjective, &t.Objective, &t.Assessment, &t.Plan, &t.CreatedAt); err != nil {
				return err
			}
			templates = append(templates, t)
		}
		return rows.Err()
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Unable to load clinical templates.", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": templates})
}

func (s *Server) handleStaffCreateClinicalTemplate(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	actor := auth.ActorFromContext(r.Context())

	var req struct {
		Name       string `json:"name"`
		Subjective string `json:"subjective"`
		Objective  string `json:"objective"`
		Assessment string `json:"assessment"`
		Plan       string `json:"plan"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Template name is required.", nil)
		return
	}

	var t clinicalTemplateDTO
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), `
			INSERT INTO clinical_templates (hospital_id, name, subjective, objective, assessment, plan, created_by_user_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id, hospital_id, name, subjective, objective, assessment, plan, created_at
		`, hospitalID, req.Name, strings.TrimSpace(req.Subjective), strings.TrimSpace(req.Objective), strings.TrimSpace(req.Assessment), strings.TrimSpace(req.Plan), actor.UserID).Scan(
			&t.ID, &t.HospitalID, &t.Name, &t.Subjective, &t.Objective, &t.Assessment, &t.Plan, &t.CreatedAt,
		)
	})
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			writeAPIError(w, http.StatusConflict, "DUPLICATE_TEMPLATE", "A template with this name already exists.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Unable to create template.", nil)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"template": t})
}

func (s *Server) handleStaffDeleteClinicalTemplate(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	tplID, err := uuid.Parse(chi.URLParam(r, "templateId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid template id.", nil)
		return
	}
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(r.Context(), `DELETE FROM clinical_templates WHERE id = $1`, tplID)
		return execErr
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Unable to delete template.", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

var allergyDrugClasses = map[string][]string{
	"penicillin": {"penicillin", "amoxicillin", "ampicillin", "augmentin", "amoxiclav", "piperacillin", "cloxacillin"},
	"sulfa":      {"sulfa", "sulfamethoxazole", "cotrimoxazole", "bactrim", "septrin", "sulfadiazine"},
	"nsaid":      {"ibuprofen", "diclofenac", "naproxen", "aspirin", "ketorolac", "piroxicam", "meloxicam"},
	"cephalosporin": {"ceftriaxone", "cefixime", "cefuroxime", "cephalexin", "ceftazidime"},
}

func checkDrugAllergies(drugName string, allergies []string) []string {
	drug := strings.ToLower(strings.TrimSpace(drugName))
	if drug == "" || len(allergies) == 0 {
		return nil
	}
	var warnings []string
	for _, rawAllergy := range allergies {
		allergy := strings.ToLower(strings.TrimSpace(rawAllergy))
		if allergy == "" {
			continue
		}
		if strings.Contains(drug, allergy) || strings.Contains(allergy, drug) {
			warnings = append(warnings, rawAllergy)
			continue
		}
		for className, members := range allergyDrugClasses {
			if strings.Contains(allergy, className) {
				for _, m := range members {
					if strings.Contains(drug, m) {
						warnings = append(warnings, rawAllergy+" ("+className+" class)")
						break
					}
				}
			}
		}
	}
	return warnings
}
