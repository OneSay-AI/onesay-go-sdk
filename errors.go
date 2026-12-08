package onesay

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/OneSay-AI/onesay-go-sdk/control"
)

// APIError represents a structured error returned by the OneSay Control API or
// client-side validation and transport guards.
type APIError struct {
	Code         control.ErrorCode          `json:"code"`
	RawCode      string                     `json:"raw_code"`
	Status       int                        `json:"status,omitempty"`
	Type         string                     `json:"type"`
	Message      string                     `json:"message"`
	RequestID    string                     `json:"request_id,omitempty"`
	RetryAfterMs *int                       `json:"retry_after_ms,omitempty"`
	Details      map[string]json.RawMessage `json:"details,omitempty"`
	Retryable    bool                       `json:"retryable"`
	Cause        error                      `json:"-"`
}

// Error implements the error interface.
func (e *APIError) Error() string {
	if e == nil {
		return "<nil>"
	}
	code := e.RawCode
	if code == "" {
		code = string(e.Code)
	}
	if code == "" {
		code = string(control.ErrorCodeMessageInvalid)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "onesay: %s: %s", code, e.Message)
	if e.Status > 0 {
		fmt.Fprintf(&b, " (status=%d)", e.Status)
	}
	if e.RequestID != "" {
		fmt.Fprintf(&b, " (request_id=%s)", e.RequestID)
	}
	if e.RetryAfterMs != nil {
		fmt.Fprintf(&b, " (retry_after_ms=%d)", *e.RetryAfterMs)
	}
	return b.String()
}

