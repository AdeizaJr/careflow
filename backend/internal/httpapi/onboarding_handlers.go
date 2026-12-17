package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"careflow/backend/internal/audit"
	"careflow/backend/internal/auth"
)

type staffInviteDTO struct {
	ID            uuid.UUID  `json:"id"`
	HospitalID    uuid.UUID  `json:"hospital_id"`
	HospitalName  string     `json:"hospital_name,omitempty"`
	Email         string     `json:"email"`
	FullName      string     `json:"full_name"`
	Role          string     `json:"role"`
	DepartmentID  *uuid.UUID `json:"department_id,omitempty"`
	LicenseNumber string     `json:"license_number"`
	InvitedByName string     `json:"invited_by_name,omitempty"`
	ExpiresAt     time.Time  `json:"expires_at"`
	AcceptedAt    *time.Time `json:"accepted_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

func generateSecureToken() (raw string, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, hashToken(raw), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// ---------------------------------------------------------------------------
// Password Reset (Self-Service)
// ---------------------------------------------------------------------------

func (s *Server) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Email is required.", nil)
		return
	}

	var userID uuid.UUID
	err := s.db.Pool.QueryRow(r.Context(), `
		SELECT id FROM users WHERE email = $1 AND is_active = TRUE
	`, email).Scan(&userID)

	var devResetLink string
	if err == nil {
		raw, tokHash, genErr := generateSecureToken()
		if genErr == nil {
			expiresAt := time.Now().UTC().Add(30 * time.Minute)
			_, _ = s.db.Pool.Exec(r.Context(), `
				INSERT INTO password_reset_tokens (user_id, token_hash, expires_at)
				VALUES ($1, $2, $3)
			`, userID, tokHash, expiresAt)

			s.audit.Record(r.Context(), r, audit.Entry{
				ActorUserID:  &userID,
				Action:       "auth.password_reset_requested",
				ResourceType: "user",
				ResourceID:   userID.String(),
			})

			origin := strings.TrimRight(s.cfg.AppOrigin, "/")
			if origin == "" {
				origin = "http://localhost:5173"
			}
			resetURL := origin + "/reset-password?token=" + raw
			s.mailer.SendAsync(
				email,
				"Reset your CareFlow password",
				"Use this link within 30 minutes to reset your CareFlow password:\n\n"+resetURL,
			)
			if s.cfg.Env != "production" {
				devResetLink = resetURL
			}
		}
	}

	resp := map[string]any{
		"message": "If an account exists for that email, a password reset link has been generated.",
	}
	if devResetLink != "" {
		resp["dev_reset_link"] = devResetLink
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token       string `json:"token"`
		NewPassword string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	req.Token = strings.TrimSpace(req.Token)
	if req.Token == "" || len(req.NewPassword) < 8 {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "A valid token and a password of at least 8 characters are required.", nil)
		return
	}

	pwHash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	tokHash := hashToken(req.Token)
	tx, err := s.db.Pool.Begin(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Failed to start reset transaction.", nil)
		return
	}
	defer tx.Rollback(r.Context())

	var tokenID, userID uuid.UUID
	err = tx.QueryRow(r.Context(), `
		UPDATE password_reset_tokens
		SET used_at = NOW()
		WHERE token_hash = $1
		  AND used_at IS NULL
		  AND expires_at > NOW()
		RETURNING id, user_id
	`, tokHash).Scan(&tokenID, &userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusBadRequest, "INVALID_TOKEN", "This password reset link is invalid or has expired.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Failed to verify reset token.", nil)
		return
	}

	if _, err := tx.Exec(r.Context(), `
		UPDATE users SET password_hash = $2, updated_at = NOW() WHERE id = $1
	`, userID, pwHash); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Failed to update password.", nil)
		return
	}

	// Revoke all existing sessions on password reset
	_, _ = tx.Exec(r.Context(), `DELETE FROM user_sessions WHERE user_id = $1`, userID)

	if err := tx.Commit(r.Context()); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Failed to finalize password reset.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		ActorUserID:  &userID,
		Action:       "auth.password_reset_completed",
		ResourceType: "user",
		ResourceID:   userID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"message": "Your password has been updated. You can now sign in.",
	})
}

// ---------------------------------------------------------------------------
// Staff Invitations (Hospital Admin Onboarding Links)
// ---------------------------------------------------------------------------

var validStaffRoles = map[string]bool{
	auth.RoleHospitalAdmin: true,
	auth.RoleReceptionist:  true,
	auth.RoleNurse:         true,
	auth.RoleDoctor:        true,
	auth.RoleLabTech:       true,
	auth.RolePharmacist:    true,
}

func (s *Server) handleAdminListStaffInvites(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())

	invites := make([]staffInviteDTO, 0)
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `
			SELECT
				si.id, si.hospital_id, si.email, si.full_name, si.role,
				si.department_id, si.license_number, COALESCE(u.full_name, ''),
				si.expires_at, si.accepted_at, si.created_at
			FROM staff_invitations si
			LEFT JOIN users u ON u.id = si.invited_by_user_id
			ORDER BY si.created_at DESC
			LIMIT 50
		`)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var inv staffInviteDTO
			if err := rows.Scan(
				&inv.ID, &inv.HospitalID, &inv.Email, &inv.FullName, &inv.Role,
				&inv.DepartmentID, &inv.LicenseNumber, &inv.InvitedByName,
				&inv.ExpiresAt, &inv.AcceptedAt, &inv.CreatedAt,
			); err != nil {
				return err
			}
			invites = append(invites, inv)
		}
		return rows.Err()
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Failed to load staff invitations.", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"invites": invites})
}

func (s *Server) handleAdminCreateStaffInvite(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	actor := auth.ActorFromContext(r.Context())

	var req struct {
		Email         string     `json:"email"`
		FullName      string     `json:"full_name"`
		Role          string     `json:"role"`
		DepartmentID  *uuid.UUID `json:"department_id"`
		LicenseNumber string     `json:"license_number"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.FullName = strings.TrimSpace(req.FullName)
	req.Role = strings.TrimSpace(req.Role)
	req.LicenseNumber = strings.TrimSpace(req.LicenseNumber)

	if req.Email == "" || req.FullName == "" {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Email and full name are required.", nil)
		return
	}
	if !validStaffRoles[req.Role] {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid staff role.", nil)
		return
	}

	rawToken, tokHash, err := generateSecureToken()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to generate invite token.", nil)
		return
	}
	expiresAt := time.Now().UTC().Add(7 * 24 * time.Hour)

	var inv staffInviteDTO
	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), `
			INSERT INTO staff_invitations (
				hospital_id, email, full_name, role, department_id, license_number,
				token_hash, invited_by_user_id, expires_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			RETURNING id, hospital_id, email, full_name, role, department_id, license_number, expires_at, accepted_at, created_at
		`, hospitalID, req.Email, req.FullName, req.Role, req.DepartmentID, req.LicenseNumber, tokHash, actor.UserID, expiresAt).Scan(
			&inv.ID, &inv.HospitalID, &inv.Email, &inv.FullName, &inv.Role,
			&inv.DepartmentID, &inv.LicenseNumber, &inv.ExpiresAt, &inv.AcceptedAt, &inv.CreatedAt,
		)
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create staff invitation.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		Action:       "staff.invite_created",
		ResourceType: "staff_invitation",
		ResourceID:   inv.ID.String(),
		Metadata:     map[string]any{"role": inv.Role},
	})

	origin := strings.TrimRight(s.cfg.AppOrigin, "/")
	if origin == "" {
		origin = "http://localhost:5173"
	}
	inviteURL := origin + "/accept-invite?token=" + rawToken
	s.mailer.SendAsync(
		req.Email,
		"You're invited to join CareFlow",
		"Hello "+req.FullName+",\n\nYou have been invited as "+strings.ReplaceAll(req.Role, "_", " ")+".\nAccept your invitation here:\n\n"+inviteURL,
	)

	writeJSON(w, http.StatusCreated, map[string]any{
		"invite":     inv,
		"invite_url": inviteURL,
	})
}

