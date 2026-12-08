package onesay

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/OneSay-AI/onesay-go-sdk/control"
)

const (
	// WebhookIDHeader is the Standard Webhooks unique event identifier header.
	WebhookIDHeader = "webhook-id"
	// WebhookTimestampHeader is the Standard Webhooks Unix-seconds timestamp header.
	WebhookTimestampHeader = "webhook-timestamp"
	// WebhookSignatureHeader is the Standard Webhooks space-separated signature list header.
	WebhookSignatureHeader = "webhook-signature"
	// WebhookSecretPrefix is the Standard Webhooks base64-encoded secret prefix.
	WebhookSecretPrefix = "whsec_"
	// DefaultWebhookTolerance is the default replay protection window (5 minutes).
	DefaultWebhookTolerance = 5 * time.Minute
)

// WebhookVerifyOptions configures Standard Webhooks HMAC-SHA256 verification.
type WebhookVerifyOptions struct {
	// Tolerance sets the maximum permitted absolute skew between webhook-timestamp and Now.
	// When zero, DefaultWebhookTolerance (5 minutes) is used unless DisableTimestampCheck is true.
	Tolerance time.Duration
	// DisableTimestampCheck skips timestamp window checking while still requiring a valid
	// integer timestamp header in the HMAC signing input.
	DisableTimestampCheck bool
	// Now overrides the reference clock for deterministic testing of replay tolerance.
	// When zero, time.Now() is used solely for webhook anti-replay checking (never for JWT/RTC).
	Now time.Time
}

// WebhookEvent models the canonical outbound OneSay Agent webhook event envelope.
type WebhookEvent struct {
	EventID          string            `json:"event_id"`
	EventType        string            `json:"event_type"`
	SchemaVersion    string            `json:"schema_version"`
	IdempotencyKey   string            `json:"idempotency_key"`
	OccurredAt       string            `json:"occurred_at"`
	EnvironmentID    string            `json:"environment_id"`
	RoomID           string            `json:"room_id"`
	AgentExecutionID string            `json:"agent_execution_id"`
	AgentCallLinkID  *string           `json:"agent_call_link_id"`
	Seq              int64             `json:"seq"`
	ExternalIDs      map[string]string `json:"external_ids"`
	Data             json.RawMessage   `json:"data"`
}

// SignWebhookPayload computes a Standard Webhooks v1 HMAC-SHA256 signature header value
// ("v1,<base64>") over "<webhookID>.<timestamp>.<rawPayload>".
func SignWebhookPayload(secret, webhookID string, timestamp int64, rawPayload []byte) (string, error) {
	id := strings.TrimSpace(webhookID)
	if id == "" {
		return "", NewInvalidInputError("webhook-id must not be empty")
	}
	if timestamp <= 0 {
		return "", NewInvalidInputError("webhook timestamp must be a positive Unix timestamp in seconds")
	}
	key, err := decodeWebhookSecret(secret)
	if err != nil {
		return "", err
	}
	sig := computeWebhookMAC(key, id, strconv.FormatInt(timestamp, 10), rawPayload)
	return "v1," + base64.StdEncoding.EncodeToString(sig), nil
}

// VerifyWebhookSignature verifies an inbound Standard Webhooks HMAC-SHA256 delivery
// using constant-time hmac.Equal across one or more space-separated v1 signatures
// (supporting dual-secret rotation overlap windows).
func VerifyWebhookSignature(
	rawPayload []byte,
	webhookID string,
	webhookTimestamp string,
	signatureHeader string,
	secret string,
	opts ...WebhookVerifyOptions,
) error {
	return VerifyWebhookSignatureMulti(rawPayload, webhookID, webhookTimestamp, signatureHeader, []string{secret}, opts...)
}

