package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"careflow/backend/internal/auth"
)

type notificationDTO struct {
	ID        uuid.UUID  `json:"id"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	LinkPath  string     `json:"link_path"`
	ReadAt    *time.Time `json:"read_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

func (s *Server) notifyStaff(
	ctx context.Context,
	hospitalID, recipientUserID uuid.UUID,
	kind, title, body, linkPath string,
) {
	if hospitalID == uuid.Nil || recipientUserID == uuid.Nil {
		return
	}
	if _, err := s.db.Pool.Exec(ctx, `
		SELECT create_staff_notification($1, $2, $3, $4, $5, $6)
	`, hospitalID, recipientUserID, kind, title, body, linkPath); err != nil {
		slog.Warn("notify_staff failed", "hospital_id", hospitalID, "recipient_user_id", recipientUserID, "err", err)
	}
}

func (s *Server) notifyPatient(
	ctx context.Context,
	hospitalID uuid.UUID,
	hospitalPatientID uuid.UUID,
	kind, title, body, linkPath string,
) {
	if hospitalID == uuid.Nil || hospitalPatientID == uuid.Nil {
		return
	}
	var patientID *uuid.UUID
	_ = s.db.WithStaffTx(ctx, hospitalID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT patient_id FROM hospital_patients WHERE id = $1`, hospitalPatientID).Scan(&patientID)
	})
	if patientID == nil || *patientID == uuid.Nil {
		return
	}
	if _, err := s.db.Pool.Exec(ctx, `
		SELECT create_patient_notification($1, $2, $3, $4, $5, $6)
	`, hospitalID, *patientID, kind, title, body, linkPath); err != nil {
		slog.Warn("notify_patient failed", "hospital_id", hospitalID, "patient_id", *patientID, "err", err)
	}
}

func (s *Server) notifyHospitalRole(
	ctx context.Context,
	hospitalID uuid.UUID,
	role, kind, title, body, linkPath string,
) {
	if hospitalID == uuid.Nil || role == "" {
		return
	}
	rows, err := s.db.Pool.Query(ctx, `
		SELECT user_id
		FROM hospital_memberships
		WHERE hospital_id = $1 AND role = $2 AND is_active = TRUE
	`, hospitalID, role)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var uid uuid.UUID
		if rows.Scan(&uid) == nil {
			s.notifyStaff(ctx, hospitalID, uid, kind, title, body, linkPath)
		}
	}
}

func (s *Server) handleStaffListNotifications(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	actor := auth.ActorFromContext(r.Context())

	items := make([]notificationDTO, 0)
	var unreadCount int
	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `
			SELECT COUNT(*)
			FROM notifications
			WHERE recipient_user_id = $1 AND read_at IS NULL
		`, actor.UserID).Scan(&unreadCount); err != nil {
			return err
		}

		rows, err := tx.Query(r.Context(), `
			SELECT id, kind, title, body, link_path, read_at, created_at
			FROM notifications
			WHERE recipient_user_id = $1
			ORDER BY (read_at IS NOT NULL) ASC, created_at DESC
			LIMIT 25
		`, actor.UserID)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var n notificationDTO
			if err := rows.Scan(&n.ID, &n.Kind, &n.Title, &n.Body, &n.LinkPath, &n.ReadAt, &n.CreatedAt); err != nil {
				return err
			}
			items = append(items, n)
		}
		return rows.Err()
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Unable to load notifications.", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"notifications": items,
		"unread_count":  unreadCount,
	})
}

func (s *Server) handleStaffMarkNotificationRead(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	actor := auth.ActorFromContext(r.Context())
	notifID, err := uuid.Parse(chi.URLParam(r, "notificationId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid notification id.", nil)
		return
	}

	err = s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(r.Context(), `
			UPDATE notifications
			SET read_at = COALESCE(read_at, NOW())
			WHERE id = $1 AND recipient_user_id = $2
		`, notifID, actor.UserID)
		return execErr
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Unable to update notification.", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleStaffMarkAllNotificationsRead(w http.ResponseWriter, r *http.Request) {
	hospitalID := auth.HospitalIDFromContext(r.Context())
	actor := auth.ActorFromContext(r.Context())

	err := s.db.WithStaffTx(r.Context(), hospitalID, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(r.Context(), `
			UPDATE notifications
			SET read_at = NOW()
			WHERE recipient_user_id = $1 AND read_at IS NULL
		`, actor.UserID)
		return execErr
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Unable to mark notifications read.", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handlePatientListNotifications(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	if actor.PatientID == nil {
		writeJSON(w, http.StatusOK, map[string]any{"notifications": []notificationDTO{}, "unread_count": 0})
		return
	}

	items := make([]notificationDTO, 0)
	var unreadCount int
	err := s.db.WithPatientTx(r.Context(), *actor.PatientID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `
			SELECT COUNT(*) FROM notifications WHERE recipient_patient_id = $1 AND read_at IS NULL
		`, *actor.PatientID).Scan(&unreadCount); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), `
			SELECT id, kind, title, body, link_path, read_at, created_at
			FROM notifications
			WHERE recipient_patient_id = $1
			ORDER BY (read_at IS NOT NULL) ASC, created_at DESC
			LIMIT 25
		`, *actor.PatientID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var n notificationDTO
			if err := rows.Scan(&n.ID, &n.Kind, &n.Title, &n.Body, &n.LinkPath, &n.ReadAt, &n.CreatedAt); err != nil {
				return err
			}
			items = append(items, n)
		}
		return rows.Err()
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Unable to load patient notifications.", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"notifications": items,
		"unread_count":  unreadCount,
	})
}

func (s *Server) handlePatientMarkNotificationRead(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	if actor.PatientID == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	notifID, err := uuid.Parse(chi.URLParam(r, "notificationId"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_ID", "Invalid notification id.", nil)
		return
	}
	err = s.db.WithPatientTx(r.Context(), *actor.PatientID, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(r.Context(), `
			UPDATE notifications SET read_at = COALESCE(read_at, NOW())
			WHERE id = $1 AND recipient_patient_id = $2
		`, notifID, *actor.PatientID)
		return execErr
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Unable to update notification.", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handlePatientMarkAllNotificationsRead(w http.ResponseWriter, r *http.Request) {
	actor := auth.ActorFromContext(r.Context())
	if actor.PatientID == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	err := s.db.WithPatientTx(r.Context(), *actor.PatientID, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(r.Context(), `
			UPDATE notifications SET read_at = NOW()
			WHERE recipient_patient_id = $1 AND read_at IS NULL
		`, *actor.PatientID)
		return execErr
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "DB_ERROR", "Unable to mark notifications read.", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
