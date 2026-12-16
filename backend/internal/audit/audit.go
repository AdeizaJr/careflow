package audit

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"hospital-app/backend/internal/database"
)

type Entry struct {
	HospitalID   *uuid.UUID
	ActorUserID  *uuid.UUID
	ActorRole    string
	Action       string
	ResourceType string
	ResourceID   string
	Metadata     map[string]any // Strictly non-PHI metadata only
}

type Logger struct {
	db *database.DB
}

func NewLogger(db *database.DB) *Logger {
	return &Logger{db: db}
}

// Record appends an immutable audit event to audit_logs.
func (l *Logger) Record(ctx context.Context, r *http.Request, e Entry) {
	if l == nil || l.db == nil {
		return
	}
	meta := e.Metadata
	if meta == nil {
		meta = map[string]any{}
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		metaJSON = []byte("{}")
	}

	var ip, ua string
	if r != nil {
		if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
			if comma := strings.IndexByte(fwd, ','); comma >= 0 {
				fwd = fwd[:comma]
			}
			ip = strings.TrimSpace(fwd)
		}
		if ip == "" {
			if host, _, splitErr := net.SplitHostPort(r.RemoteAddr); splitErr == nil && host != "" {
				ip = host
			} else {
				ip = r.RemoteAddr
			}
		}
		if len(ip) > 128 {
			ip = ip[:128]
		}
		ua = r.UserAgent()
		if len(ua) > 255 {
			ua = ua[:255]
		}
	}

	_, err = l.db.Pool.Exec(ctx, `
		INSERT INTO audit_logs (
			hospital_id, actor_user_id, actor_role, action,
			resource_type, resource_id, ip_address, user_agent, metadata
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, e.HospitalID, e.ActorUserID, e.ActorRole, e.Action, e.ResourceType, e.ResourceID, ip, ua, metaJSON)
	if err != nil {
		slog.Error("failed to persist audit log", "action", e.Action, "resource_type", e.ResourceType, "err", err)
	}
}
