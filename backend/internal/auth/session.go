package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hospital-app/backend/internal/database"
)

const SessionCookieName = "hospital_app_session"

var ErrUnauthenticated = errors.New("unauthenticated")

type Membership struct {
	HospitalID   uuid.UUID `json:"hospital_id"`
	HospitalName string    `json:"hospital_name"`
	HospitalSlug string    `json:"hospital_slug"`
	Role         string    `json:"role"`
}

type Actor struct {
	UserID          uuid.UUID    `json:"id"`
	Email           string       `json:"email"`
	Phone           *string      `json:"phone,omitempty"`
	FullName        string       `json:"full_name"`
	IsPlatformAdmin bool         `json:"is_platform_admin"`
	PatientID       *uuid.UUID   `json:"patient_id,omitempty"`
	Memberships     []Membership `json:"memberships"`
}

type SessionManager struct {
	db           *database.DB
	ttl          time.Duration
	cookieSecure bool
}

func NewSessionManager(db *database.DB, ttl time.Duration, cookieSecure bool) *SessionManager {
	return &SessionManager{
		db:           db,
		ttl:          ttl,
		cookieSecure: cookieSecure,
	}
}

func hashToken(rawToken string) []byte {
	sum := sha256.Sum256([]byte(rawToken))
	return sum[:]
}

// Create generates a 256-bit opaque token, stores its SHA-256 hash in PostgreSQL,
// and attaches an HttpOnly, SameSite=Lax cookie to the response.
func (s *SessionManager) Create(ctx context.Context, w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return fmt.Errorf("generate session token: %w", err)
	}
	rawToken := base64.RawURLEncoding.EncodeToString(rawBytes)
	tokenHash := hashToken(rawToken)
	expiresAt := time.Now().UTC().Add(s.ttl)

	_, err := s.db.Pool.Exec(ctx, `
		INSERT INTO user_sessions (token_hash, user_id, ip_address, user_agent, expires_at)
		VALUES ($1, $2, $3, $4, $5)
	`, tokenHash, userID, clientIP(r), truncate(r.UserAgent(), 255), expiresAt)
	if err != nil {
		return fmt.Errorf("insert session: %w", err)
	}

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(s.ttl.Seconds()),
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

// Revoke marks the current session revoked in PostgreSQL and expires the cookie.
func (s *SessionManager) Revoke(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	if cookie, err := r.Cookie(SessionCookieName); err == nil && cookie.Value != "" {
		_, _ = s.db.Pool.Exec(ctx, `
			UPDATE user_sessions
			SET revoked_at = NOW()
			WHERE token_hash = $1 AND revoked_at IS NULL
		`, hashToken(cookie.Value))
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

// RevokeAllForUser revokes every active session belonging to userID (e.g. lost device / password reset).
func (s *SessionManager) RevokeAllForUser(ctx context.Context, w http.ResponseWriter, userID uuid.UUID) error {
	if _, err := s.db.Pool.Exec(ctx, `
		UPDATE user_sessions
		SET revoked_at = NOW()
		WHERE user_id = $1 AND revoked_at IS NULL
	`, userID); err != nil {
		return fmt.Errorf("revoke all user sessions: %w", err)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

// Authenticate validates the session cookie and loads the actor, patient ID, and hospital memberships.
func (s *SessionManager) Authenticate(ctx context.Context, r *http.Request) (*Actor, error) {
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || cookie.Value == "" {
		return nil, ErrUnauthenticated
	}

	var actor Actor
	err = s.db.Pool.QueryRow(ctx, `
		SELECT u.id, u.email, u.phone, u.full_name, u.is_platform_admin, p.id
		FROM user_sessions s
		JOIN users u ON u.id = s.user_id
		LEFT JOIN patients p ON p.user_id = u.id
		WHERE s.token_hash = $1
		  AND s.revoked_at IS NULL
		  AND s.expires_at > NOW()
		  AND u.is_active = TRUE
	`, hashToken(cookie.Value)).Scan(
		&actor.UserID,
		&actor.Email,
		&actor.Phone,
		&actor.FullName,
		&actor.IsPlatformAdmin,
		&actor.PatientID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUnauthenticated
		}
		return nil, fmt.Errorf("lookup session: %w", err)
	}

	rows, err := s.db.Pool.Query(ctx, `
		SELECT m.hospital_id, h.name, h.slug, m.role
		FROM hospital_memberships m
		JOIN hospitals h ON h.id = m.hospital_id
		WHERE m.user_id = $1
		  AND m.is_active = TRUE
		  AND h.status = 'active'
		ORDER BY h.name ASC, m.role ASC
	`, actor.UserID)
	if err != nil {
		return nil, fmt.Errorf("load memberships: %w", err)
	}
	defer rows.Close()

	actor.Memberships = make([]Membership, 0)
	for rows.Next() {
		var m Membership
		if err := rows.Scan(&m.HospitalID, &m.HospitalName, &m.HospitalSlug, &m.Role); err != nil {
			return nil, fmt.Errorf("scan membership: %w", err)
		}
		actor.Memberships = append(actor.Memberships, m)
	}
	return &actor, nil
}

func (a *Actor) RolesInHospital(hospitalID uuid.UUID) []string {
	var roles []string
	for _, m := range a.Memberships {
		if m.HospitalID == hospitalID {
			roles = append(roles, m.Role)
		}
	}
	return roles
}

func clientIP(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		// Use the left-most client IP before any proxy hops
		if comma := strings.IndexByte(fwd, ','); comma >= 0 {
			fwd = fwd[:comma]
		}
		if trimmed := strings.TrimSpace(fwd); trimmed != "" {
			return truncate(trimmed, 128)
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil && host != "" {
		return truncate(host, 128)
	}
	return truncate(r.RemoteAddr, 128)
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
