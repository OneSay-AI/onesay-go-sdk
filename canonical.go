package onesay

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/OneSay-AI/onesay-go-sdk/control"
)

// ConsentDomainPrefix is the domain separator prepended before hashing canonical Consent JSON.
const ConsentDomainPrefix = "onesay.consent.action.v1\n"

const maxSafeConsentInt int64 = 9007199254740991 // 2^53 - 1

// CanonicalOptions controls canonical JSON serialization behavior.
type CanonicalOptions struct {
	// AllowNegativeOrFloatingNumbers relaxes strict Consent non-negative safe-integer rules.
	AllowNegativeOrFloatingNumbers bool
}

// CanonicalJSON serializes value into deterministic canonical JSON:
//   - Object keys sorted in raw UTF-8 byte order.
//   - Strings escaped with short control escapes plus <, >, &, U+2028, and U+2029.
//   - Zero extraneous whitespace; strict non-negative safe integers by default.
func CanonicalJSON(value any, opts ...CanonicalOptions) (string, error) {
	var opt CanonicalOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	raw, err := toCanonicalInput(value)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if err := appendCanonicalValue(&b, raw, opt.AllowNegativeOrFloatingNumbers); err != nil {
		return "", err
	}
	return b.String(), nil
}

// CanonicalJSONBytes parses raw JSON bytes and returns their deterministic canonical JSON form.
func CanonicalJSONBytes(rawJSON []byte, opts ...CanonicalOptions) (string, error) {
	var opt CanonicalOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	val, err := decodeStrictJSONValue(rawJSON)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if err := appendCanonicalValue(&b, val, opt.AllowNegativeOrFloatingNumbers); err != nil {
		return "", err
	}
	return b.String(), nil
}

// SHA256Hex returns the lowercase 64-character hexadecimal SHA-256 digest of data.
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ConsentDigest computes sha256(utf8(ConsentDomainPrefix + CanonicalJSON(value))).
func ConsentDigest(value any, domainPrefix ...string) (string, error) {
	canonical, err := CanonicalJSON(value)
	if err != nil {
		return "", err
	}
	return ConsentDigestFromCanonical(canonical, domainPrefix...), nil
}

// ConsentDigestFromBytes parses rawJSON, canonicalizes it under strict Consent rules,
// and computes sha256(utf8(domainPrefix + canonicalJSON)).
func ConsentDigestFromBytes(rawJSON []byte, domainPrefix ...string) (string, error) {
	canonical, err := CanonicalJSONBytes(rawJSON)
	if err != nil {
		return "", err
	}
	return ConsentDigestFromCanonical(canonical, domainPrefix...), nil
}

// ConsentDigestFromCanonical computes sha256(utf8(domainPrefix + canonicalJSON)).
func ConsentDigestFromCanonical(canonicalJSON string, domainPrefix ...string) string {
	prefix := ConsentDomainPrefix
	if len(domainPrefix) > 0 {
		prefix = domainPrefix[0]
	}
	return SHA256Hex([]byte(prefix + canonicalJSON))
}

// ParseAuthorityRevision validates and parses a canonical positive 64-bit decimal
// authority revision string ("1" .. "9223372036854775807", no sign or leading zero).
func ParseAuthorityRevision(raw string) (int64, error) {
	if len(raw) == 0 || len(raw) > 19 {
		return 0, NewInvalidInputError("authority revision must be a positive base-10 int64 string")
	}
	if raw[0] < '1' || raw[0] > '9' {
		return 0, NewInvalidInputError("authority revision must not be zero, signed, or zero-padded")
	}
	for i := 1; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, NewInvalidInputError("authority revision must contain only ASCII digits")
		}
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 1 {
		return 0, NewInvalidInputError("authority revision exceeds int64 range")
	}
	return v, nil
}

// CompareAuthorityRevision compares two canonical authority revision strings,
// returning -1 if left < right, 0 if equal, or +1 if left > right.
func CompareAuthorityRevision(left, right string) (int, error) {
	lv, err := ParseAuthorityRevision(left)
	if err != nil {
		return 0, err
	}
	rv, err := ParseAuthorityRevision(right)
	if err != nil {
		return 0, err
	}
	switch {
	case lv < rv:
		return -1, nil
	case lv > rv:
		return 1, nil
	default:
		return 0, nil
	}
}

