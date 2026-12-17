package httpapi

import (
	"context"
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

type serviceCatalogDTO struct {
	ID             uuid.UUID `json:"id"`
	HospitalID     uuid.UUID `json:"hospital_id"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	Category       string    `json:"category"`
	UnitPriceCents int64     `json:"unit_price_cents"`
	Currency       string    `json:"currency"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type invoiceItemDTO struct {
	ID               uuid.UUID  `json:"id"`
	InvoiceID        uuid.UUID  `json:"invoice_id"`
	ServiceCatalogID *uuid.UUID `json:"service_catalog_id,omitempty"`
	Category         string     `json:"category"`
	Description      string     `json:"description"`
	Quantity         int        `json:"quantity"`
	UnitPriceCents   int64      `json:"unit_price_cents"`
	LineTotalCents   int64      `json:"line_total_cents"`
	CreatedAt        time.Time  `json:"created_at"`
}

type paymentDTO struct {
	ID               uuid.UUID `json:"id"`
	InvoiceID        uuid.UUID `json:"invoice_id"`
	ReceiptNumber    string    `json:"receipt_number"`
	AmountCents      int64     `json:"amount_cents"`
	Method           string    `json:"method"`
	Reference        string    `json:"reference"`
	Notes            string    `json:"notes"`
	ReceivedByUserID uuid.UUID `json:"received_by_user_id"`
	ReceivedByName   string    `json:"received_by_name"`
	PaidAt           time.Time `json:"paid_at"`
}

type invoiceDTO struct {
	ID                uuid.UUID        `json:"id"`
	HospitalID        uuid.UUID        `json:"hospital_id"`
	HospitalName      string           `json:"hospital_name,omitempty"`
	HospitalPatientID uuid.UUID        `json:"hospital_patient_id"`
	PatientName       string           `json:"patient_name"`
	PatientMRN        string           `json:"patient_mrn"`
	EncounterID       *uuid.UUID       `json:"encounter_id,omitempty"`
	AppointmentID     *uuid.UUID       `json:"appointment_id,omitempty"`
	InvoiceNumber     string           `json:"invoice_number"`
	Status            string           `json:"status"`
	Currency          string           `json:"currency"`
	SubtotalCents     int64            `json:"subtotal_cents"`
	DiscountCents     int64            `json:"discount_cents"`
	TotalCents        int64            `json:"total_cents"`
	PaidCents         int64            `json:"paid_cents"`
	BalanceCents      int64            `json:"balance_cents"`
	PayerType         string           `json:"payer_type"`
	HMOProvider       string           `json:"hmo_provider"`
	HMOMemberID       string           `json:"hmo_member_id"`
	HMOCoveredCents   int64            `json:"hmo_covered_cents"`
	Notes             string           `json:"notes"`
	IssuedAt          *time.Time       `json:"issued_at,omitempty"`
	VoidedAt          *time.Time       `json:"voided_at,omitempty"`
	CreatedByName     string           `json:"created_by_name"`
	CreatedAt         time.Time        `json:"created_at"`
	UpdatedAt         time.Time        `json:"updated_at"`
	Items             []invoiceItemDTO `json:"items"`
	Payments          []paymentDTO     `json:"payments"`
}

var validBillingCategories = map[string]bool{
	"consultation": true,
	"lab":          true,
	"pharmacy":     true,
	"procedure":    true,
	"other":        true,
}

var validPaymentMethods = map[string]bool{
	"cash":     true,
	"card":     true,
	"transfer": true,
	"hmo":      true,
	"other":    true,
}

func (s *Server) handleStaffListServiceCatalog(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	includeInactive := r.URL.Query().Get("include_inactive") == "true"

	items := make([]serviceCatalogDTO, 0)
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `
			SELECT id, hospital_id, code, name, category, unit_price_cents, currency, is_active, created_at, updated_at
			FROM service_catalog
			WHERE ($1::boolean = TRUE OR is_active = TRUE)
			ORDER BY category ASC, name ASC
		`, includeInactive)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var it serviceCatalogDTO
			if err := rows.Scan(
				&it.ID, &it.HospitalID, &it.Code, &it.Name, &it.Category,
				&it.UnitPriceCents, &it.Currency, &it.IsActive, &it.CreatedAt, &it.UpdatedAt,
			); err != nil {
				return err
			}
			items = append(items, it)
		}
		return rows.Err()
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "db_error", "failed to load service catalog", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleStaffCreateServiceCatalogItem(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	actor := auth.ActorFromContext(r.Context())

	var req struct {
		Code           string `json:"code"`
		Name           string `json:"name"`
		Category       string `json:"category"`
		UnitPriceCents int64  `json:"unit_price_cents"`
		Currency       string `json:"currency"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_json", "invalid request body", nil)
		return
	}

	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	req.Category = strings.TrimSpace(req.Category)
	req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))
	if req.Currency == "" {
		req.Currency = "NGN"
	}

	if req.Name == "" {
		writeAPIError(w, http.StatusBadRequest, "validation_error", "service name is required", nil)
		return
	}
	if !validBillingCategories[req.Category] {
		writeAPIError(w, http.StatusBadRequest, "validation_error", "invalid billing category", nil)
		return
	}
	if req.UnitPriceCents < 0 {
		writeAPIError(w, http.StatusBadRequest, "validation_error", "unit price cannot be negative", nil)
		return
	}

	var item serviceCatalogDTO
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), `
			INSERT INTO service_catalog (hospital_id, code, name, category, unit_price_cents, currency)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id, hospital_id, code, name, category, unit_price_cents, currency, is_active, created_at, updated_at
		`, hospitalID, req.Code, req.Name, req.Category, req.UnitPriceCents, req.Currency).Scan(
			&item.ID, &item.HospitalID, &item.Code, &item.Name, &item.Category,
			&item.UnitPriceCents, &item.Currency, &item.IsActive, &item.CreatedAt, &item.UpdatedAt,
		)
	})
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			writeAPIError(w, http.StatusConflict, "duplicate_service", "a service with this name already exists", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "db_error", "failed to create catalog item", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		Action:       "billing.catalog_create",
		ResourceType: "service_catalog",
		ResourceID:   item.ID.String(),
	})

	writeJSON(w, http.StatusCreated, map[string]any{"item": item})
}

func (s *Server) handleStaffUpdateServiceCatalogItem(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	actor := auth.ActorFromContext(r.Context())
	itemID, err := uuid.Parse(chi.URLParam(r, "catalogId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_id", "invalid catalog item id", nil)
		return
	}

	var req struct {
		Code           *string `json:"code"`
		Name           *string `json:"name"`
		Category       *string `json:"category"`
		UnitPriceCents *int64  `json:"unit_price_cents"`
		IsActive       *bool   `json:"is_active"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_json", "invalid request body", nil)
		return
	}
	if req.Category != nil && !validBillingCategories[strings.TrimSpace(*req.Category)] {
		writeAPIError(w, http.StatusBadRequest, "validation_error", "invalid billing category", nil)
		return
	}
	if req.UnitPriceCents != nil && *req.UnitPriceCents < 0 {
		writeAPIError(w, http.StatusBadRequest, "validation_error", "unit price cannot be negative", nil)
		return
	}

	var item serviceCatalogDTO
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), `
			UPDATE service_catalog
			SET
				code = COALESCE($2, code),
				name = COALESCE(NULLIF(TRIM($3), ''), name),
				category = COALESCE($4, category),
				unit_price_cents = COALESCE($5, unit_price_cents),
				is_active = COALESCE($6, is_active),
				updated_at = NOW()
			WHERE id = $1
			RETURNING id, hospital_id, code, name, category, unit_price_cents, currency, is_active, created_at, updated_at
		`, itemID, req.Code, req.Name, req.Category, req.UnitPriceCents, req.IsActive).Scan(
			&item.ID, &item.HospitalID, &item.Code, &item.Name, &item.Category,
			&item.UnitPriceCents, &item.Currency, &item.IsActive, &item.CreatedAt, &item.UpdatedAt,
		)
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "not_found", "catalog item not found", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "db_error", "failed to update catalog item", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		Action:       "billing.catalog_update",
		ResourceType: "service_catalog",
		ResourceID:   item.ID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{"item": item})
}

