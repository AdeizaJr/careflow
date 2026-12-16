package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"hospital-app/backend/internal/audit"
	"hospital-app/backend/internal/auth"
)

// ---------------------------------------------------------------------------
// Hospital Departments Management
// ---------------------------------------------------------------------------

type departmentDTO struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Server) handleAdminListDepartments(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())

	rows, err := s.db.Pool.Query(r.Context(), `
		SELECT id, name, is_active, created_at
		FROM departments
		WHERE hospital_id = $1
		ORDER BY is_active DESC, name ASC
	`, hospitalID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load departments.", nil)
		return
	}
	defer rows.Close()

	list := make([]departmentDTO, 0)
	for rows.Next() {
		var d departmentDTO
		if err := rows.Scan(&d.ID, &d.Name, &d.IsActive, &d.CreatedAt); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to scan departments.", nil)
			return
		}
		list = append(list, d)
	}
	writeJSON(w, http.StatusOK, map[string]any{"departments": list})
}

type createDepartmentRequest struct {
	Name string `json:"name"`
}

func (s *Server) handleAdminCreateDepartment(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	var req createDepartmentRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if len(req.Name) < 2 {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Department name must be at least 2 characters.", nil)
		return
	}

	var dept departmentDTO
	err := s.db.Pool.QueryRow(r.Context(), `
		INSERT INTO departments (hospital_id, name)
		VALUES ($1, $2)
		RETURNING id, name, is_active, created_at
	`, hospitalID, req.Name).Scan(&dept.ID, &dept.Name, &dept.IsActive, &dept.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeAPIError(w, http.StatusConflict, "DEPARTMENT_EXISTS", "A department with that name already exists.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create department.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "department.create",
		ResourceType: "department",
		ResourceID:   dept.ID.String(),
	})

	writeJSON(w, http.StatusCreated, map[string]any{"department": dept})
}

type updateDepartmentRequest struct {
	Name     *string `json:"name"`
	IsActive *bool   `json:"is_active"`
}

func (s *Server) handleAdminUpdateDepartment(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	deptID, err := uuid.Parse(chi.URLParam(r, "departmentId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid department identifier.", nil)
		return
	}

	var req updateDepartmentRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}

	var dept departmentDTO
	err = s.db.Pool.QueryRow(r.Context(), `
		UPDATE departments
		SET name = COALESCE(NULLIF($3, ''), name),
		    is_active = COALESCE($4, is_active)
		WHERE id = $1 AND hospital_id = $2
		RETURNING id, name, is_active, created_at
	`, deptID, hospitalID, derefTrim(req.Name), req.IsActive).Scan(&dept.ID, &dept.Name, &dept.IsActive, &dept.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Department not found.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update department.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "department.update",
		ResourceType: "department",
		ResourceID:   dept.ID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{"department": dept})
}

// ---------------------------------------------------------------------------
// Hospital Staff Roster & Role Management
// ---------------------------------------------------------------------------

type staffMemberDTO struct {
	MembershipID   uuid.UUID  `json:"membership_id"`
	UserID         uuid.UUID  `json:"user_id"`
	FullName       string     `json:"full_name"`
	Email          string     `json:"email"`
	Phone          string     `json:"phone"`
	Role           string     `json:"role"`
	DepartmentID   *uuid.UUID `json:"department_id,omitempty"`
	DepartmentName string     `json:"department_name"`
	LicenseNumber  string     `json:"license_number"`
	IsActive       bool       `json:"is_active"`
	CreatedAt      time.Time  `json:"created_at"`
}

func (s *Server) handleAdminListStaff(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())

	rows, err := s.db.Pool.Query(r.Context(), `
		SELECT
			m.id, u.id, u.full_name, u.email, COALESCE(u.phone, ''),
			m.role, m.department_id, COALESCE(d.name, ''),
			m.license_number, m.is_active, m.created_at
		FROM hospital_memberships m
		JOIN users u ON u.id = m.user_id
		LEFT JOIN departments d ON d.id = m.department_id
		WHERE m.hospital_id = $1
		ORDER BY m.is_active DESC, u.full_name ASC, m.role ASC
	`, hospitalID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load staff list.", nil)
		return
	}
	defer rows.Close()

	staff := make([]staffMemberDTO, 0)
	for rows.Next() {
		var m staffMemberDTO
		if err := rows.Scan(
			&m.MembershipID, &m.UserID, &m.FullName, &m.Email, &m.Phone,
			&m.Role, &m.DepartmentID, &m.DepartmentName,
			&m.LicenseNumber, &m.IsActive, &m.CreatedAt,
		); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read staff list.", nil)
			return
		}
		staff = append(staff, m)
	}

	writeJSON(w, http.StatusOK, map[string]any{"staff": staff})
}