func decodeStrictJSONValue(raw []byte) (any, error) {
	if !utf8.Valid(raw) {
		return nil, NewInvalidInputError("input is not valid UTF-8 JSON", control.ErrorCodeConsentRequestMismatch)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var val any
	if err := dec.Decode(&val); err != nil {
		return nil, NewInvalidInputError("input is not valid JSON for canonical serialization", control.ErrorCodeConsentRequestMismatch)
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, NewInvalidInputError("input JSON contains trailing data", control.ErrorCodeConsentRequestMismatch)
	}
	return val, nil
}

func toCanonicalInput(value any) (any, error) {
	switch v := value.(type) {
	case nil, bool, string,
		int, int8, int16, int32, int64,
		uint, uint8, uint16, uint32, uint64,
		float32, float64, json.Number,
		[]any, map[string]any, map[string]string, map[string]json.RawMessage:
		return v, nil
	case json.RawMessage:
		return decodeStrictJSONValue(v)
	case []byte:
		return decodeStrictJSONValue(v)
	default:
		encoded, err := json.Marshal(v)
		if err != nil {
			return nil, NewInvalidInputError("unable to marshal value for canonical serialization", control.ErrorCodeConsentRequestMismatch)
		}
		return decodeStrictJSONValue(encoded)
	}
}

func appendCanonicalValue(b *strings.Builder, value any, allowFloatOrNeg bool) error {
	switch v := value.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		if v {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case string:
		return appendCanonicalString(b, v)
	case json.RawMessage:
		parsed, err := decodeStrictJSONValue(v)
		if err != nil {
			return err
		}
		return appendCanonicalValue(b, parsed, allowFloatOrNeg)
	case int:
		return appendCanonicalInt64(b, int64(v), allowFloatOrNeg)
	case int8:
		return appendCanonicalInt64(b, int64(v), allowFloatOrNeg)
	case int16:
		return appendCanonicalInt64(b, int64(v), allowFloatOrNeg)
	case int32:
		return appendCanonicalInt64(b, int64(v), allowFloatOrNeg)
	case int64:
		return appendCanonicalInt64(b, v, allowFloatOrNeg)
	case uint:
		return appendCanonicalUint64(b, uint64(v), allowFloatOrNeg)
	case uint8:
		return appendCanonicalUint64(b, uint64(v), allowFloatOrNeg)
	case uint16:
		return appendCanonicalUint64(b, uint64(v), allowFloatOrNeg)
	case uint32:
		return appendCanonicalUint64(b, uint64(v), allowFloatOrNeg)
	case uint64:
		return appendCanonicalUint64(b, v, allowFloatOrNeg)
	case float32:
		return appendCanonicalFloat64(b, float64(v), allowFloatOrNeg)
	case float64:
		return appendCanonicalFloat64(b, v, allowFloatOrNeg)
	case json.Number:
		return appendCanonicalJSONNumber(b, string(v), allowFloatOrNeg)
	case []any:
		b.WriteByte('[')
		for i, elem := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := appendCanonicalValue(b, elem, allowFloatOrNeg); err != nil {
				return err
			}
		}
		b.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := appendCanonicalString(b, k); err != nil {
				return err
			}
			b.WriteByte(':')
			if err := appendCanonicalValue(b, v[k], allowFloatOrNeg); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	case map[string]string:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := appendCanonicalString(b, k); err != nil {
				return err
			}
			b.WriteByte(':')
			if err := appendCanonicalString(b, v[k]); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	case map[string]json.RawMessage:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := appendCanonicalString(b, k); err != nil {
				return err
			}
			b.WriteByte(':')
			if err := appendCanonicalValue(b, v[k], allowFloatOrNeg); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	default:
		nested, err := toCanonicalInput(v)
		if err != nil {
			return err
		}
		return appendCanonicalValue(b, nested, allowFloatOrNeg)
	}
	return nil
}