func (s *Server) handleStaffListInvoices(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	patientFilter := strings.TrimSpace(r.URL.Query().Get("patient_chart_id"))

	invoices := make([]invoiceDTO, 0)
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `
			SELECT
				inv.id, inv.hospital_id, inv.hospital_patient_id,
				hp.full_name, hp.mrn,
				inv.encounter_id, inv.appointment_id,
				inv.invoice_number, inv.status, inv.currency,
				inv.subtotal_cents, inv.discount_cents, inv.total_cents, inv.paid_cents,
				inv.payer_type, inv.hmo_provider, inv.hmo_member_id, inv.hmo_covered_cents,
				inv.notes, inv.issued_at, inv.voided_at,
				COALESCE(u.full_name, ''), inv.created_at, inv.updated_at
			FROM invoices inv
			JOIN hospital_patients hp ON hp.id = inv.hospital_patient_id
			LEFT JOIN users u ON u.id = inv.created_by_user_id
			WHERE ($1 = '' OR inv.status = $1)
			  AND ($2 = '' OR inv.hospital_patient_id::text = $2)
			ORDER BY inv.created_at DESC
			LIMIT 100
		`, statusFilter, patientFilter)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var inv invoiceDTO
			if err := rows.Scan(
				&inv.ID, &inv.HospitalID, &inv.HospitalPatientID,
				&inv.PatientName, &inv.PatientMRN,
				&inv.EncounterID, &inv.AppointmentID,
				&inv.InvoiceNumber, &inv.Status, &inv.Currency,
				&inv.SubtotalCents, &inv.DiscountCents, &inv.TotalCents, &inv.PaidCents,
				&inv.PayerType, &inv.HMOProvider, &inv.HMOMemberID, &inv.HMOCoveredCents,
				&inv.Notes, &inv.IssuedAt, &inv.VoidedAt,
				&inv.CreatedByName, &inv.CreatedAt, &inv.UpdatedAt,
			); err != nil {
				return err
			}
			inv.BalanceCents = maxInt64(0, inv.TotalCents-inv.PaidCents)
			inv.Items = []invoiceItemDTO{}
			inv.Payments = []paymentDTO{}
			invoices = append(invoices, inv)
		}
		if err := rows.Err(); err != nil {
			return err
		}

		for i := range invoices {
			if err := loadInvoiceChildrenTx(r.Context(), tx, &invoices[i]); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "db_error", "failed to load invoices", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invoices": invoices})
}

func (s *Server) handleStaffGetInvoice(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	invoiceID, err := uuid.Parse(chi.URLParam(r, "invoiceId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_id", "invalid invoice id", nil)
		return
	}

	var inv invoiceDTO
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var err error
		inv, err = loadInvoiceTx(r.Context(), tx, invoiceID)
		return err
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "not_found", "invoice not found", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "db_error", "failed to load invoice", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invoice": inv})
}

type createInvoiceItemInput struct {
	ServiceCatalogID *uuid.UUID `json:"service_catalog_id"`
	Category         string     `json:"category"`
	Description      string     `json:"description"`
	Quantity         int        `json:"quantity"`
	UnitPriceCents   int64      `json:"unit_price_cents"`
}

