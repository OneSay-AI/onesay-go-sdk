package onesay

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/OneSay-AI/onesay-go-sdk/control"
)

const (
	// PairingCodeLength is the canonical RFC 8628 Crockford Base32 user code length.
	PairingCodeLength = 6
	maxPairingURLLen  = 2048
)

var forbiddenPairingSecretFields = map[string]struct{}{
	"device_secret":     {},
	"device_code":       {},
	"provisioning_code": {},
	"secret_hash":       {},
}

const crockfordBase32Alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// ParsedPairingQRCode holds the validated components of an RFC 8628 hardware pairing QR URL.
type ParsedPairingQRCode struct {
	URL               string
	Host              string
	Path              string
	UserCode          string
	FormattedUserCode string
}

// NormalizePairingUserCode normalizes a 6-character Crockford Base32 hardware pairing code:
//   - Strips whitespace, hyphens, underscores, middle dots, bullets, and dashes.
//   - Uppercases ASCII letters and maps visual lookalikes (O -> 0, I -> 1, L -> 1).
//   - Rejects 'U', non-Crockford characters, and lengths other than 6.
func NormalizePairingUserCode(raw string) (string, error) {
	var out [PairingCodeLength]byte
	count := 0

	for _, r := range raw {
		if isPairingSeparator(r) {
			continue
		}
		if r > 0x7F {
			return "", NewInvalidInputError(
				"hardware pairing code must contain only Crockford Base32 ASCII characters",
				control.ErrorCodePairingCodeInvalid,
			)
		}
		b := byte(r)
		if b >= 'a' && b <= 'z' {
			b -= 32
		}
		switch b {
		case 'O':
			b = '0'
		case 'I', 'L':
			b = '1'
		}
		if strings.IndexByte(crockfordBase32Alphabet, b) < 0 {
			return "", NewInvalidInputError(
				"hardware pairing code contains an invalid character (note: 'U' is not valid in Crockford Base32)",
				control.ErrorCodePairingCodeInvalid,
			)
		}
		if count >= PairingCodeLength {
			return "", NewInvalidInputError(
				fmt.Sprintf("hardware pairing code must be exactly %d characters", PairingCodeLength),
				control.ErrorCodePairingCodeInvalid,
			)
		}
		out[count] = b
		count++
	}

	if count != PairingCodeLength {
		return "", NewInvalidInputError(
			fmt.Sprintf("hardware pairing code must be exactly %d characters", PairingCodeLength),
			control.ErrorCodePairingCodeInvalid,
		)
	}
	return string(out[:]), nil
}

// FormatPairingUserCode normalizes raw and formats it as "XXX-XXX".
func FormatPairingUserCode(raw string) (string, error) {
	normalized, err := NormalizePairingUserCode(raw)
	if err != nil {
		return "", err
	}
	return normalized[:3] + "-" + normalized[3:], nil
}

