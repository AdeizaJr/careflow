package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"careflow/backend/internal/config"
	"careflow/backend/internal/database"
)

func TestCheckDrugAllergies(t *testing.T) {
	warnings := checkDrugAllergies("Amoxicillin 500mg", []string{"Penicillin", "Peanuts"})
	if len(warnings) != 1 {
		t.Fatalf("expected 1 allergy warning for Amoxicillin vs Penicillin, got %v", warnings)
	}
	if len(checkDrugAllergies("Paracetamol", []string{"Penicillin"})) != 0 {
		t.Fatal("expected no warning for Paracetamol vs Penicillin")
	}
}

func TestV2BillingInventoryTemplatesAndNotifications(t *testing.T) {
	testDBURL := os.Getenv("TEST_DATABASE_URL")
	if testDBURL == "" {
		t.Skip("set TEST_DATABASE_URL (as app_user) to run live v2 integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	db, err := database.Connect(ctx, testDBURL)
	if err != nil {
		t.Fatalf("connect db: %v", err)
	}
	defer db.Close()

	srv := NewServer(config.Config{
		Env:        "test",
		AppOrigin:  "http://localhost:5173",
		SessionTTL: 24 * time.Hour,
	}, db)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	loginV2 := func(email string) *testHTTPClient {
		jar, _ := cookiejar.New(nil)
		c := &testHTTPClient{
			t:       t,
			baseURL: ts.URL,
			origin:  "http://localhost:5173",
			http:    &http.Client{Jar: jar},
		}
		resp, body := c.do(http.MethodPost, "/api/v1/auth/login", map[string]string{
			"email":    email,
			"password": "Password123!",
		})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("login %s failed (%d): %s", email, resp.StatusCode, string(body))
		}
		return c
	}

	hospAdmin := loginV2("hospadmin@citygeneral.dev")
	doctor := loginV2("doctor@citygeneral.dev")
	pharmacist := loginV2("pharmacy@citygeneral.dev")
	nurse := loginV2("nurse@citygeneral.dev")

	resp, body := hospAdmin.do(http.MethodGet, "/api/v1/auth/me", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/auth/me failed (%d): %s", resp.StatusCode, string(body))
	}
	var meResp struct {
		User struct {
			Memberships []struct {
				HospitalID string `json:"hospital_id"`
			} `json:"memberships"`
		} `json:"user"`
	}
	if err := json.Unmarshal(body, &meResp); err != nil {
		t.Fatalf("unmarshal /auth/me: %v", err)
	}
	hospitalID := meResp.User.Memberships[0].HospitalID

	// 1. Nurse cannot access billing or pharmacy inventory
	if r, _ := nurse.do(http.MethodGet, "/api/v1/hospitals/"+hospitalID+"/billing/invoices", nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected nurse billing 403, got %d", r.StatusCode)
	}
	if r, _ := nurse.do(http.MethodGet, "/api/v1/hospitals/"+hospitalID+"/pharmacy-inventory", nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected nurse inventory 403, got %d", r.StatusCode)
	}

	// 2. Hospital Admin can query HMO claims
	if r, b := hospAdmin.do(http.MethodGet, "/api/v1/hospitals/"+hospitalID+"/billing/hmo-claims", nil); r.StatusCode != http.StatusOK {
		t.Fatalf("expected hmo-claims 200, got %d: %s", r.StatusCode, string(b))
	}

	// 3. Doctor can list clinical templates
	if r, b := doctor.do(http.MethodGet, "/api/v1/hospitals/"+hospitalID+"/templates", nil); r.StatusCode != http.StatusOK {
		t.Fatalf("expected templates 200, got %d: %s", r.StatusCode, string(b))
	}

	// 4. Pharmacist can list pharmacy inventory
	if r, b := pharmacist.do(http.MethodGet, "/api/v1/hospitals/"+hospitalID+"/pharmacy-inventory", nil); r.StatusCode != http.StatusOK {
		t.Fatalf("expected pharmacy-inventory 200, got %d: %s", r.StatusCode, string(b))
	}

	// 5. Doctor can read notifications
	if r, b := doctor.do(http.MethodGet, "/api/v1/hospitals/"+hospitalID+"/notifications", nil); r.StatusCode != http.StatusOK {
		t.Fatalf("expected notifications 200, got %d: %s", r.StatusCode, string(b))
	}
}