// Unwrap returns the underlying cause, if any.
func (e *APIError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// NewInvalidInputError creates a non-retryable client-side validation error.
func NewInvalidInputError(message string, code ...control.ErrorCode) *APIError {
	c := control.ErrorCodeMessageInvalid
	if len(code) > 0 && code[0] != "" {
		c = code[0]
	}
	return &APIError{
		Code:      c,
		RawCode:   string(c),
		Type:      "sdk.invalid_input",
		Message:   message,
		Retryable: false,
	}
}

// NewResponseInvalidError creates a non-retryable error for malformed server responses.
func NewResponseInvalidError(message string, status int, requestID string, errType ...string) *APIError {
	t := "sdk.response_invalid"
	if len(errType) > 0 && errType[0] != "" {
		t = errType[0]
	}
	return &APIError{
		Code:      control.ErrorCodeMessageInvalid,
		RawCode:   string(control.ErrorCodeMessageInvalid),
		Status:    status,
		Type:      t,
		Message:   message,
		RequestID: strings.TrimSpace(requestID),
		Retryable: false,
	}
}

// NewForbiddenServerCredentialError reports that a server-only osp_* secret was supplied to a client-side Client.
func NewForbiddenServerCredentialError() *APIError {
	return &APIError{
		Code:      control.ErrorCodeTokenInvalid,
		RawCode:   string(control.ErrorCodeTokenInvalid),
		Type:      "sdk.forbidden_server_credential",
		Message:   "server API keys (osp_*) are forbidden in public client applications; supply a short-lived bearer token or use ServerClient on trusted backends",
		Retryable: false,
	}
}

// NewNetworkError creates a structured transport/network error.
func NewNetworkError(message string, retryable bool, cause error) *APIError {
	return &APIError{
		Code:      control.ErrorCodeClientNetworkUnavailable,
		RawCode:   string(control.ErrorCodeClientNetworkUnavailable),
		Type:      "sdk.network",
		Message:   message,
		Retryable: retryable,
		Cause:     cause,
	}
}

// NewResponseTooLargeError creates a non-retryable error when a response exceeds the configured byte limit.
func NewResponseTooLargeError(limitBytes int64, status int, requestID string) *APIError {
	return &APIError{
		Code:      control.ErrorCodeMessageInvalid,
		RawCode:   string(control.ErrorCodeMessageInvalid),
		Status:    status,
		Type:      "sdk.response_too_large",
		Message:   fmt.Sprintf("response body exceeded the configured %d-byte limit", limitBytes),
		RequestID: strings.TrimSpace(requestID),
		Retryable: false,
	}
}

// NewCancelledError creates a non-retryable error for cancelled requests or cleared token sources.
func NewCancelledError(cause error) *APIError {
	return &APIError{
		Code:      control.ErrorCodeClientNetworkUnavailable,
		RawCode:   string(control.ErrorCodeClientNetworkUnavailable),
		Type:      "sdk.request_cancelled",
		Message:   "request was cancelled",
		Retryable: false,
		Cause:     cause,
	}
}

// IsForbiddenServerAPIKey reports whether raw carries a server-only osp_* API key prefix,
// case-insensitively and after stripping any leading whitespace or "Bearer " prefix(es).
func IsForbiddenServerAPIKey(raw string) bool {
	s := strings.TrimSpace(raw)
	for len(s) > len("bearer") && strings.EqualFold(s[:len("bearer")], "bearer") {
		rest := s[len("bearer"):]
		trimmedRest := strings.TrimLeftFunc(rest, unicode.IsSpace)
		if len(trimmedRest) == len(rest) {
			break
		}
		s = trimmedRest
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "osp_") {
		return true
	}
	for _, prefix := range control.ForbiddenClientCredentialPrefixes() {
		if prefix != "" && strings.HasPrefix(lower, strings.ToLower(prefix)) {
			return true
		}
	}
	return false
}

// ValidateClientBearerToken validates a short-lived user, app, or device bearer token
// for public/client applications, strictly rejecting osp_* server API keys (even with
// case variations or leading "Bearer " prefixes), control characters, and internal whitespace.
func ValidateClientBearerToken(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", &APIError{
			Code:      control.ErrorCodeAuthenticationRequired,
			RawCode:   string(control.ErrorCodeAuthenticationRequired),
			Type:      "sdk.auth_missing",
			Message:   "bearer token provider returned an empty credential",
			Retryable: false,
		}
	}
	if hasASCIIControl(trimmed) {
		return "", NewInvalidInputError("bearer token contains invalid control characters", control.ErrorCodeTokenInvalid)
	}
	if IsForbiddenServerAPIKey(trimmed) {
		return "", NewForbiddenServerCredentialError()
	}
	if hasWhitespace(trimmed) {
		return "", NewInvalidInputError("bearer token must not contain whitespace", control.ErrorCodeTokenInvalid)
	}
	return trimmed, nil
}

// ValidateServerCredential validates a backend credential (which may be an osp_* server API key
// or a short-lived bearer token), rejecting empty values and control characters.
func ValidateServerCredential(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", &APIError{
			Code:      control.ErrorCodeAuthenticationRequired,
			RawCode:   string(control.ErrorCodeAuthenticationRequired),
			Type:      "sdk.auth_missing",
			Message:   "server credential provider returned an empty credential",
			Retryable: false,
		}
	}
	if hasASCIIControl(trimmed) {
		return "", NewInvalidInputError("server credential contains invalid control characters", control.ErrorCodeTokenInvalid)
	}
	return trimmed, nil
}

