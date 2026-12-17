package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// GenerateTOTPSecret creates a 20-byte random base32-encoded TOTP secret (RFC 6238).
func GenerateTOTPSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b), nil
}

// BuildOTPAuthURI formats an otpauth:// URI compatible with Google Authenticator / Authy.
func BuildOTPAuthURI(issuer, accountEmail, secret string) string {
	label := url.PathEscape(issuer + ":" + accountEmail)
	return fmt.Sprintf(
		"otpauth://totp/%s?secret=%s&issuer=%s&digits=6&period=30",
		label,
		url.QueryEscape(secret),
		url.QueryEscape(issuer),
	)
}

// VerifyTOTPCode checks a 6-digit TOTP code against secret with +/-1 30s time step tolerance.
func VerifyTOTPCode(secret, code string, now time.Time) bool {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return false
	}
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil || len(key) == 0 {
		return false
	}

	step := now.Unix() / 30
	for _, offset := range []int64{-1, 0, 1} {
		expected := computeTOTP(key, step+offset)
		if subtle.ConstantTimeCompare([]byte(code), []byte(expected)) == 1 {
			return true
		}
	}
	return false
}

func computeTOTP(key []byte, counter int64) string {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(counter))
	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	binCode := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])
	return fmt.Sprintf("%06d", binCode%1000000)
}
