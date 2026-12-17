package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"careflow/backend/internal/audit"
	"careflow/backend/internal/auth"
)

type registerPatientRequest struct {
	FullName string `json:"full_name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Password string `json:"password"`
}

func (s *Server) handleRegisterPatient(w http.ResponseWriter, r *http.Request) {
	var req registerPatientRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}

	req.FullName = strings.TrimSpace(req.FullName)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Phone = strings.TrimSpace(req.Phone)

	if len(req.FullName) < 2 {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Full name must be at least 2 characters.", nil)
		return
	}
	if !strings.Contains(req.Email, "@") || len(req.Email) < 5 {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Please provide a valid email address.", nil)
		return
	}
	if len(req.Password) < 8 {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Password must be at least 8 characters.", nil)
		return
	}

	passwordHash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	var phonePtr *string
	if req.Phone != "" {
		phonePtr = &req.Phone
	}

	tx, err := s.db.Pool.Begin(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to start registration.", nil)
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	var userID uuid.UUID
	err = tx.QueryRow(r.Context(), `
		INSERT INTO users (email, phone, password_hash, full_name)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, req.Email, phonePtr, passwordHash, req.FullName).Scan(&userID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeAPIError(w, http.StatusConflict, "ACCOUNT_EXISTS", "An account with that email or phone number already exists.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create user account.", nil)
		return
	}

	var patientID uuid.UUID
	err = tx.QueryRow(r.Context(), `
		INSERT INTO patients (user_id)
		VALUES ($1)
		RETURNING id
	`, userID).Scan(&patientID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create patient profile.", nil)
		return
	}

	// Auto-link any walk-in hospital charts registered with the same email
	var linkedCharts int
	_ = tx.QueryRow(r.Context(), `SELECT link_patient_charts_by_email($1, $2)`, patientID, req.Email).Scan(&linkedCharts)

	if err := tx.Commit(r.Context()); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to complete registration.", nil)
		return
	}

	if err := s.sessions.Create(r.Context(), w, r, userID); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "SESSION_ERROR", "Account created, please sign in.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		ActorUserID:  &userID,
		ActorRole:    "patient",
		Action:       "auth.register",
		ResourceType: "patient",
		ResourceID:   patientID.String(),
	})

	writeJSON(w, http.StatusCreated, map[string]any{
		"user": auth.Actor{
			UserID:      userID,
			Email:       req.Email,
			Phone:       phonePtr,
			FullName:    req.FullName,
			PatientID:   &patientID,
			Memberships: []auth.Membership{},
		},
	})
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	TOTPCode string `json:"totp_code"`
}

// Dummy valid Argon2id hash used when email is not found so login timing does not leak account existence.
const dummyArgon2Hash = "$argon2id$v=19$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if req.Email == "" || req.Password == "" {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Email and password are required.", nil)
		return
	}

	var userID uuid.UUID
	var passwordHash string
	var isActive bool
	var totpEnabled bool
	var totpSecret string
	err := s.db.Pool.QueryRow(r.Context(), `
		SELECT id, password_hash, is_active, totp_enabled, totp_secret
		FROM users
		WHERE email = $1
	`, req.Email).Scan(&userID, &passwordHash, &isActive, &totpEnabled, &totpSecret)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			_, _ = auth.VerifyPassword(req.Password, dummyArgon2Hash)
			writeAPIError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to verify credentials.", nil)
		return
	}

	ok, err := auth.VerifyPassword(req.Password, passwordHash)
	if err != nil || !ok || !isActive {
		s.audit.Record(r.Context(), r, audit.Entry{
			ActorUserID:  &userID,
			Action:       "auth.login_failed",
			ResourceType: "user",
			ResourceID:   userID.String(),
		})
		writeAPIError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password.", nil)
		return
	}

	if totpEnabled {
		if strings.TrimSpace(req.TOTPCode) == "" {
			writeAPIError(w, http.StatusUnauthorized, "TOTP_REQUIRED", "Two-factor authentication code is required.", nil)
			return
		}
		if !auth.VerifyTOTPCode(totpSecret, req.TOTPCode, time.Now().UTC()) {
			writeAPIError(w, http.StatusUnauthorized, "INVALID_TOTP", "Invalid two-factor authentication code.", nil)
			return
		}
	}

	if err := s.sessions.Create(r.Context(), w, r, userID); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "SESSION_ERROR", "Unable to create session.", nil)
		return
	}

	// Build actor response with memberships & patient profile
	var actor auth.Actor
	err = s.db.Pool.QueryRow(r.Context(), `
		SELECT u.id, u.email, u.phone, u.full_name, u.is_platform_admin, p.id
		FROM users u
		LEFT JOIN patients p ON p.user_id = u.id
		WHERE u.id = $1
	`, userID).Scan(&actor.UserID, &actor.Email, &actor.Phone, &actor.FullName, &actor.IsPlatformAdmin, &actor.PatientID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load profile.", nil)
		return
	}
	actor.Memberships = make([]auth.Membership, 0)
	rows, err := s.db.Pool.Query(r.Context(), `
		SELECT m.hospital_id, h.name, h.slug, m.role
		FROM hospital_memberships m
		JOIN hospitals h ON h.id = m.hospital_id
		WHERE m.user_id = $1 AND m.is_active = TRUE AND h.status = 'active'
		ORDER BY h.name ASC, m.role ASC
	`, userID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var m auth.Membership
			if scanErr := rows.Scan(&m.HospitalID, &m.HospitalName, &m.HospitalSlug, &m.Role); scanErr == nil {
				actor.Memberships = append(actor.Memberships, m)
			}
		}
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		ActorUserID:  &userID,
		Action:       "auth.login",
		ResourceType: "user",
		ResourceID:   userID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{"user": actor})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	actor, _ := s.sessions.Authenticate(r.Context(), r)
	_ = s.sessions.Revoke(r.Context(), w, r)
	if actor != nil {
		s.audit.Record(r.Context(), r, audit.Entry{
			ActorUserID:  &actor.UserID,
			Action:       "auth.logout",
			ResourceType: "user",
			ResourceID:   actor.UserID.String(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleLogoutAll(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	if err := s.sessions.RevokeAllForUser(r.Context(), w, actor.UserID); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to revoke active sessions.", nil)
		return
	}
	s.audit.Record(r.Context(), r, audit.Entry{
		ActorUserID:  &actor.UserID,
		Action:       "auth.logout_all",
		ResourceType: "user",
		ResourceID:   actor.UserID.String(),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"user": actor})
}