// ParsePairingQRURL parses and validates an RFC 8628 hardware companion QR pairing URL
// ("/pair?code=..." or "/cloud/pair/?code=...", also accepting "user_code").
// Enforces HTTPS (or loopback HTTP on localhost / 127.0.0.1 / ::1), rejects embedded credentials,
// duplicate code/user_code query parameters, unsupported paths, and invalid Crockford codes.
// When allowedHosts is non-empty, the URL hostname must match one of the listed hosts (case-insensitive).
func ParsePairingQRURL(rawURL string, allowedHosts ...string) (ParsedPairingQRCode, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || len(trimmed) > maxPairingURLLen {
		return ParsedPairingQRCode{}, NewInvalidInputError(
			"pairing QR URL is empty or too long",
			control.ErrorCodePairingCodeInvalid,
		)
	}
	if hasASCIIControl(trimmed) {
		return ParsedPairingQRCode{}, NewInvalidInputError(
			"pairing QR URL contains control characters",
			control.ErrorCodePairingCodeInvalid,
		)
	}

	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.Hostname() == "" {
		return ParsedPairingQRCode{}, NewInvalidInputError(
			"pairing QR URL is malformed",
			control.ErrorCodePairingCodeInvalid,
		)
	}
	if parsed.User != nil || parsed.Fragment != "" || parsed.RawFragment != "" || strings.Contains(trimmed, "#") {
		return ParsedPairingQRCode{}, NewInvalidInputError(
			"pairing QR URL must not contain embedded credentials or fragments",
			control.ErrorCodePairingCodeInvalid,
		)
	}

	scheme := strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Hostname())
	isLoopback := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if !(scheme == "https" || (scheme == "http" && isLoopback)) {
		return ParsedPairingQRCode{}, NewInvalidInputError(
			"pairing QR URL must use HTTPS (or loopback HTTP for local development)",
			control.ErrorCodePairingCodeInvalid,
		)
	}

	if len(allowedHosts) > 0 {
		allowed := false
		for _, allowedHost := range allowedHosts {
			if strings.ToLower(strings.TrimSpace(allowedHost)) == host {
				allowed = true
				break
			}
		}
		if !allowed {
			return ParsedPairingQRCode{}, NewInvalidInputError(
				fmt.Sprintf("pairing QR URL host %q is not in the configured allowed host list", host),
				control.ErrorCodePairingCodeInvalid,
			)
		}
	}

	var cleanPath string
	switch parsed.Path {
	case "/pair", "/pair/":
		cleanPath = "/pair"
	case "/cloud/pair", "/cloud/pair/":
		cleanPath = "/cloud/pair"
	default:
		return ParsedPairingQRCode{}, NewInvalidInputError(
			fmt.Sprintf("pairing QR URL path %q must be '/pair' or '/cloud/pair/'", parsed.Path),
			control.ErrorCodePairingCodeInvalid,
		)
	}

	queryValues, err := parseStrictPairingQuery(parsed.RawQuery)
	if err != nil {
		return ParsedPairingQRCode{}, NewInvalidInputError(
			"pairing QR URL query string is malformed",
			control.ErrorCodePairingCodeInvalid,
		)
	}
	var rawCode string
	codeParamCount := 0
	for _, kv := range queryValues {
		if kv.key == "code" || kv.key == "user_code" {
			codeParamCount++
			rawCode = kv.val
		}
	}
	if codeParamCount != 1 || rawCode == "" {
		return ParsedPairingQRCode{}, NewInvalidInputError(
			"pairing QR URL must contain exactly one non-empty 'code' or 'user_code' query parameter",
			control.ErrorCodePairingCodeInvalid,
		)
	}

	normalizedCode, err := NormalizePairingUserCode(rawCode)
	if err != nil {
		return ParsedPairingQRCode{}, err
	}
	return ParsedPairingQRCode{
		URL:               parsed.String(),
		Host:              host,
		Path:              cleanPath,
		UserCode:          normalizedCode,
		FormattedUserCode: normalizedCode[:3] + "-" + normalizedCode[3:],
	}, nil
}

// AssertNoForbiddenPairingSecrets recursively verifies that a companion pairing response
// payload contains zero forbidden secret fields (device_secret, device_code, provisioning_code, secret_hash).
func AssertNoForbiddenPairingSecrets(rawBody []byte) error {
	if len(bytes.TrimSpace(rawBody)) == 0 {
		return nil
	}
	var parsed any
	dec := json.NewDecoder(bytes.NewReader(rawBody))
	dec.UseNumber()
	if err := dec.Decode(&parsed); err != nil {
		return NewResponseInvalidError("companion pairing response is not valid JSON", 0, "")
	}
	return walkPairingSecrets(parsed)
}

func walkPairingSecrets(val any) error {
	switch v := val.(type) {
	case map[string]any:
		for key, nested := range v {
			if _, forbidden := forbiddenPairingSecretFields[key]; forbidden {
				return &APIError{
					Code:      control.ErrorCodeMessageInvalid,
					RawCode:   string(control.ErrorCodeMessageInvalid),
					Type:      "sdk.pairing_secret_violation",
					Message:   fmt.Sprintf("companion pairing response unexpectedly contained forbidden secret field %q", key),
					Retryable: false,
				}
			}
			if err := walkPairingSecrets(nested); err != nil {
				return err
			}
		}
	case []any:
		for _, elem := range v {
			if err := walkPairingSecrets(elem); err != nil {
				return err
			}
		}
	}
	return nil
}

type queryPair struct {
	key string
	val string
}

func parseStrictPairingQuery(rawQuery string) ([]queryPair, error) {
	if rawQuery == "" {
		return nil, nil
	}
	parts := strings.Split(rawQuery, "&")
	pairs := make([]queryPair, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		if strings.Contains(part, ";") {
			return nil, fmt.Errorf("semicolon separator in query")
		}
		kRaw, vRaw, hasEq := strings.Cut(part, "=")
		k, err := url.QueryUnescape(kRaw)
		if err != nil {
			return nil, err
		}
		var v string
		if hasEq {
			v, err = url.QueryUnescape(vRaw)
			if err != nil {
				return nil, err
			}
		}
		pairs = append(pairs, queryPair{key: k, val: v})
	}
	return pairs, nil
}

func isPairingSeparator(r rune) bool {
	switch r {
	case ' ', '\t', '\r', '\n', '-', '_',
		'\u00B7', // middle dot
		'\u2022', // bullet
		'\u2027', // hyphenation point
		'\u2219', // mathematical bullet
		'\u2013', // en dash
		'\u2014', // em dash
		'\uFF0D': // fullwidth hyphen-minus
		return true
	default:
		return false
	}
}