func (s *Server) handleStaffCreateInvoice(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	actor := auth.ActorFromContext(r.Context())

	var req struct {
		HospitalPatientID uuid.UUID                `json:"hospital_patient_id"`
		EncounterID       *uuid.UUID               `json:"encounter_id"`
		AppointmentID     *uuid.UUID               `json:"appointment_id"`
		Currency          string                   `json:"currency"`
		DiscountCents     int64                    `json:"discount_cents"`
		PayerType         string                   `json:"payer_type"`
		HMOProvider       string                   `json:"hmo_provider"`
		HMOMemberID       string                   `json:"hmo_member_id"`
		HMOCoveredCents   int64                    `json:"hmo_covered_cents"`
		Notes             string                   `json:"notes"`
		IssueImmediately  bool                     `json:"issue_immediately"`
		Items             []createInvoiceItemInput `json:"items"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_json", "invalid request body", nil)
		return
	}
	if req.HospitalPatientID == uuid.Nil {
		writeAPIError(w, http.StatusBadRequest, "validation_error", "hospital_patient_id is required", nil)
		return
	}
	if req.DiscountCents < 0 {
		writeAPIError(w, http.StatusBadRequest, "validation_error", "discount cannot be negative", nil)
		return
	}
	req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))
	if req.Currency == "" {
		req.Currency = "NGN"
	}
	req.PayerType = strings.TrimSpace(req.PayerType)
	if req.PayerType == "" {
		req.PayerType = "self_pay"
	}
	if req.PayerType != "self_pay" && req.PayerType != "hmo" {
		writeAPIError(w, http.StatusBadRequest, "validation_error", "payer_type must be self_pay or hmo", nil)
		return
	}
	if req.HMOCoveredCents < 0 {
		writeAPIError(w, http.StatusBadRequest, "validation_error", "hmo_covered_cents cannot be negative", nil)
		return
	}

	for _, it := range req.Items {
		if !validBillingCategories[strings.TrimSpace(it.Category)] {
			writeAPIError(w, http.StatusBadRequest, "validation_error", "invalid line item category", nil)
			return
		}
		if strings.TrimSpace(it.Description) == "" {
			writeAPIError(w, http.StatusBadRequest, "validation_error", "line item description is required", nil)
			return
		}
		if it.Quantity <= 0 || it.UnitPriceCents < 0 {
			writeAPIError(w, http.StatusBadRequest, "validation_error", "line item quantity must be > 0 and price >= 0", nil)
			return
		}
	}

	var inv invoiceDTO
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		// Verify patient exists in this hospital
		var exists bool
		if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM hospital_patients WHERE id = $1)`, req.HospitalPatientID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return pgx.ErrNoRows
		}

		invNumber, err := nextInvoiceNumberTx(r.Context(), tx)
		if err != nil {
			return err
		}

		status := "draft"
		var issuedAt *time.Time
		if req.IssueImmediately {
			status = "issued"
			now := time.Now().UTC()
			issuedAt = &now
		}

		var invoiceID uuid.UUID
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO invoices (
				hospital_id, hospital_patient_id, encounter_id, appointment_id,
				invoice_number, status, currency, discount_cents, payer_type, hmo_provider, hmo_member_id, hmo_covered_cents,
				notes, issued_at, created_by_user_id
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
			RETURNING id
		`, hospitalID, req.HospitalPatientID, req.EncounterID, req.AppointmentID,
			invNumber, status, req.Currency, req.DiscountCents, req.PayerType, strings.TrimSpace(req.HMOProvider), strings.TrimSpace(req.HMOMemberID), req.HMOCoveredCents,
			strings.TrimSpace(req.Notes), issuedAt, actor.UserID,
		).Scan(&invoiceID); err != nil {
			return err
		}

		for _, it := range req.Items {
			lineTotal := int64(it.Quantity) * it.UnitPriceCents
			if _, err := tx.Exec(r.Context(), `
				INSERT INTO invoice_items (
					hospital_id, invoice_id, service_catalog_id, category, description, quantity, unit_price_cents, line_total_cents
				)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			`, hospitalID, invoiceID, it.ServiceCatalogID, strings.TrimSpace(it.Category), strings.TrimSpace(it.Description), it.Quantity, it.UnitPriceCents, lineTotal); err != nil {
				return err
			}
		}

		if err := recalculateInvoiceTotalsTx(r.Context(), tx, invoiceID); err != nil {
			return err
		}
		inv, err = loadInvoiceTx(r.Context(), tx, invoiceID)
		return err
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "not_found", "patient chart not found in this hospital", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "db_error", "failed to create invoice", nil)
		return
	}

	if req.IssueImmediately {
		s.notifyPatient(r.Context(), hospitalID, inv.HospitalPatientID, "invoice_issued", "New invoice issued", "Invoice "+inv.InvoiceNumber+" has been issued to your account.", "/app/records")
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		Action:       "billing.invoice_create",
		ResourceType: "invoice",
		ResourceID:   inv.ID.String(),
	})

	writeJSON(w, http.StatusCreated, map[string]any{"invoice": inv})
}

type billableEncounterDTO struct {
	EncounterID       uuid.UUID  `json:"encounter_id"`
	HospitalPatientID uuid.UUID  `json:"hospital_patient_id"`
	PatientName       string     `json:"patient_name"`
	PatientMRN        string     `json:"patient_mrn"`
	DoctorName        string     `json:"doctor_name"`
	Status            string     `json:"status"`
	StartedAt         time.Time  `json:"started_at"`
	SignedAt          *time.Time `json:"signed_at,omitempty"`
	HasInvoice        bool       `json:"has_invoice"`
}

func (s *Server) handleStaffListBillableEncounters(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())

	encounters := make([]billableEncounterDTO, 0)
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `
			SELECT
				e.id, e.hospital_patient_id,
				hp.full_name, hp.mrn,
				COALESCE(doc.full_name, ''),
				e.status, e.created_at, e.signed_at,
				EXISTS(SELECT 1 FROM invoices inv WHERE inv.encounter_id = e.id AND inv.status <> 'void')
			FROM encounters e
			JOIN hospital_patients hp ON hp.id = e.hospital_patient_id
			LEFT JOIN users doc ON doc.id = COALESCE(e.signed_by_user_id, e.doctor_user_id)
			ORDER BY e.created_at DESC
			LIMIT 50
		`)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var b billableEncounterDTO
			if err := rows.Scan(
				&b.EncounterID, &b.HospitalPatientID,
				&b.PatientName, &b.PatientMRN,
				&b.DoctorName,
				&b.Status, &b.StartedAt, &b.SignedAt,
				&b.HasInvoice,
			); err != nil {
				return err
			}
			encounters = append(encounters, b)
		}
		return rows.Err()
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "db_error", "failed to load billable encounters", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"encounters": encounters})
}

func (s *Server) handleStaffGenerateInvoiceFromEncounter(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	actor := auth.ActorFromContext(r.Context())
	encounterID, err := uuid.Parse(chi.URLParam(r, "encounterId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_id", "invalid encounter id", nil)
		return
	}

	var inv invoiceDTO
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var patientChartID uuid.UUID
		var appointmentID *uuid.UUID
		if err := tx.QueryRow(r.Context(), `
			SELECT hospital_patient_id, appointment_id
			FROM encounters
			WHERE id = $1
		`, encounterID).Scan(&patientChartID, &appointmentID); err != nil {
			return err
		}

		// Load catalog prices by lowercase name for smart matching
		catalogByName := make(map[string]serviceCatalogDTO)
		var defaultConsult *serviceCatalogDTO
		catRows, err := tx.Query(r.Context(), `
			SELECT id, hospital_id, code, name, category, unit_price_cents, currency, is_active, created_at, updated_at
			FROM service_catalog
			WHERE is_active = TRUE
		`)
		if err == nil {
			defer catRows.Close()
			for catRows.Next() {
				var c serviceCatalogDTO
				if scanErr := catRows.Scan(&c.ID, &c.HospitalID, &c.Code, &c.Name, &c.Category, &c.UnitPriceCents, &c.Currency, &c.IsActive, &c.CreatedAt, &c.UpdatedAt); scanErr == nil {
					catalogByName[strings.ToLower(c.Name)] = c
					if c.Category == "consultation" && defaultConsult == nil {
						cCopy := c
						defaultConsult = &cCopy
					}
				}
			}
		}

		invNumber, err := nextInvoiceNumberTx(r.Context(), tx)
		if err != nil {
			return err
		}

		var invoiceID uuid.UUID
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO invoices (
				hospital_id, hospital_patient_id, encounter_id, appointment_id,
				invoice_number, status, currency, created_by_user_id
			)
			VALUES ($1, $2, $3, $4, $5, 'draft', 'NGN', $6)
			RETURNING id
		`, hospitalID, patientChartID, encounterID, appointmentID, invNumber, actor.UserID).Scan(&invoiceID); err != nil {
			return err
		}

		// 1. Add Consultation item
		consultDesc := "Outpatient Consultation"
		var consultPrice int64
		var consultCatID *uuid.UUID
		if defaultConsult != nil {
			consultDesc = defaultConsult.Name
			consultPrice = defaultConsult.UnitPriceCents
			consultCatID = &defaultConsult.ID
		}
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO invoice_items (hospital_id, invoice_id, service_catalog_id, category, description, quantity, unit_price_cents, line_total_cents)
			VALUES ($1, $2, $3, 'consultation', $4, 1, $5, $5)
		`, hospitalID, invoiceID, consultCatID, consultDesc, consultPrice); err != nil {
			return err
		}

		// 2. Add Lab Orders from this encounter
		labRows, err := tx.Query(r.Context(), `
			SELECT test_name
			FROM lab_orders
			WHERE encounter_id = $1 AND status <> 'cancelled'
		`, encounterID)
		if err == nil {
			var testNames []string
			for labRows.Next() {
				var tn string
				if scanErr := labRows.Scan(&tn); scanErr == nil {
					testNames = append(testNames, tn)
				}
			}
			labRows.Close()
			for _, tn := range testNames {
				var price int64
				var catID *uuid.UUID
				if matched, ok := catalogByName[strings.ToLower(tn)]; ok {
					price = matched.UnitPriceCents
					idCopy := matched.ID
					catID = &idCopy
				}
				if _, err := tx.Exec(r.Context(), `
					INSERT INTO invoice_items (hospital_id, invoice_id, service_catalog_id, category, description, quantity, unit_price_cents, line_total_cents)
					VALUES ($1, $2, $3, 'lab', $4, 1, $5, $5)
				`, hospitalID, invoiceID, catID, "Lab: "+tn, price); err != nil {
					return err
				}
			}
		}

		// 3. Add Internal Pharmacy Prescriptions from this encounter
		rxRows, err := tx.Query(r.Context(), `
			SELECT drug_name, dosage
			FROM prescriptions
			WHERE encounter_id = $1 AND fulfillment_type = 'internal_pharmacy'
		`, encounterID)
		if err == nil {
			type rxItem struct{ drug, dosage string }
			var rxs []rxItem
			for rxRows.Next() {
				var x rxItem
				if scanErr := rxRows.Scan(&x.drug, &x.dosage); scanErr == nil {
					rxs = append(rxs, x)
				}
			}
			rxRows.Close()
			for _, x := range rxs {
				var price int64
				var catID *uuid.UUID
				if matched, ok := catalogByName[strings.ToLower(x.drug)]; ok {
					price = matched.UnitPriceCents
					idCopy := matched.ID
					catID = &idCopy
				}
				desc := strings.TrimSpace(x.drug + " " + x.dosage)
				if _, err := tx.Exec(r.Context(), `
					INSERT INTO invoice_items (hospital_id, invoice_id, service_catalog_id, category, description, quantity, unit_price_cents, line_total_cents)
					VALUES ($1, $2, $3, 'pharmacy', $4, 1, $5, $5)
				`, hospitalID, invoiceID, catID, "Pharmacy: "+desc, price); err != nil {
					return err
				}
			}
		}

		if err := recalculateInvoiceTotalsTx(r.Context(), tx, invoiceID); err != nil {
			return err
		}
		inv, err = loadInvoiceTx(r.Context(), tx, invoiceID)
		return err
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "not_found", "encounter not found", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "db_error", "failed to generate invoice from encounter", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		Action:       "billing.invoice_generate",
		ResourceType: "invoice",
		ResourceID:   inv.ID.String(),
	})

	writeJSON(w, http.StatusCreated, map[string]any{"invoice": inv})
}

func (s *Server) handleStaffAddInvoiceItem(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	invoiceID, err := uuid.Parse(chi.URLParam(r, "invoiceId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_id", "invalid invoice id", nil)
		return
	}

	var req createInvoiceItemInput
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_json", "invalid request body", nil)
		return
	}
	req.Category = strings.TrimSpace(req.Category)
	req.Description = strings.TrimSpace(req.Description)
	if !validBillingCategories[req.Category] || req.Description == "" || req.Quantity <= 0 || req.UnitPriceCents < 0 {
		writeAPIError(w, http.StatusBadRequest, "validation_error", "valid category, description, quantity (>0), and unit_price_cents (>=0) are required", nil)
		return
	}

	var inv invoiceDTO
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(r.Context(), `SELECT status FROM invoices WHERE id = $1 FOR UPDATE`, invoiceID).Scan(&status); err != nil {
			return err
		}
		if status != "draft" {
			return errInvoiceNotDraft
		}
		lineTotal := int64(req.Quantity) * req.UnitPriceCents
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO invoice_items (hospital_id, invoice_id, service_catalog_id, category, description, quantity, unit_price_cents, line_total_cents)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`, hospitalID, invoiceID, req.ServiceCatalogID, req.Category, req.Description, req.Quantity, req.UnitPriceCents, lineTotal); err != nil {
			return err
		}
		if err := recalculateInvoiceTotalsTx(r.Context(), tx, invoiceID); err != nil {
			return err
		}
		inv, err = loadInvoiceTx(r.Context(), tx, invoiceID)
		return err
	})
	if err != nil {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeAPIError(w, http.StatusNotFound, "not_found", "invoice not found", nil)
		case errors.Is(err, errInvoiceNotDraft):
			writeAPIError(w, http.StatusConflict, "invoice_locked", "only draft invoices can be modified", nil)
		default:
			writeAPIError(w, http.StatusInternalServerError, "db_error", "failed to add invoice item", nil)
		}
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"invoice": inv})
}