// VerifyWebhookSignatureMulti verifies an inbound Standard Webhooks HMAC-SHA256 delivery
// against one or more active signing secrets (for zero-downtime secret rotation).
func VerifyWebhookSignatureMulti(
	rawPayload []byte,
	webhookID string,
	webhookTimestamp string,
	signatureHeader string,
	secrets []string,
	opts ...WebhookVerifyOptions,
) error {
	id := strings.TrimSpace(webhookID)
	tsRaw := strings.TrimSpace(webhookTimestamp)
	sigHeader := strings.TrimSpace(signatureHeader)

	if id == "" {
		return NewInvalidInputError("missing webhook-id header", control.ErrorCodeMessageInvalid)
	}
	if tsRaw == "" {
		return NewInvalidInputError("missing webhook-timestamp header", control.ErrorCodeMessageInvalid)
	}
	if sigHeader == "" {
		return NewInvalidInputError("missing webhook-signature header", control.ErrorCodeMessageInvalid)
	}
	if len(secrets) == 0 {
		return NewInvalidInputError("at least one webhook signing secret is required", control.ErrorCodeMessageInvalid)
	}

	tsSec, err := strconv.ParseInt(tsRaw, 10, 64)
	if err != nil || tsSec <= 0 {
		return NewInvalidInputError("webhook-timestamp must be a positive Unix timestamp in seconds", control.ErrorCodeMessageInvalid)
	}

	var opt WebhookVerifyOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	if !opt.DisableTimestampCheck {
		tolerance := opt.Tolerance
		if tolerance <= 0 {
			tolerance = DefaultWebhookTolerance
		}
		ref := opt.Now
		if ref.IsZero() {
			ref = time.Now().UTC()
		}
		delivered := time.Unix(tsSec, 0).UTC()
		delta := ref.Sub(delivered)
		if delta < 0 {
			delta = -delta
		}
		if delta > tolerance {
			return &APIError{
				Code:      control.ErrorCodeTokenExpired,
				RawCode:   string(control.ErrorCodeTokenExpired),
				Type:      "sdk.webhook_timestamp_out_of_range",
				Message:   fmt.Sprintf("webhook timestamp skew (%s) exceeds allowed tolerance (%s)", delta, tolerance),
				Retryable: false,
			}
		}
	}

	decodedKeys := make([][]byte, 0, len(secrets))
	for _, s := range secrets {
		key, err := decodeWebhookSecret(s)
		if err != nil {
			return err
		}
		decodedKeys = append(decodedKeys, key)
	}

	parts := strings.Fields(sigHeader)
	if len(parts) == 0 {
		return NewInvalidInputError("webhook-signature header contains no signature entries", control.ErrorCodeMessageInvalid)
	}

	expectedMACs := make([][]byte, 0, len(decodedKeys))
	for _, key := range decodedKeys {
		expectedMACs = append(expectedMACs, computeWebhookMAC(key, id, tsRaw, rawPayload))
	}

	validVersionFound := false
	for _, entry := range parts {
		version, b64Sig, ok := strings.Cut(entry, ",")
		if !ok || version != "v1" || b64Sig == "" {
			continue
		}
		validVersionFound = true
		receivedMAC, err := base64.StdEncoding.DecodeString(b64Sig)
		if err != nil {
			continue
		}
		for _, expected := range expectedMACs {
			if hmac.Equal(receivedMAC, expected) {
				return nil
			}
		}
	}

	if !validVersionFound {
		return &APIError{
			Code:      control.ErrorCodeMessageInvalid,
			RawCode:   string(control.ErrorCodeMessageInvalid),
			Type:      "sdk.webhook_signature_invalid",
			Message:   "webhook-signature header contains no v1 signatures",
			Retryable: false,
		}
	}

	return &APIError{
		Code:      control.ErrorCodeTokenInvalid,
		RawCode:   string(control.ErrorCodeTokenInvalid),
		Type:      "sdk.webhook_signature_invalid",
		Message:   "webhook HMAC-SHA256 signature verification failed",
		Retryable: false,
	}
}

// VerifyWebhookRequest extracts the Standard Webhooks headers from headers (case-insensitively,
// even when headers were constructed as a non-canonical map literal) and verifies rawPayload.
func VerifyWebhookRequest(headers http.Header, rawPayload []byte, secret string, opts ...WebhookVerifyOptions) error {
	return VerifyWebhookSignature(
		rawPayload,
		getHeaderCaseInsensitive(headers, WebhookIDHeader),
		getHeaderCaseInsensitive(headers, WebhookTimestampHeader),
		getHeaderCaseInsensitive(headers, WebhookSignatureHeader),
		secret,
		opts...,
	)
}

func getHeaderCaseInsensitive(headers http.Header, name string) string {
	if headers == nil {
		return ""
	}
	if v := headers.Get(name); v != "" {
		return v
	}
	for k, vals := range headers {
		if strings.EqualFold(k, name) && len(vals) > 0 {
			return vals[0]
		}
	}
	return ""
}

// ParseWebhookEvent verifies rawPayload against headers and secret, then decodes the WebhookEvent envelope.
func ParseWebhookEvent(headers http.Header, rawPayload []byte, secret string, opts ...WebhookVerifyOptions) (WebhookEvent, error) {
	if err := VerifyWebhookRequest(headers, rawPayload, secret, opts...); err != nil {
		return WebhookEvent{}, err
	}
	var evt WebhookEvent
	if err := json.Unmarshal(rawPayload, &evt); err != nil {
		return WebhookEvent{}, NewResponseInvalidError("failed decoding webhook event payload: "+err.Error(), 0, "")
	}
	if evt.EventID == "" || evt.EventType == "" {
		return WebhookEvent{}, NewResponseInvalidError("webhook event payload is missing event_id or event_type", 0, "")
	}
	return evt, nil
}

func decodeWebhookSecret(raw string) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, NewInvalidInputError("webhook signing secret must not be empty", control.ErrorCodeMessageInvalid)
	}
	if strings.HasPrefix(trimmed, WebhookSecretPrefix) {
		b64 := strings.TrimPrefix(trimmed, WebhookSecretPrefix)
		if b64 == "" {
			return nil, NewInvalidInputError("webhook signing secret after whsec_ prefix is empty", control.ErrorCodeMessageInvalid)
		}
		decoded, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			decoded, err = base64.RawStdEncoding.DecodeString(b64)
			if err != nil {
				return nil, NewInvalidInputError("webhook signing secret is not valid base64", control.ErrorCodeMessageInvalid)
			}
		}
		if len(decoded) == 0 {
			return nil, NewInvalidInputError("decoded webhook signing secret is empty", control.ErrorCodeMessageInvalid)
		}
		return decoded, nil
	}
	return []byte(trimmed), nil
}

func computeWebhookMAC(key []byte, webhookID, webhookTimestamp string, rawPayload []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(webhookID))
	mac.Write([]byte("."))
	mac.Write([]byte(webhookTimestamp))
	mac.Write([]byte("."))
	mac.Write(rawPayload)
	return mac.Sum(nil)
}