// DecodeAPIError decodes a canonical OneSayErrorEnvelope from HTTP error response bytes,
// falling back to structured HTTP rate-limit, transient, or invalid-response errors.
func DecodeAPIError(body []byte, status int, headerRequestID string, retryAfterMs *int) *APIError {
	reqID := strings.TrimSpace(headerRequestID)
	if len(body) > 0 {
		var env control.OneSayErrorEnvelope
		if err := json.Unmarshal(body, &env); err == nil && env.Error.Code != "" && env.Error.Message != "" {
			resolvedReqID := strings.TrimSpace(env.Error.RequestID)
			if resolvedReqID == "" {
				resolvedReqID = reqID
			}
			resolvedRetry := cloneIntPtr(retryAfterMs)
			if resolvedRetry == nil && len(env.Error.Details) > 0 {
				if rawRetry, ok := env.Error.Details["retry_after_ms"]; ok {
					var val float64
					if err := json.Unmarshal(rawRetry, &val); err == nil && !math.IsNaN(val) && !math.IsInf(val, 0) && val >= 0 && val <= math.MaxInt32 {
						ms := int(math.Round(val))
						resolvedRetry = &ms
					}
				}
			}
			code := control.ErrorCode(env.Error.Code)
			var knownCode control.ErrorCode
			if _, ok := code.Metadata(); ok {
				knownCode = code
			}
			errType := env.Error.Type
			if errType == "" {
				errType = "api_error"
			}
			return &APIError{
				Code:         knownCode,
				RawCode:      env.Error.Code,
				Status:       status,
				Type:         errType,
				Message:      env.Error.Message,
				RequestID:    resolvedReqID,
				RetryAfterMs: resolvedRetry,
				Details:      cloneRawMessageMap(env.Error.Details),
				Retryable:    env.Error.Retryable,
			}
		}
	}
	if status == http.StatusTooManyRequests {
		return &APIError{
			Code:         control.ErrorCodeRateLimited,
			RawCode:      string(control.ErrorCodeRateLimited),
			Status:       status,
			Type:         "sdk.http_rate_limited",
			Message:      "OneSay API returned HTTP 429 rate limited",
			RequestID:    reqID,
			RetryAfterMs: cloneIntPtr(retryAfterMs),
			Retryable:    true,
		}
	}
	if status >= 500 {
		return &APIError{
			Code:         control.ErrorCodeServiceUnavailable,
			RawCode:      string(control.ErrorCodeServiceUnavailable),
			Status:       status,
			Type:         "sdk.http_transient",
			Message:      fmt.Sprintf("OneSay API returned transient HTTP %d", status),
			RequestID:    reqID,
			RetryAfterMs: cloneIntPtr(retryAfterMs),
			Retryable:    true,
		}
	}
	return &APIError{
		Code:         control.ErrorCodeMessageInvalid,
		RawCode:      string(control.ErrorCodeMessageInvalid),
		Status:       status,
		Type:         "sdk.response_invalid",
		Message:      "OneSay API error response is not a canonical error envelope",
		RequestID:    reqID,
		RetryAfterMs: cloneIntPtr(retryAfterMs),
		Retryable:    false,
	}
}

// ParseRetryAfterMs parses an RFC 9110 Retry-After HTTP header value (delta-seconds or HTTP-date)
// relative to referenceTime into bounded milliseconds.
func ParseRetryAfterMs(headerValue string, referenceTime time.Time) *int {
	raw := strings.TrimSpace(headerValue)
	if raw == "" {
		return nil
	}
	if seconds, err := strconv.ParseFloat(raw, 64); err == nil && !math.IsNaN(seconds) && !math.IsInf(seconds, 0) && seconds >= 0 {
		if seconds > 86400 {
			seconds = 86400
		}
		ms := int(math.Round(seconds * 1000))
		return &ms
	}
	if parsed, err := http.ParseTime(raw); err == nil {
		delta := parsed.Sub(referenceTime).Seconds()
		if delta < 0 {
			delta = 0
		}
		if delta > 86400 {
			delta = 86400
		}
		ms := int(math.Round(delta * 1000))
		return &ms
	}
	return nil
}

func hasASCIIControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7F {
			return true
		}
	}
	return false
}

func hasWhitespace(s string) bool {
	for _, r := range s {
		if unicode.IsSpace(r) {
			return true
		}
	}
	return false
}

func cloneIntPtr(p *int) *int {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneRawMessageMap(src map[string]json.RawMessage) map[string]json.RawMessage {
	if src == nil {
		return nil
	}
	dst := make(map[string]json.RawMessage, len(src))
	for k, v := range src {
		cp := make(json.RawMessage, len(v))
		copy(cp, v)
		dst[k] = cp
	}
	return dst
}