func (s *Server) handleStaffRemoveInvoiceItem(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	invoiceID, err := uuid.Parse(chi.URLParam(r, "invoiceId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_id", "invalid invoice id", nil)
		return
	}
	itemID, err := uuid.Parse(chi.URLParam(r, "itemId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_id", "invalid item id", nil)
		return
	}

	var inv invoiceDTO
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(r.Context(), `SELECT status FROM invoices WHERE id = $1 FOR UPDATE`, invoiceID).Scan(&status); err != nil {
			return err
		}
		if status != "draft" {
			return errInvoiceNotDraft
		}
		tag, err := tx.Exec(r.Context(), `DELETE FROM invoice_items WHERE id = $1 AND invoice_id = $2`, itemID, invoiceID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		if err := recalculateInvoiceTotalsTx(r.Context(), tx, invoiceID); err != nil {
			return err
		}
		inv, err = loadInvoiceTx(r.Context(), tx, invoiceID)
		return err
	})
	if err != nil {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeAPIError(w, http.StatusNotFound, "not_found", "invoice item not found", nil)
		case errors.Is(err, errInvoiceNotDraft):
			writeAPIError(w, http.StatusConflict, "invoice_locked", "only draft invoices can be modified", nil)
		default:
			writeAPIError(w, http.StatusInternalServerError, "db_error", "failed to remove invoice item", nil)
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invoice": inv})
}