func appendCanonicalInt64(b *strings.Builder, v int64, allowFloatOrNeg bool) error {
	if !allowFloatOrNeg && (v < 0 || v > maxSafeConsentInt) {
		return NewInvalidInputError("canonical Consent JSON requires non-negative safe integers", control.ErrorCodeConsentRequestMismatch)
	}
	b.WriteString(strconv.FormatInt(v, 10))
	return nil
}

func appendCanonicalUint64(b *strings.Builder, v uint64, allowFloatOrNeg bool) error {
	if !allowFloatOrNeg && v > uint64(maxSafeConsentInt) {
		return NewInvalidInputError("canonical Consent JSON requires non-negative safe integers", control.ErrorCodeConsentRequestMismatch)
	}
	b.WriteString(strconv.FormatUint(v, 10))
	return nil
}

func appendCanonicalFloat64(b *strings.Builder, v float64, allowFloatOrNeg bool) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return NewInvalidInputError("canonical JSON does not permit NaN or infinite numbers", control.ErrorCodeConsentRequestMismatch)
	}
	if !allowFloatOrNeg {
		if math.Signbit(v) || v < 0 || v > float64(maxSafeConsentInt) || math.Trunc(v) != v {
			return NewInvalidInputError("canonical Consent JSON requires non-negative safe integers", control.ErrorCodeConsentRequestMismatch)
		}
		b.WriteString(strconv.FormatInt(int64(v), 10))
		return nil
	}
	if v == 0 {
		b.WriteByte('0')
		return nil
	}
	if math.Trunc(v) == v && v >= -float64(maxSafeConsentInt) && v <= float64(maxSafeConsentInt) {
		b.WriteString(strconv.FormatInt(int64(v), 10))
		return nil
	}
	b.WriteString(strconv.FormatFloat(v, 'g', -1, 64))
	return nil
}

func appendCanonicalJSONNumber(b *strings.Builder, raw string, allowFloatOrNeg bool) error {
	if !allowFloatOrNeg {
		if strings.HasPrefix(raw, "-") || strings.ContainsAny(raw, ".eE") {
			if f, err := strconv.ParseFloat(raw, 64); err == nil {
				if strings.HasPrefix(raw, "-") {
					return NewInvalidInputError("canonical Consent JSON requires non-negative safe integers", control.ErrorCodeConsentRequestMismatch)
				}
				return appendCanonicalFloat64(b, f, false)
			}
			return NewInvalidInputError("canonical Consent JSON requires non-negative safe integers", control.ErrorCodeConsentRequestMismatch)
		}
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 0 || v > maxSafeConsentInt {
			return NewInvalidInputError("canonical Consent JSON requires non-negative safe integers", control.ErrorCodeConsentRequestMismatch)
		}
		b.WriteString(strconv.FormatInt(v, 10))
		return nil
	}
	if !strings.ContainsAny(raw, ".eE") {
		if raw == "-0" {
			b.WriteByte('0')
			return nil
		}
		if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
			b.WriteString(strconv.FormatInt(v, 10))
			return nil
		}
		if u, err := strconv.ParseUint(raw, 10, 64); err == nil {
			b.WriteString(strconv.FormatUint(u, 10))
			return nil
		}
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return NewInvalidInputError("invalid JSON number", control.ErrorCodeConsentRequestMismatch)
	}
	return appendCanonicalFloat64(b, f, true)
}

func appendCanonicalString(b *strings.Builder, s string) error {
	if !utf8.ValidString(s) {
		return NewInvalidInputError("canonical JSON requires valid UTF-8 strings", control.ErrorCodeConsentRequestMismatch)
	}
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\f':
			b.WriteString(`\f`)
		case '\r':
			b.WriteString(`\r`)
		case '<':
			b.WriteString(`\u003c`)
		case '>':
			b.WriteString(`\u003e`)
		case '&':
			b.WriteString(`\u0026`)
		case '\u2028':
			b.WriteString(`\u2028`)
		case '\u2029':
			b.WriteString(`\u2029`)
		default:
			if r >= 0 && r < 0x20 {
				fmt.Fprintf(b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return nil
}
