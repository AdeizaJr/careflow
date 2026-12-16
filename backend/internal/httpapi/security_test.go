package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hospital-app/backend/internal/auth"
)

func TestSecurityHeadersMiddleware(t *testing.T) {
	base := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// Non-HSTS (development)
	hDev := securityHeaders(false)(base)
	rec := httptest.NewRecorder()
	hDev.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))

	expected := map[string]string{
		"X-Content-Type-Options":            "nosniff",
		"X-Frame-Options":                   "DENY",
		"Referrer-Policy":                   "no-referrer",
		"Content-Security-Policy":           "default-src 'none'; frame-ancestors 'none'",
		"X-Permitted-Cross-Domain-Policies": "none",
		"Cache-Control":                     "no-store, no-cache, must-revalidate",
		"Pragma":                            "no-cache",
	}
	for k, want := range expected {
		if got := rec.Header().Get(k); got != want {
			t.Errorf("header %s = %q, want %q", k, got, want)
		}
	}
	if hsts := rec.Header().Get("Strict-Transport-Security"); hsts != "" {
		t.Errorf("expected no HSTS in dev mode, got %q", hsts)
	}

	// HSTS enabled (production)
	hProd := securityHeaders(true)(base)
	recProd := httptest.NewRecorder()
	hProd.ServeHTTP(recProd, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	if hsts := recProd.Header().Get("Strict-Transport-Security"); !strings.Contains(hsts, "max-age=31536000") {
		t.Errorf("expected HSTS header in production mode, got %q", hsts)
	}
}

func TestCSRFProtection(t *testing.T) {
	base := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := auth.CSRFProtect("https://app.hospital.example")(base)

	// Safe GET allowed without custom header
	recGet := httptest.NewRecorder()
	h.ServeHTTP(recGet, httptest.NewRequest(http.MethodGet, "/api/v1/hospitals", nil))
	if recGet.Code != http.StatusOK {
		t.Fatalf("GET expected 200, got %d", recGet.Code)
	}

	// POST missing X-Requested-With blocked
	recMissing := httptest.NewRecorder()
	h.ServeHTTP(recMissing, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil))
	if recMissing.Code != http.StatusForbidden {
		t.Fatalf("POST without X-Requested-With expected 403, got %d", recMissing.Code)
	}

	// POST with wrong Origin blocked
	reqBadOrigin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	reqBadOrigin.Header.Set("X-Requested-With", "XMLHttpRequest")
	reqBadOrigin.Header.Set("Origin", "https://evil.example")
	recBadOrigin := httptest.NewRecorder()
	h.ServeHTTP(recBadOrigin, reqBadOrigin)
	if recBadOrigin.Code != http.StatusForbidden {
		t.Fatalf("POST with mismatched Origin expected 403, got %d", recBadOrigin.Code)
	}

	// POST with valid header & matching Origin succeeds
	reqGood := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	reqGood.Header.Set("X-Requested-With", "XMLHttpRequest")
	reqGood.Header.Set("Origin", "https://app.hospital.example")
	recGood := httptest.NewRecorder()
	h.ServeHTTP(recGood, reqGood)
	if recGood.Code != http.StatusOK {
		t.Fatalf("valid POST expected 200, got %d", recGood.Code)
	}

	// Dev LAN origin allowed ONLY when allowDevLAN=true (and public origins still blocked)
	hDev := auth.CSRFProtectWithOptions("http://localhost:5173", true)(base)
	reqLAN := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	reqLAN.Header.Set("X-Requested-With", "XMLHttpRequest")
	reqLAN.Header.Set("Origin", "http://192.168.100.10:5173")
	recLAN := httptest.NewRecorder()
	hDev.ServeHTTP(recLAN, reqLAN)
	if recLAN.Code != http.StatusOK {
		t.Fatalf("dev LAN POST expected 200, got %d", recLAN.Code)
	}
	reqEvilDev := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	reqEvilDev.Header.Set("X-Requested-With", "XMLHttpRequest")
	reqEvilDev.Header.Set("Origin", "https://evil.example")
	recEvilDev := httptest.NewRecorder()
	hDev.ServeHTTP(recEvilDev, reqEvilDev)
	if recEvilDev.Code != http.StatusForbidden {
		t.Fatalf("evil origin in dev mode expected 403, got %d", recEvilDev.Code)
	}
}

func TestRateLimiterBlocksBruteForce(t *testing.T) {
	base := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	limiter := auth.NewRateLimiter(3, time.Minute)
	h := limiter.Middleware(base)

	for i := 1; i <= 3; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
		req.RemoteAddr = "203.0.113.10:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d expected 200, got %d", i, rec.Code)
		}
	}

	// 4th request from same IP must return 429 with Retry-After
	req4 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req4.RemoteAddr = "203.0.113.10:54321"
	rec4 := httptest.NewRecorder()
	h.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusTooManyRequests {
		t.Fatalf("4th request expected 429, got %d", rec4.Code)
	}
	if rec4.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429 response")
	}

	// Different IP is unaffected
	reqOther := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	reqOther.RemoteAddr = "203.0.113.99:9999"
	recOther := httptest.NewRecorder()
	h.ServeHTTP(recOther, reqOther)
	if recOther.Code != http.StatusOK {
		t.Fatalf("different IP expected 200, got %d", recOther.Code)
	}
}