func (s *Server) handleStaffIssueInvoice(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	actor := auth.ActorFromContext(r.Context())
	invoiceID, err := uuid.Parse(chi.URLParam(r, "invoiceId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_id", "invalid invoice id", nil)
		return
	}

	var inv invoiceDTO
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(r.Context(), `SELECT status FROM invoices WHERE id = $1 FOR UPDATE`, invoiceID).Scan(&status); err != nil {
			return err
		}
		if status != "draft" {
			return errInvoiceNotDraft
		}
		if _, err := tx.Exec(r.Context(), `
			UPDATE invoices SET status = 'issued', issued_at = NOW(), updated_at = NOW()
			WHERE id = $1
		`, invoiceID); err != nil {
			return err
		}
		inv, err = loadInvoiceTx(r.Context(), tx, invoiceID)
		return err
	})
	if err != nil {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeAPIError(w, http.StatusNotFound, "not_found", "invoice not found", nil)
		case errors.Is(err, errInvoiceNotDraft):
			writeAPIError(w, http.StatusConflict, "invalid_state", "only draft invoices can be issued", nil)
		default:
			writeAPIError(w, http.StatusInternalServerError, "db_error", "failed to issue invoice", nil)
		}
		return
	}

	s.notifyPatient(r.Context(), hospitalID, inv.HospitalPatientID, "invoice_issued", "New invoice issued", "Invoice "+inv.InvoiceNumber+" has been issued to your account.", "/app/records")

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		Action:       "billing.invoice_issue",
		ResourceType: "invoice",
		ResourceID:   inv.ID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{"invoice": inv})
}

