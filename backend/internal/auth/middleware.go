package auth

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type ctxKey string

const (
	actorCtxKey      ctxKey = "actor"
	hospitalIDCtxKey ctxKey = "hospital_id"
	rolesCtxKey      ctxKey = "hospital_roles"
)

func ActorFromContext(ctx context.Context) *Actor {
	actor, _ := ctx.Value(actorCtxKey).(*Actor)
	return actor
}

func HospitalIDFromContext(ctx context.Context) uuid.UUID {
	id, _ := ctx.Value(hospitalIDCtxKey).(uuid.UUID)
	return id
}

func HospitalRolesFromContext(ctx context.Context) []string {
	roles, _ := ctx.Value(rolesCtxKey).([]string)
	return roles
}

// RequireAuth verifies the session cookie and attaches the authenticated Actor to the context.
func RequireAuth(sessions *SessionManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, err := sessions.Authenticate(r.Context(), r)
			if err != nil {
				writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Authentication required.")
				return
			}
			ctx := context.WithValue(r.Context(), actorCtxKey, actor)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequirePlatformAdmin restricts access to global platform administrators.
func RequirePlatformAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor := ActorFromContext(r.Context())
		if actor == nil || !actor.IsPlatformAdmin {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "Platform administrator access required.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireHospitalMembership parses {hospitalId}, confirms the user holds an active role
// in that hospital, and stores hospitalId + roles in context.
func RequireHospitalMembership(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor := ActorFromContext(r.Context())
		if actor == nil {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Authentication required.")
			return
		}
		rawID := chi.URLParam(r, "hospitalId")
		hospitalID, err := uuid.Parse(rawID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_HOSPITAL_ID", "Invalid hospital identifier.")
			return
		}
		roles := actor.RolesInHospital(hospitalID)
		if len(roles) == 0 {
			writeError(w, http.StatusForbidden, "TENANT_ACCESS_DENIED", "You do not have access to this hospital.")
			return
		}
		ctx := context.WithValue(r.Context(), hospitalIDCtxKey, hospitalID)
		ctx = context.WithValue(ctx, rolesCtxKey, roles)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequirePermission enforces a specific RBAC capability within the active hospital context.
func RequirePermission(perm Permission) func(http.Handler) http.Handler {
	return RequireAnyPermission(perm)
}

// RequireAnyPermission allows access if the caller holds at least one of the listed permissions.
func RequireAnyPermission(perms ...Permission) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			roles := HospitalRolesFromContext(r.Context())
			for _, perm := range perms {
				if HasPermission(roles, perm) {
					next.ServeHTTP(w, r)
					return
				}
			}
			writeError(w, http.StatusForbidden, "INSUFFICIENT_PERMISSION", "Your role does not permit this action.")
		})
	}
}

// IsOriginAllowed checks whether requestOrigin matches any comma-separated allowedOrigins entry.
// When allowDevLAN is true (non-production only), localhost, 127.0.0.1, and private LAN Vite dev
// origins (port 5173) are also permitted so mobile testing on local Wi-Fi works seamlessly.
func IsOriginAllowed(requestOrigin, allowedOrigins string, allowDevLAN bool) bool {
	origin := strings.TrimRight(strings.TrimSpace(requestOrigin), "/")
	if origin == "" {
		return true
	}
	for _, entry := range strings.Split(allowedOrigins, ",") {
		cand := strings.TrimRight(strings.TrimSpace(entry), "/")
		if cand != "" && origin == cand {
			return true
		}
	}
	if allowDevLAN && isLocalDevOrigin(origin) {
		return true
	}
	return false
}

func isLocalDevOrigin(origin string) bool {
	if !strings.HasPrefix(origin, "http://") {
		return false
	}
	hostPort := strings.TrimPrefix(origin, "http://")
	if strings.Contains(hostPort, "/") {
		return false
	}
	host, port, err := net.SplitHostPort(hostPort)
	if err != nil {
		return false
	}
	if port != "5173" && port != "4173" && port != "3000" {
		return false
	}
	if host == "localhost" || host == "127.0.0.1" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsPrivate()
}

// CSRFProtect blocks cross-site mutating requests by verifying Origin and a custom header.
func CSRFProtect(allowedOrigins string) func(http.Handler) http.Handler {
	return CSRFProtectWithOptions(allowedOrigins, false)
}

// CSRFProtectWithOptions configures CSRF origin checks with optional local-LAN dev support.
func CSRFProtectWithOptions(allowedOrigins string, allowDevLAN bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}
			if r.Header.Get("X-Requested-With") == "" {
				writeError(w, http.StatusForbidden, "CSRF_FAILED", "Missing required request header.")
				return
			}
			if origin := strings.TrimRight(r.Header.Get("Origin"), "/"); origin != "" && allowedOrigins != "" {
				if !IsOriginAllowed(origin, allowedOrigins, allowDevLAN) {
					writeError(w, http.StatusForbidden, "CSRF_ORIGIN_MISMATCH", "Origin not permitted.")
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RateLimiter provides a lightweight in-memory sliding-window limiter for auth endpoints.
type RateLimiter struct {
	mu          sync.Mutex
	maxReq      int
	window      time.Duration
	entries     map[string][]time.Time
	lastCleanup time.Time
}

func NewRateLimiter(maxReq int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		maxReq:      maxReq,
		window:      window,
		entries:     make(map[string][]time.Time),
		lastCleanup: time.Now(),
	}
}

func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := clientIP(r)
		now := time.Now()
		cutoff := now.Add(-rl.window)

		rl.mu.Lock()
		// Periodically prune expired IP buckets to bound memory usage
		if now.Sub(rl.lastCleanup) > rl.window*2 {
			for ip, timestamps := range rl.entries {
				if len(timestamps) == 0 || !timestamps[len(timestamps)-1].After(cutoff) {
					delete(rl.entries, ip)
				}
			}
			rl.lastCleanup = now
		}

		hits := rl.entries[key]
		kept := hits[:0]
		for _, ts := range hits {
			if ts.After(cutoff) {
				kept = append(kept, ts)
			}
		}
		if len(kept) >= rl.maxReq {
			rl.entries[key] = kept
			rl.mu.Unlock()
			w.Header().Set("Retry-After", "60")
			writeError(w, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests. Please wait a moment and try again.")
			return
		}
		rl.entries[key] = append(kept, now)
		rl.mu.Unlock()

		next.ServeHTTP(w, r)
	})
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	})
}