type addStaffRequest struct {
	FullName      string  `json:"full_name"`
	Email         string  `json:"email"`
	Phone         string  `json:"phone"`
	Password      string  `json:"password"` // Required only if creating a brand-new user account
	Role          string  `json:"role"`
	DepartmentID  *string `json:"department_id"`
	LicenseNumber string  `json:"license_number"`
}

var allowedStaffRoles = map[string]bool{
	auth.RoleHospitalAdmin: true,
	auth.RoleReceptionist:  true,
	auth.RoleNurse:         true,
	auth.RoleDoctor:        true,
	auth.RoleLabTech:       true,
	auth.RolePharmacist:    true,
}

func (s *Server) handleAdminAddStaff(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	var req addStaffRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}

	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.FullName = strings.TrimSpace(req.FullName)
	req.Phone = strings.TrimSpace(req.Phone)
	req.LicenseNumber = strings.TrimSpace(req.LicenseNumber)

	if !strings.Contains(req.Email, "@") || len(req.Email) < 5 {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "A valid email address is required.", nil)
		return
	}
	if !allowedStaffRoles[req.Role] {
		writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid staff role.", nil)
		return
	}

	var deptID *uuid.UUID
	if req.DepartmentID != nil && *req.DepartmentID != "" {
		parsed, err := uuid.Parse(*req.DepartmentID)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid department_id.", nil)
			return
		}
		var exists bool
		if err := s.db.Pool.QueryRow(r.Context(), `
			SELECT EXISTS(SELECT 1 FROM departments WHERE id = $1 AND hospital_id = $2)
		`, parsed, hospitalID).Scan(&exists); err != nil || !exists {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Department does not belong to this hospital.", nil)
			return
		}
		deptID = &parsed
	}

	tx, err := s.db.Pool.Begin(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to start transaction.", nil)
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	// Find existing user by email, or create a new user account
	var userID uuid.UUID
	var createdNewUser bool
	err = tx.QueryRow(r.Context(), `SELECT id FROM users WHERE email = $1`, req.Email).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		if len(req.FullName) < 2 {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Full name is required for a new staff account.", nil)
			return
		}
		if len(req.Password) < 8 {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Initial password (min 8 chars) is required for a new staff account.", nil)
			return
		}
		pwHash, hashErr := auth.HashPassword(req.Password)
		if hashErr != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", hashErr.Error(), nil)
			return
		}
		var phonePtr *string
		if req.Phone != "" {
			phonePtr = &req.Phone
		}
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO users (email, phone, password_hash, full_name)
			VALUES ($1, $2, $3, $4)
			RETURNING id
		`, req.Email, phonePtr, pwHash, req.FullName).Scan(&userID); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				writeAPIError(w, http.StatusConflict, "ACCOUNT_CONFLICT", "Phone number already belongs to another user.", nil)
				return
			}
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create staff user.", nil)
			return
		}
		createdNewUser = true
	} else if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to look up user.", nil)
		return
	}

	var membershipID uuid.UUID
	err = tx.QueryRow(r.Context(), `
		INSERT INTO hospital_memberships (hospital_id, user_id, role, department_id, license_number, is_active)
		VALUES ($1, $2, $3, $4, $5, TRUE)
		ON CONFLICT (hospital_id, user_id, role)
		DO UPDATE SET department_id = EXCLUDED.department_id,
		              license_number = EXCLUDED.license_number,
		              is_active = TRUE
		RETURNING id
	`, hospitalID, userID, req.Role, deptID, req.LicenseNumber).Scan(&membershipID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to assign staff role.", nil)
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to save staff membership.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "staff.assign",
		ResourceType: "hospital_membership",
		ResourceID:   membershipID.String(),
		Metadata:     map[string]any{"role": req.Role, "new_user": createdNewUser},
	})

	writeJSON(w, http.StatusCreated, map[string]any{
		"membership_id":    membershipID,
		"user_id":          userID,
		"created_new_user": createdNewUser,
	})
}

type updateStaffRequest struct {
	IsActive      *bool   `json:"is_active"`
	DepartmentID  *string `json:"department_id"`
	LicenseNumber *string `json:"license_number"`
}

func (s *Server) handleAdminUpdateStaff(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	hospitalID := auth.HospitalIDFromContext(r.Context())
	roles := auth.HospitalRolesFromContext(r.Context())

	membershipID, err := uuid.Parse(chi.URLParam(r, "membershipId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid membership identifier.", nil)
		return
	}

	var req updateStaffRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid request body.", nil)
		return
	}

	var targetUserID uuid.UUID
	var targetRole string
	err = s.db.Pool.QueryRow(r.Context(), `
		SELECT user_id, role FROM hospital_memberships WHERE id = $1 AND hospital_id = $2
	`, membershipID, hospitalID).Scan(&targetUserID, &targetRole)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Staff membership not found.", nil)
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load membership.", nil)
		return
	}

	// Prevent an admin from accidentally locking themselves out of hospital_admin
	if req.IsActive != nil && !*req.IsActive && targetUserID == actor.UserID && targetRole == auth.RoleHospitalAdmin {
		writeAPIError(w, http.StatusConflict, "SELF_DEACTIVATE_BLOCKED", "You cannot deactivate your own Hospital Admin role.", nil)
		return
	}

	var deptID *uuid.UUID
	if req.DepartmentID != nil && *req.DepartmentID != "" {
		parsed, err := uuid.Parse(*req.DepartmentID)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid department_id.", nil)
			return
		}
		var exists bool
		if err := s.db.Pool.QueryRow(r.Context(), `
			SELECT EXISTS(SELECT 1 FROM departments WHERE id = $1 AND hospital_id = $2)
		`, parsed, hospitalID).Scan(&exists); err != nil || !exists {
			writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Department does not belong to this hospital.", nil)
			return
		}
		deptID = &parsed
	}

	_, err = s.db.Pool.Exec(r.Context(), `
		UPDATE hospital_memberships
		SET is_active = COALESCE($3, is_active),
		    department_id = COALESCE($4, department_id),
		    license_number = COALESCE($5, license_number)
		WHERE id = $1 AND hospital_id = $2
	`, membershipID, hospitalID, req.IsActive, deptID, req.LicenseNumber)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update staff membership.", nil)
		return
	}

	s.audit.Record(r.Context(), r, audit.Entry{
		HospitalID:   &hospitalID,
		ActorUserID:  &actor.UserID,
		ActorRole:    strings.Join(roles, ","),
		Action:       "staff.update",
		ResourceType: "hospital_membership",
		ResourceID:   membershipID.String(),
	})

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------------------------------------------------------------------------
// Hospital Audit Log Viewer (Read-Only)
// ---------------------------------------------------------------------------

type auditLogDTO struct {
	ID           uuid.UUID `json:"id"`
	ActorName    string    `json:"actor_name"`
	ActorRole    string    `json:"actor_role"`
	Action       string    `json:"action"`
	ResourceType string    `json:"resource_type"`
	ResourceID   string    `json:"resource_id"`
	IPAddress    string    `json:"ip_address"`
	CreatedAt    time.Time `json:"created_at"`
}

func (s *Server) handleAdminAuditLogs(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	actionFilter := strings.TrimSpace(r.URL.Query().Get("action"))
	resourceFilter := strings.TrimSpace(r.URL.Query().Get("resource_type"))
	q := strings.TrimSpace(r.URL.Query().Get("q"))

	rows, err := s.db.Pool.Query(r.Context(), `
		SELECT
			a.id, COALESCE(u.full_name, 'System'), a.actor_role,
			a.action, a.resource_type, a.resource_id, a.ip_address, a.created_at
		FROM audit_logs a
		LEFT JOIN users u ON u.id = a.actor_user_id
		WHERE a.hospital_id = $1
		  AND ($2 = '' OR a.action ILIKE $2 || '%')
		  AND ($3 = '' OR a.resource_type = $3)
		  AND (
			$4 = ''
			OR a.action ILIKE '%' || $4 || '%'
			OR COALESCE(u.full_name, '') ILIKE '%' || $4 || '%'
			OR a.resource_id ILIKE '%' || $4 || '%'
		  )
		ORDER BY a.created_at DESC
		LIMIT 200
	`, hospitalID, actionFilter, resourceFilter, q)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load audit logs.", nil)
		return
	}
	defer rows.Close()

	logs := make([]auditLogDTO, 0)
	for rows.Next() {
		var l auditLogDTO
		if err := rows.Scan(&l.ID, &l.ActorName, &l.ActorRole, &l.Action, &l.ResourceType, &l.ResourceID, &l.IPAddress, &l.CreatedAt); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read audit logs.", nil)
			return
		}
		logs = append(logs, l)
	}

	writeJSON(w, http.StatusOK, map[string]any{"audit_logs": logs})
}

func derefTrim(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}