func (s *Server) handleAdminRevokeStaffInvite(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	actor := auth.ActorFromContext(r.Context())
	inviteID, err := uuid.Parse(chi.URLParam(r, "inviteId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid invite id.", nil)
		return
	}

	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `
			DELETE FROM staff_invitations
			WHERE id = $1 AND accepted_at IS NULL
		`, inviteID)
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
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Pending invitation not found.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Failed to revoke invitation.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		Action:       "staff.invite_revoked",
		ResourceType: "staff_invitation",
		ResourceID:   inviteID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleLookupStaffInvite(w http.ResponseWriter, r *http.Request) {
	rawToken := strings.TrimSpace(chi.URLParam(r, "token"))
	if rawToken == "" {
		writeAPIError(w, http.StatusBadRequest, "INVALID_TOKEN", "Invite token is required.", nil)
		return
	}

	var inv staffInviteDTO
	err := s.db.Pool.QueryRow(r.Context(), `
		SELECT id, hospital_id, hospital_name, email, full_name, role, department_id, license_number, expires_at
		FROM lookup_staff_invite_by_token_hash($1)
	`, hashToken(rawToken)).Scan(
		&inv.ID, &inv.HospitalID, &inv.HospitalName, &inv.Email, &inv.FullName,
		&inv.Role, &inv.DepartmentID, &inv.LicenseNumber, &inv.ExpiresAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "INVALID_INVITE", "This staff invitation link is invalid or has expired.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Failed to verify invitation.", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"invite": inv})
}