func (s *Server) handleStaffVoidInvoice(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	actor := auth.ActorFromContext(r.Context())
	invoiceID, err := uuid.Parse(chi.URLParam(r, "invoiceId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_id", "invalid invoice id", nil)
		return
	}

	var inv invoiceDTO
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var status string
		var paidCents int64
		if err := tx.QueryRow(r.Context(), `SELECT status, paid_cents FROM invoices WHERE id = $1 FOR UPDATE`, invoiceID).Scan(&status, &paidCents); err != nil {
			return err
		}
		if status == "void" {
			return errInvalidTransition
		}
		if paidCents > 0 {
			return errInvoiceHasPayments
		}
		if _, err := tx.Exec(r.Context(), `
			UPDATE invoices SET status = 'void', voided_at = NOW(), updated_at = NOW()
			WHERE id = $1
		`, invoiceID); err != nil {
			return err
		}
		inv, err = loadInvoiceTx(r.Context(), tx, invoiceID)
		return err
	})
	if err != nil {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeAPIError(w, http.StatusNotFound, "not_found", "invoice not found", nil)
		case errors.Is(err, errInvoiceHasPayments):
			writeAPIError(w, http.StatusConflict, "has_payments", "cannot void an invoice with recorded payments", nil)
		case errors.Is(err, errInvalidTransition):
			writeAPIError(w, http.StatusConflict, "already_void", "invoice is already voided", nil)
		default:
			writeAPIError(w, http.StatusInternalServerError, "db_error", "failed to void invoice", nil)
		}
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		Action:       "billing.invoice_void",
		ResourceType: "invoice",
		ResourceID:   inv.ID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{"invoice": inv})
}

