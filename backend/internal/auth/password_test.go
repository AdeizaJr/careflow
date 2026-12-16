package auth

import (
	"strings"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("ClinicalPass!2026")
	if err != nil {
		t.Fatalf("HashPassword unexpected error: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("expected argon2id hash prefix, got %q", hash)
	}

	ok, err := VerifyPassword("ClinicalPass!2026", hash)
	if err != nil || !ok {
		t.Fatalf("expected valid password verification, ok=%v err=%v", ok, err)
	}

	ok, err = VerifyPassword("WrongPassword123", hash)
	if err != nil || ok {
		t.Fatalf("expected wrong password rejection, ok=%v err=%v", ok, err)
	}
}

func TestHashPasswordTooShort(t *testing.T) {
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("expected error for password shorter than 8 characters")
	}
}
