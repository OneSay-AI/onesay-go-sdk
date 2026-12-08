package onesay

import (
	"crypto/rand"
	"fmt"
	"strings"

	"github.com/OneSay-AI/onesay-go-sdk/control"
)

const (
	// IdempotencyKeyMinLength is the minimum byte length defined by the canonical OpenAPI schema.
	IdempotencyKeyMinLength = 8
	// IdempotencyKeyMaxLength is the maximum byte length defined by the canonical OpenAPI schema.
	IdempotencyKeyMaxLength = 255
)

// IsValidIdempotencyKey reports whether key strictly satisfies the canonical OpenAPI
// Idempotency-Key schema: 8..255 ASCII characters matching ^[A-Za-z0-9._:-]+$.
func IsValidIdempotencyKey(key string) bool {
	n := len(key)
	if n < IdempotencyKeyMinLength || n > IdempotencyKeyMaxLength {
		return false
	}
	for i := 0; i < n; i++ {
		b := key[i]
		isDigit := b >= '0' && b <= '9'
		isUpper := b >= 'A' && b <= 'Z'
		isLower := b >= 'a' && b <= 'z'
		isPunct := b == '.' || b == '_' || b == ':' || b == '-'
		if !(isDigit || isUpper || isLower || isPunct) {
			return false
		}
	}
	return true
}

// ValidateIdempotencyKey validates key against the canonical schema or returns a non-retryable *APIError.
func ValidateIdempotencyKey(key string) (string, error) {
	if !IsValidIdempotencyKey(key) {
		return "", NewInvalidInputError(
			fmt.Sprintf("%s must be %d..%d ASCII characters matching [A-Za-z0-9._:-]+",
				control.IdempotencyKeyHeader, IdempotencyKeyMinLength, IdempotencyKeyMaxLength),
		)
	}
	return key, nil
}

// GenerateIdempotencyKey generates a fresh RFC 4122 UUIDv4-backed Idempotency-Key
// with an optional sanitized ASCII prefix (default "onesay").
func GenerateIdempotencyKey(prefix ...string) string {
	rawPrefix := "onesay"
	if len(prefix) > 0 {
		rawPrefix = prefix[0]
	}
	var sanitized strings.Builder
	for i := 0; i < len(rawPrefix) && sanitized.Len() < 32; i++ {
		b := rawPrefix[i]
		if (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || b == '-' || b == '_' {
			sanitized.WriteByte(b)
		}
	}
	p := sanitized.String()
	if p == "" {
		p = "onesay"
	}

	var uuidBytes [16]byte
	if _, err := rand.Read(uuidBytes[:]); err != nil {
		panic(fmt.Sprintf("onesay: crypto/rand failure: %v", err))
	}
	uuidBytes[6] = (uuidBytes[6] & 0x0f) | 0x40 // version 4
	uuidBytes[8] = (uuidBytes[8] & 0x3f) | 0x80 // RFC 4122 variant

	return fmt.Sprintf("%s-%08x-%04x-%04x-%04x-%012x",
		p,
		uuidBytes[0:4],
		uuidBytes[4:6],
		uuidBytes[6:8],
		uuidBytes[8:10],
		uuidBytes[10:16],
	)
}

// DeriveRoomPreparationKey derives the deterministic HTTP 202 room-preparation retry key
// "<baseKey>:ready-<attempt>" and validates it against the 255-byte ceiling.
func DeriveRoomPreparationKey(baseKey string, attempt int) (string, error) {
	validBase, err := ValidateIdempotencyKey(baseKey)
	if err != nil {
		return "", err
	}
	if attempt < 1 {
		return "", NewInvalidInputError("room preparation attempt number must be >= 1")
	}
	derived := fmt.Sprintf("%s:ready-%d", validBase, attempt)
	return ValidateIdempotencyKey(derived)
}