func (s *Server) handleStaffRecordPayment(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	actor := auth.ActorFromContext(r.Context())
	invoiceID, err := uuid.Parse(chi.URLParam(r, "invoiceId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_id", "invalid invoice id", nil)
		return
	}

	var req struct {
		AmountCents int64  `json:"amount_cents"`
		Method      string `json:"method"`
		Reference   string `json:"reference"`
		Notes       string `json:"notes"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_json", "invalid request body", nil)
		return
	}
	req.Method = strings.TrimSpace(req.Method)
	if req.AmountCents <= 0 {
		writeAPIError(w, http.StatusBadRequest, "validation_error", "amount_cents must be greater than zero", nil)
		return
	}
	if !validPaymentMethods[req.Method] {
		writeAPIError(w, http.StatusBadRequest, "validation_error", "invalid payment method", nil)
		return
	}

	var inv invoiceDTO
	var payment paymentDTO
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		var status string
		var totalCents, paidCents int64
		if err := tx.QueryRow(r.Context(), `
			SELECT status, total_cents, paid_cents
			FROM invoices
			WHERE id = $1
			FOR UPDATE
		`, invoiceID).Scan(&status, &totalCents, &paidCents); err != nil {
			return err
		}

		if status == "void" || status == "paid" {
			return errInvalidTransition
		}
		balance := maxInt64(0, totalCents-paidCents)
		if req.AmountCents > balance {
			return errOverpayment
		}

		receiptNum, err := nextReceiptNumberTx(r.Context(), tx)
		if err != nil {
			return err
		}

		if err := tx.QueryRow(r.Context(), `
			INSERT INTO payments (
				hospital_id, invoice_id, receipt_number, amount_cents, method, reference, notes, received_by_user_id
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING id, invoice_id, receipt_number, amount_cents, method, reference, notes, received_by_user_id, paid_at
		`, hospitalID, invoiceID, receiptNum, req.AmountCents, req.Method, strings.TrimSpace(req.Reference), strings.TrimSpace(req.Notes), actor.UserID).Scan(
			&payment.ID, &payment.InvoiceID, &payment.ReceiptNumber, &payment.AmountCents, &payment.Method, &payment.Reference, &payment.Notes, &payment.ReceivedByUserID, &payment.PaidAt,
		); err != nil {
			return err
		}

		newPaid := paidCents + req.AmountCents
		newStatus := "partially_paid"
		if newPaid >= totalCents {
			newStatus = "paid"
		}
		// Auto-issue draft invoice upon receiving payment
		if _, err := tx.Exec(r.Context(), `
			UPDATE invoices
			SET
				paid_cents = $2,
				status = $3,
				issued_at = COALESCE(issued_at, NOW()),
				updated_at = NOW()
			WHERE id = $1
		`, invoiceID, newPaid, newStatus); err != nil {
			return err
		}

		inv, err = loadInvoiceTx(r.Context(), tx, invoiceID)
		return err
	})
	if err != nil {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeAPIError(w, http.StatusNotFound, "not_found", "invoice not found", nil)
		case errors.Is(err, errInvalidTransition):
			writeAPIError(w, http.StatusConflict, "invalid_state", "cannot record payment on a paid or voided invoice", nil)
		case errors.Is(err, errOverpayment):
			writeAPIError(w, http.StatusBadRequest, "overpayment", "payment amount exceeds remaining invoice balance", nil)
		default:
			writeAPIError(w, http.StatusInternalServerError, "db_error", "failed to record payment", nil)
		}
		return
	}

	// Email receipt if patient has an email on file
	var patientEmail string
	_ = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), `SELECT email FROM hospital_patients WHERE id = $1`, inv.HospitalPatientID).Scan(&patientEmail)
	})
	if patientEmail != "" {
		s.mailer.SendAsync(
			patientEmail,
			"CareFlow Payment Receipt "+payment.ReceiptNumber,
			fmt.Sprintf("Thank you for your payment of %.2f %s for invoice %s.\nReceipt: %s", float64(payment.AmountCents)/100.0, inv.Currency, inv.InvoiceNumber, payment.ReceiptNumber),
		)
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		Action:       "billing.payment_record",
		ResourceType: "payment",
		ResourceID:   payment.ID.String(),
	})

	writeJSON(w, http.StatusCreated, map[string]any{
		"payment": payment,
		"invoice": inv,
	})
}

func (s *Server) handlePatientListInvoices(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	if actor.PatientID == nil {
		writeJSON(w, http.StatusOK, map[string]any{"invoices": []invoiceDTO{}})
		return
	}

	invoices := make([]invoiceDTO, 0)
	err := s.db.WithPatientTx(r.Context(), *actor.PatientID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `
			SELECT
				inv.id, inv.hospital_id, h.name, inv.hospital_patient_id,
				hp.full_name, hp.mrn,
				inv.encounter_id, inv.appointment_id,
				inv.invoice_number, inv.status, inv.currency,
				inv.subtotal_cents, inv.discount_cents, inv.total_cents, inv.paid_cents,
				inv.payer_type, inv.hmo_provider, inv.hmo_member_id, inv.hmo_covered_cents,
				inv.notes, inv.issued_at, inv.voided_at,
				COALESCE(u.full_name, ''), inv.created_at, inv.updated_at
			FROM invoices inv
			JOIN hospitals h ON h.id = inv.hospital_id
			JOIN hospital_patients hp ON hp.id = inv.hospital_patient_id
			LEFT JOIN users u ON u.id = inv.created_by_user_id
			ORDER BY inv.created_at DESC
			LIMIT 50
		`)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var inv invoiceDTO
			if err := rows.Scan(
				&inv.ID, &inv.HospitalID, &inv.HospitalName, &inv.HospitalPatientID,
				&inv.PatientName, &inv.PatientMRN,
				&inv.EncounterID, &inv.AppointmentID,
				&inv.InvoiceNumber, &inv.Status, &inv.Currency,
				&inv.SubtotalCents, &inv.DiscountCents, &inv.TotalCents, &inv.PaidCents,
				&inv.PayerType, &inv.HMOProvider, &inv.HMOMemberID, &inv.HMOCoveredCents,
				&inv.Notes, &inv.IssuedAt, &inv.VoidedAt,
				&inv.CreatedByName, &inv.CreatedAt, &inv.UpdatedAt,
			); err != nil {
				return err
			}
			inv.BalanceCents = maxInt64(0, inv.TotalCents-inv.PaidCents)
			inv.Items = []invoiceItemDTO{}
			inv.Payments = []paymentDTO{}
			invoices = append(invoices, inv)
		}
		if err := rows.Err(); err != nil {
			return err
		}

		for i := range invoices {
			if err := loadInvoiceChildrenTx(r.Context(), tx, &invoices[i]); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "db_error", "failed to load patient invoices", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"invoices": invoices})
}

var (
	errInvoiceNotDraft    = errors.New("invoice is not in draft status")
	errInvoiceHasPayments = errors.New("invoice has recorded payments")
	errInvalidTransition  = errors.New("invalid billing state transition")
	errOverpayment        = errors.New("payment exceeds balance")
)

func nextInvoiceNumberTx(ctx context.Context, tx pgx.Tx) (string, error) {
	var seq int64
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) + 1 FROM invoices`).Scan(&seq); err != nil {
		return "", err
	}
	return fmt.Sprintf("INV-%s-%04d", time.Now().UTC().Format("20060102"), seq), nil
}

func nextReceiptNumberTx(ctx context.Context, tx pgx.Tx) (string, error) {
	var seq int64
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) + 1 FROM payments`).Scan(&seq); err != nil {
		return "", err
	}
	return fmt.Sprintf("RCT-%s-%04d", time.Now().UTC().Format("20060102"), seq), nil
}

func recalculateInvoiceTotalsTx(ctx context.Context, tx pgx.Tx, invoiceID uuid.UUID) error {
	_, err := tx.Exec(ctx, `
		UPDATE invoices inv
		SET
			subtotal_cents = COALESCE((SELECT SUM(line_total_cents) FROM invoice_items WHERE invoice_id = inv.id), 0),
			total_cents = GREATEST(0, COALESCE((SELECT SUM(line_total_cents) FROM invoice_items WHERE invoice_id = inv.id), 0) - inv.discount_cents),
			updated_at = NOW()
		WHERE inv.id = $1
	`, invoiceID)
	return err
}

func loadInvoiceTx(ctx context.Context, tx pgx.Tx, invoiceID uuid.UUID) (invoiceDTO, error) {
	var inv invoiceDTO
	err := tx.QueryRow(ctx, `
		SELECT
			inv.id, inv.hospital_id, inv.hospital_patient_id,
			hp.full_name, hp.mrn,
			inv.encounter_id, inv.appointment_id,
			inv.invoice_number, inv.status, inv.currency,
			inv.subtotal_cents, inv.discount_cents, inv.total_cents, inv.paid_cents,
			inv.notes, inv.issued_at, inv.voided_at,
			COALESCE(u.full_name, ''), inv.created_at, inv.updated_at
		FROM invoices inv
		JOIN hospital_patients hp ON hp.id = inv.hospital_patient_id
		LEFT JOIN users u ON u.id = inv.created_by_user_id
		WHERE inv.id = $1
	`, invoiceID).Scan(
		&inv.ID, &inv.HospitalID, &inv.HospitalPatientID,
		&inv.PatientName, &inv.PatientMRN,
		&inv.EncounterID, &inv.AppointmentID,
		&inv.InvoiceNumber, &inv.Status, &inv.Currency,
		&inv.SubtotalCents, &inv.DiscountCents, &inv.TotalCents, &inv.PaidCents,
		&inv.Notes, &inv.IssuedAt, &inv.VoidedAt,
		&inv.CreatedByName, &inv.CreatedAt, &inv.UpdatedAt,
	)
	if err != nil {
		return inv, err
	}
	inv.BalanceCents = maxInt64(0, inv.TotalCents-inv.PaidCents)
	inv.Items = []invoiceItemDTO{}
	inv.Payments = []paymentDTO{}
	if err := loadInvoiceChildrenTx(ctx, tx, &inv); err != nil {
		return inv, err
	}
	return inv, nil
}

func loadInvoiceChildrenTx(ctx context.Context, tx pgx.Tx, inv *invoiceDTO) error {
	itemRows, err := tx.Query(ctx, `
		SELECT id, invoice_id, service_catalog_id, category, description, quantity, unit_price_cents, line_total_cents, created_at
		FROM invoice_items
		WHERE invoice_id = $1
		ORDER BY created_at ASC
	`, inv.ID)
	if err != nil {
		return err
	}
	for itemRows.Next() {
		var it invoiceItemDTO
		if err := itemRows.Scan(
			&it.ID, &it.InvoiceID, &it.ServiceCatalogID, &it.Category, &it.Description,
			&it.Quantity, &it.UnitPriceCents, &it.LineTotalCents, &it.CreatedAt,
		); err != nil {
			itemRows.Close()
			return err
		}
		inv.Items = append(inv.Items, it)
	}
	itemRows.Close()
	if err := itemRows.Err(); err != nil {
		return err
	}

	payRows, err := tx.Query(ctx, `
		SELECT
			p.id, p.invoice_id, p.receipt_number, p.amount_cents, p.method, p.reference, p.notes,
			p.received_by_user_id, COALESCE(u.full_name, ''), p.paid_at
		FROM payments p
		LEFT JOIN users u ON u.id = p.received_by_user_id
		WHERE p.invoice_id = $1
		ORDER BY p.paid_at DESC
	`, inv.ID)
	if err != nil {
		return err
	}
	for payRows.Next() {
		var p paymentDTO
		if err := payRows.Scan(
			&p.ID, &p.InvoiceID, &p.ReceiptNumber, &p.AmountCents, &p.Method, &p.Reference, &p.Notes,
			&p.ReceivedByUserID, &p.ReceivedByName, &p.PaidAt,
		); err != nil {
			payRows.Close()
			return err
		}
		inv.Payments = append(inv.Payments, p)
	}
	payRows.Close()
	return payRows.Err()
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func (s *Server) handleStaffListHMOClaims(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())

	claims := make([]invoiceDTO, 0)
	var totalClaimedCents int64
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `
			SELECT
				inv.id, inv.hospital_id, inv.hospital_patient_id,
				hp.full_name, hp.mrn,
				inv.encounter_id, inv.appointment_id,
				inv.invoice_number, inv.status, inv.currency,
				inv.subtotal_cents, inv.discount_cents, inv.total_cents, inv.paid_cents,
				inv.payer_type, inv.hmo_provider, inv.hmo_member_id, inv.hmo_covered_cents,
				inv.notes, inv.issued_at, inv.voided_at,
				COALESCE(u.full_name, ''), inv.created_at, inv.updated_at
			FROM invoices inv
			JOIN hospital_patients hp ON hp.id = inv.hospital_patient_id
			LEFT JOIN users u ON u.id = inv.created_by_user_id
			WHERE inv.payer_type = 'hmo' AND inv.status <> 'void'
			ORDER BY inv.created_at DESC
			LIMIT 200
		`)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var inv invoiceDTO
			if err := rows.Scan(
				&inv.ID, &inv.HospitalID, &inv.HospitalPatientID,
				&inv.PatientName, &inv.PatientMRN,
				&inv.EncounterID, &inv.AppointmentID,
				&inv.InvoiceNumber, &inv.Status, &inv.Currency,
				&inv.SubtotalCents, &inv.DiscountCents, &inv.TotalCents, &inv.PaidCents,
				&inv.PayerType, &inv.HMOProvider, &inv.HMOMemberID, &inv.HMOCoveredCents,
				&inv.Notes, &inv.IssuedAt, &inv.VoidedAt,
				&inv.CreatedByName, &inv.CreatedAt, &inv.UpdatedAt,
			); err != nil {
				return err
			}
			inv.BalanceCents = maxInt64(0, inv.TotalCents-inv.PaidCents)
			inv.Items = []invoiceItemDTO{}
			inv.Payments = []paymentDTO{}
			totalClaimedCents += inv.HMOCoveredCents
			claims = append(claims, inv)
		}
		return rows.Err()
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "db_error", "failed to load HMO claims", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"claims":              claims,
		"total_claimed_cents": totalClaimedCents,
	})
}
