package onesay

import (
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"time"
)

const (
	// ControlMaxResponseBytes is the default 1 MiB response body limit for Control API endpoints.
	ControlMaxResponseBytes int64 = 1 << 20
	// RTCAndGuestMaxResponseBytes is the strict 64 KiB response body limit for RTC and Guest endpoints.
	RTCAndGuestMaxResponseBytes int64 = 64 << 10
	// DefaultHTTPTimeout is the default per-request Control API HTTP timeout.
	DefaultHTTPTimeout = 30 * time.Second
	// MaxHTTPTimeout is the upper bound for a single Control API HTTP request timeout.
	MaxHTTPTimeout = 120 * time.Second
)

// DefaultHTTPClient returns a bounded *http.Client with TLS 1.2+, sane connection pooling,
// and strict redirect refusal (preventing credential leakage across cross-host redirects).
// Client.Timeout and Transport.ResponseHeaderTimeout are intentionally left at 0 so per-call
// context deadlines (WithDefaultTimeout / WithRequestTimeout, up to MaxHTTPTimeout) govern
// request expiry uniformly without premature 25s/30s truncation.
func DefaultHTTPClient() *http.Client {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: 0,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	}
	return &http.Client{
		Transport:     transport,
		Timeout:       0,
		CheckRedirect: refuseRedirects,
	}
}

func refuseRedirects(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

// ReadBoundedBody reads at most limit bytes from r using io.LimitReader(r, limit+1).
// If the stream contains more than limit bytes, ReadBoundedBody returns NewResponseTooLargeError.
func ReadBoundedBody(r io.Reader, limit int64, status int, requestID string) ([]byte, error) {
	if limit < 1 {
		return nil, NewInvalidInputError("maxResponseBytes must be >= 1")
	}
	limited := io.LimitReader(r, limit+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, NewNetworkError("failed reading response body", true, err)
	}
	if int64(len(data)) > limit {
		return nil, NewResponseTooLargeError(limit, status, requestID)
	}
	return data, nil
}
