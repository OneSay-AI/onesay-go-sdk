// Package onesay provides the OneSay Control API client, server client,
// canonical JSON and Consent SHA-256 helpers, RFC 8628 hardware pairing utilities,
// and Standard Webhooks HMAC-SHA256 verification.
//
// Generated OpenAPI operation descriptors, error codes, environment constructors,
// and request/response models live in subpackage github.com/OneSay-AI/onesay-go-sdk/control.
// Pre-join LiveKit TokenSource composition, monotonic visitor consent tracking,
// optional E2EE media keys read at join and on server rotation notices, and post-disconnect diagnosis live in
// github.com/OneSay-AI/onesay-go-sdk/rtc.
package onesay

import "github.com/OneSay-AI/onesay-go-sdk/control"

// Production returns the default multi-region OneSay Production Control API environment.
func Production() control.Environment {
	return control.Production()
}

// DefaultEnvironment returns the default OneSay Production environment.
func DefaultEnvironment() control.Environment {
	return control.DefaultEnvironment()
}

// Custom validates and creates an Environment targeting a custom Control API root URL.
func Custom(rawURL string) (control.Environment, error) {
	return control.Custom(rawURL)
}

// MustCustom validates rawURL via Custom and panics if invalid.
func MustCustom(rawURL string) control.Environment {
	return control.MustCustom(rawURL)
}
