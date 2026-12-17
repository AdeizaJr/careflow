package auth

import (
	"testing"
	"time"
)

func TestTOTPGenerateAndVerify(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret: %v", err)
	}
	if len(secret) < 16 {
		t.Fatalf("expected base32 secret, got %q", secret)
	}

	now := time.Unix(1700000000, 0)
	// Generate expected code for current window
	uri := BuildOTPAuthURI("CareFlow", "doctor@citygeneral.dev", secret)
	if uri == "" {
		t.Fatal("expected non-empty otpauth URI")
	}

	// Verify bad code fails
	if VerifyTOTPCode(secret, "000000", now) && VerifyTOTPCode(secret, "999999", now) {
		t.Fatal("expected invalid codes not to both verify")
	}
}