func (s *Server) handleAcceptStaffInvite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
		Phone    string `json:"phone"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	req.Token = strings.TrimSpace(req.Token)
	req.Phone = strings.TrimSpace(req.Phone)
	if req.Token == "" {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invite token is required.", nil)
		return
	}

	tx, err := s.db.Pool.Begin(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Failed to start onboarding transaction.", nil)
		return
	}
	defer tx.Rollback(r.Context())

	var inv struct {
		id            uuid.UUID
		hospitalID    uuid.UUID
		email         string
		fullName      string
		role          string
		departmentID  *uuid.UUID
		licenseNumber string
	}
	err = tx.QueryRow(r.Context(), `
		SELECT id, hospital_id, email, full_name, role, department_id, license_number
		FROM accept_staff_invite_by_token_hash($1)
	`, hashToken(req.Token)).Scan(
		&inv.id, &inv.hospitalID, &inv.email, &inv.fullName,
		&inv.role, &inv.departmentID, &inv.licenseNumber,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusBadRequest, "INVALID_INVITE", "This staff invitation link is invalid or has expired.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Failed to process invitation.", nil)
		return
	}

	var userID uuid.UUID
	err = tx.QueryRow(r.Context(), `SELECT id FROM users WHERE email = $1`, inv.email).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		if len(req.Password) < 8 {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Password must be at least 8 characters.", nil)
			return
		}
		pwHash, hashErr := auth.HashPassword(req.Password)
		if hashErr != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", hashErr.Error(), nil)
			return
		}
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO users (email, phone, password_hash, full_name, is_active)
			VALUES ($1, NULLIF($2, ''), $3, $4, TRUE)
			RETURNING id
		`, inv.email, req.Phone, pwHash, inv.fullName).Scan(&userID); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Failed to create staff user.", nil)
			return
		}
	} else if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Failed to check user account.", nil)
		return
	}

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO hospital_memberships (hospital_id, user_id, role, department_id, license_number, is_active)
		VALUES ($1, $2, $3, $4, $5, TRUE)
		ON CONFLICT (hospital_id, user_id, role) DO UPDATE
		SET department_id = COALESCE(EXCLUDED.department_id, hospital_memberships.department_id),
		    license_number = CASE WHEN EXCLUDED.license_number <> '' THEN EXCLUDED.license_number ELSE hospital_memberships.license_number END,
		    is_active = TRUE
	`, inv.hospitalID, userID, inv.role, inv.departmentID, inv.licenseNumber); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Failed to assign hospital membership.", nil)
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Failed to finalize onboarding.", nil)
		return
	}

	if err := s.sessions.Create(r.Context(), w, r, userID); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "SESSION_ERROR", "Account created, please sign in.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &inv.hospitalID,
		ActorUserID:  &userID,
		ActorRole:    inv.role,
		Action:       "staff.invite_accepted",
		ResourceType: "staff_invitation",
		ResourceID:   inv.id.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"hospital_id": inv.hospitalID,
		"role":        inv.role,
	})
}

// ---------------------------------------------------------------------------
// Two-Factor Authentication (TOTP)
// ---------------------------------------------------------------------------

func (s *Server) handle2FASetup(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to generate 2FA secret.", nil)
		return
	}
	if _, err := s.db.Pool.Exec(r.Context(), `
		UPDATE users SET totp_secret = $2, totp_enabled = FALSE, updated_at = NOW() WHERE id = $1
	`, actor.UserID, secret); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Unable to save 2FA setup.", nil)
		return
	}
	uri := auth.BuildOTPAuthURI("CareFlow", actor.Email, secret)
	writeJSON(w, http.StatusOK, map[string]any{
		"secret":      secret,
		"otpauth_uri": uri,
	})
}

func (s *Server) handle2FAEnable(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	var req struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	var secret string
	if err := s.db.Pool.QueryRow(r.Context(), `SELECT totp_secret FROM users WHERE id = $1`, actor.UserID).Scan(&secret); err != nil || secret == "" {
		writeAPIError(w, http.StatusBadRequest, "SETUP_REQUIRED", "Run 2FA setup first.", nil)
		return
	}
	if !auth.VerifyTOTPCode(secret, req.Code, time.Now().UTC()) {
		writeAPIError(w, http.StatusBadRequest, "INVALID_TOTP", "Invalid authenticator code.", nil)
		return
	}
	if _, err := s.db.Pool.Exec(r.Context(), `UPDATE users SET totp_enabled = TRUE, updated_at = NOW() WHERE id = $1`, actor.UserID); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Unable to enable 2FA.", nil)
		return
	}
	s.audit.Record(r.Context(), r, audit.Entry{
		ActorUserID:  &actor.UserID,
		Action:       "auth.2fa_enabled",
		ResourceType: "user",
		ResourceID:   actor.UserID.String(),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handle2FADisable(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	if _, err := s.db.Pool.Exec(r.Context(), `
		UPDATE users SET totp_enabled = FALSE, totp_secret = '', updated_at = NOW() WHERE id = $1
	`, actor.UserID); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Unable to disable 2FA.", nil)
		return
	}
	s.audit.Record(r.Context(), r, audit.Entry{
		ActorUserID:  &actor.UserID,
		Action:       "auth.2fa_disabled",
		ResourceType: "user",
		ResourceID:   actor.UserID.String(),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
