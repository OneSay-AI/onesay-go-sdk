package onesay_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	onesay "github.com/OneSay-AI/onesay-go-sdk"
	"github.com/OneSay-AI/onesay-go-sdk/control"
)

func TestGeneratedRegistryIntegrityAndImmutability(t *testing.T) {
	if control.SpecSHA256 == "" || len(control.SpecSHA256) != 64 {
		t.Fatalf("unexpected SpecSHA256: %q", control.SpecSHA256)
	}
	if control.Production().BaseURL != "https://api.onesay.com" {
		t.Fatalf("unexpected Production BaseURL: %q", control.Production().BaseURL)
	}
	if onesay.DefaultEnvironment().BaseURL != "https://api.onesay.com" {
		t.Fatalf("unexpected DefaultEnvironment BaseURL: %q", onesay.DefaultEnvironment().BaseURL)
	}

	opsMap := control.OperationsMap()
	allOps := control.AllOperations()
	if len(opsMap) != control.OperationCount || len(allOps) != control.OperationCount {
		t.Fatalf("operation count mismatch: map=%d slice=%d const=%d", len(opsMap), len(allOps), control.OperationCount)
	}
	errMap := control.ErrorCodesMap()
	if len(errMap) != control.ErrorCodeCount {
		t.Fatalf("error code count mismatch: map=%d const=%d", len(errMap), control.ErrorCodeCount)
	}

	// Verify defensive copy isolation on generated maps and slices.
	devSpec, ok := control.LookupOperation(control.OperationStartDeviceAgentCall)
	if !ok || !devSpec.IsDevicePrincipal || devSpec.AdmitsRegistryDigest {
		t.Fatalf("unexpected startDeviceAgentCall metadata: %+v", devSpec)
	}
	origParam := devSpec.PathParams[0]
	devSpec.PathParams[0] = "tampered"
	again, _ := control.LookupOperation(control.OperationStartDeviceAgentCall)
	if again.PathParams[0] != origParam {
		t.Fatalf("LookupOperation leaked PathParams mutation: %v", again.PathParams)
	}

	delete(opsMap, control.OperationJoinAgentCall)
	if _, ok := control.LookupOperation(control.OperationJoinAgentCall); !ok {
		t.Fatalf("OperationsMap delete mutated package state")
	}

	// Verify Custom URL validation & retired legacy domain rejection.
	custom, err := onesay.Custom("HTTPS://REGIONAL.EXAMPLE.INVALID/proxy/v1/")
	if err != nil || custom.BaseURL != "https://regional.example.invalid/proxy" {
		t.Fatalf("unexpected Custom URL: %+v (err=%v)", custom, err)
	}
	legacy := strings.Join([]string{"onesay", "io"}, ".")
	for _, bad := range []string{
		"", "   ", "http://api.onesay.com", "ftp://api.onesay.com",
		"https://user:pass@regional.example.invalid", "https://api.onesay.com?x=1",
		"https://api.onesay.com#frag", "https://" + legacy, "https://api." + legacy + "/v1",
	} {
		if _, err := onesay.Custom(bad); err == nil {
			t.Fatalf("expected error for Custom(%q)", bad)
		}
	}
}

func TestClientRejectsServerAPIKeyAtConstructionAndOnTokenProvider(t *testing.T) {
	fakeLiveKey := strings.Join([]string{"osp", "live", "demo0123456789abcdef"}, "_")
	fakeDevKey := strings.Join([]string{"osp", "dev", "demo0123456789abcdef"}, "_")
	fakeGenericKey := "osp_" + "arbitrary_server_secret"

	forbiddenVariants := []string{
		fakeLiveKey,
		fakeDevKey,
		fakeGenericKey,
		"  " + fakeLiveKey + "  ",
		"OSP_" + "live_demo0123456789",
		"Osp_" + "live_demo0123456789",
		"Bearer " + fakeLiveKey,
		"bearer " + fakeLiveKey,
		"  Bearer   " + "OSP_" + "dev_demo0123456789  ",
		"Bearer bearer " + fakeLiveKey,
	}

	for _, key := range forbiddenVariants {
		if !onesay.IsForbiddenServerAPIKey(key) {
			t.Fatalf("expected IsForbiddenServerAPIKey(%q) == true", key)
		}
		_, err := onesay.NewClient(onesay.WithBearerToken(key))
		var apiErr *onesay.APIError
		if !errors.As(err, &apiErr) || apiErr.Type != "sdk.forbidden_server_credential" || apiErr.Code != control.ErrorCodeTokenInvalid {
			t.Fatalf("expected forbidden server credential error for %q, got %v", key, err)
		}
	}

	// Malformed bearer token containing internal whitespace must be rejected.
	if _, err := onesay.NewClient(onesay.WithBearerToken("short lived token")); err == nil {
		t.Fatal("expected bearer token with internal whitespace to be rejected")
	}

	// TokenProvider returning any osp_* variant (including Bearer-prefixed / mixed-case) must be rejected before any HTTP call.
	var httpCalled atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpCalled.Store(true)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	env := onesay.MustCustom(srv.URL)
	for _, providerKey := range []string{fakeLiveKey, "  " + fakeLiveKey + "  ", "Osp_" + "live_demo0123456789", "Bearer " + fakeLiveKey, "bearer " + fakeLiveKey} {
		providerKey := providerKey
		client, err := onesay.NewClient(
			onesay.WithEnvironment(env),
			onesay.WithHTTPClient(srv.Client()),
			onesay.WithTokenProvider(func(ctx context.Context) (string, error) {
				return providerKey, nil
			}),
		)
		if err != nil {
			t.Fatalf("unexpected NewClient error: %v", err)
		}

		_, err = client.GetRTCConnection(context.Background(), "conn_demo_1")
		var apiErr *onesay.APIError
		if !errors.As(err, &apiErr) || apiErr.Type != "sdk.forbidden_server_credential" {
			t.Fatalf("expected forbidden server credential error from provider(%q), got %v", providerKey, err)
		}
	}
	if httpCalled.Load() {
		t.Fatal("HTTP request must NOT be sent when TokenProvider returns an osp_* secret")
	}
}

func TestServerClientPermitsAPIKeyAndSendsProtocolHeaders(t *testing.T) {
	fakeServerKey := strings.Join([]string{"osp", "live", "server9876543210"}, "_")
	var gotAuth, gotDigest, gotIdem, gotDeleg string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotDigest = r.Header.Get(control.RegistryDigestHeader)
		gotIdem = r.Header.Get(control.IdempotencyKeyHeader)
		gotDeleg = r.Header.Get(control.DelegationIDHeader)
		w.Header().Set(control.RequestIDHeader, "req_srv_test_1")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"data":{"connection_id":"conn_demo_1","room_id":"room_demo_1","participant_id":"part_demo_1","app_session_id":"appsess_demo_1","service_kind":"voice_agent","connection_generation":1,"state":"active","expires_at":"2026-12-08T12:00:00Z","connection_material":{"type":"livekit.v1","server_url":"wss://realtime.onesay.com","access_token":"hdr.payload.sig","expires_at":"2026-12-08T12:00:00Z"},"capabilities":{"audio":true,"data_packets":true,"data_tracks":false,"e2ee":false}}}`))
	}))
	defer srv.Close()

	srvClient, err := onesay.NewServerClient(
		onesay.WithServerEnvironment(onesay.MustCustom(srv.URL)),
		onesay.WithServerHTTPClient(srv.Client()),
		onesay.WithServerAPIKey(fakeServerKey),
		onesay.WithServerContractProtocol(6),
	)
	if err != nil {
		t.Fatalf("NewServerClient failed: %v", err)
	}

	resp, err := srvClient.CreateRTCConnection(
		context.Background(),
		control.RTCConnectionCreateRequest{RoomID: "room_demo_1", AppSessionID: "appsess_demo_1"},
		onesay.WithDelegationID("dlg_demo_1"),
	)
	if err != nil {
		t.Fatalf("CreateRTCConnection failed: %v", err)
	}
	if resp.Data.Admitted == nil || resp.Data.Admitted.ConnectionID != "conn_demo_1" || resp.RequestID != "req_srv_test_1" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if gotAuth != "Bearer "+fakeServerKey {
		t.Fatalf("expected server Authorization header, got %q", gotAuth)
	}
	p6, _ := control.LookupContractProtocol(6)
	if gotDigest != p6.Digest {
		t.Fatalf("expected protocol 6 digest %q, got %q", p6.Digest, gotDigest)
	}
	if !onesay.IsValidIdempotencyKey(gotIdem) {
		t.Fatalf("expected valid auto-generated Idempotency-Key, got %q", gotIdem)
	}
	if gotDeleg != "dlg_demo_1" {
		t.Fatalf("expected OneSay-Delegation-Id header, got %q", gotDeleg)
	}
}

func TestProtocolDigestAndAnonymousHeaderInvariants(t *testing.T) {
	type capturedReq struct {
		path      string
		auth      string
		digest    string
		idemKey   string
		queryCode string
	}
	var mu sync.Mutex
	var captured []capturedReq

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		captured = append(captured, capturedReq{
			path:      r.URL.Path,
			auth:      r.Header.Get("Authorization"),
			digest:    r.Header.Get(control.RegistryDigestHeader),
			idemKey:   r.Header.Get(control.IdempotencyKeyHeader),
			queryCode: r.URL.Query().Get("user_code"),
		})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/agent-calls/join":
			_, _ = w.Write([]byte(`{"data":{"agent_call_link_id":"aclink_1","connection_id":"conn_1","room_id":"room_1","participant_id":"part_1","service_kind":"voice_agent","connection_generation":1,"state":"active","expires_at":"2026-12-08T12:00:00Z","connection_material":{"type":"livekit.v1","server_url":"wss://realtime.onesay.com","access_token":"hdr.payload.sig","expires_at":"2026-12-08T12:00:00Z"},"capabilities":{"audio":true,"data_packets":true,"data_tracks":false,"e2ee":false},"microphone_publication":{"publication_id":"pub_1","binding_material":{"type":"livekit.track","bind_handle":"h1","expires_at":"2026-12-08T12:00:00Z"}}}}`))
		case "/v1/agent-calls/visitor-consent/grant", "/v1/agent-calls/visitor-consent/withdraw":
			_, _ = w.Write([]byte(`{"data":{"visitor_content_consent_id":"vcc_1","room_id":"room_1","purpose":"content_delivery","state":"granted","consent_epoch":2,"updated_at":"2026-12-08T12:00:00Z"}}`))
		case "/v1/rtc/connections/conn_1":
			_, _ = w.Write([]byte(`{"data":{"connection_id":"conn_1","room_id":"room_1","participant_id":"part_1","app_session_id":"appsess_1","service_kind":"voice_agent","connection_generation":1,"state":"active","expires_at":"2026-12-08T12:00:00Z"}}`))
		case "/v1/devices/dev_1/agent-calls":
			_, _ = w.Write([]byte(`{"data":[]}`))
		case "/v1/device-pairings/lookup":
			_, _ = w.Write([]byte(`{"data":{"session_id":"pair_1","status":"pending","board_family":"esp32s3","hardware_short_id":"AB12","model":"mosaico","ownership_state":"unclaimed","expires_at":"2026-12-08T12:05:00Z","workspaces":[]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	// Even with a bearer token AND contractProtocol=6 configured on Client:
	// 1. Anonymous /v1/agent-calls/join MUST NEVER send Authorization (and without consent, omits Registry-Digest).
	// 2. Anonymous visitor-consent/grant & withdraw MUST NEVER send Authorization (and send Protocol 6 Registry-Digest).
	// 3. Non-declaration GetRTCConnection MUST NEVER send Registry-Digest.
	// 4. Device-principal GetDeviceAgentCall MUST NEVER send Registry-Digest.
	// 5. LookupDevicePairing (protocol 7) MUST NEVER auto-attach Registry-Digest while protocol 7 is unserved; once it is served it
	//    carries the client's declared digest, as every served operation that admits the declaration does.
	client, err := onesay.NewClient(
		onesay.WithEnvironment(onesay.MustCustom(srv.URL)),
		onesay.WithHTTPClient(srv.Client()),
		onesay.WithBearerToken("short_lived_user_token"),
		onesay.WithContractProtocol(6),
	)
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}

	ctx := context.Background()
	secret43 := strings.Repeat("A", 43)

	if _, err := client.JoinAgentCall(ctx, control.AgentCallJoinRequest{
		JoinSecret:  secret43,
		DisplayName: "Alice",
	}); err != nil {
		t.Fatalf("JoinAgentCall failed: %v", err)
	}
	if _, err := client.GrantVisitorContentConsent(ctx, control.VisitorConsentRequest{
		JoinSecret:   secret43,
		RejoinSecret: secret43,
	}); err != nil {
		t.Fatalf("GrantVisitorContentConsent failed: %v", err)
	}
	if _, err := client.WithdrawVisitorContentConsent(ctx, control.VisitorConsentWithdrawRequest{
		JoinSecret:   secret43,
		RejoinSecret: secret43,
	}); err != nil {
		t.Fatalf("WithdrawVisitorContentConsent failed: %v", err)
	}
	if _, err := client.GetRTCConnection(ctx, "conn_1"); err != nil {
		t.Fatalf("GetRTCConnection failed: %v", err)
	}
	if _, err := client.GetDeviceAgentCall(ctx, "dev_1"); err != nil {
		t.Fatalf("GetDeviceAgentCall failed: %v", err)
	}
	if _, err := client.LookupDevicePairing(ctx, "ab-12-oi"); err != nil {
		t.Fatalf("LookupDevicePairing failed: %v", err)
	}

	p6, _ := control.LookupContractProtocol(6)
	if len(captured) != 6 {
		t.Fatalf("expected 6 captured requests, got %d", len(captured))
	}

	// 0: joinAgentCall (anonymous, no consent -> zero Auth, zero Digest)
	if captured[0].auth != "" || captured[0].digest != "" || captured[0].idemKey == "" {
		t.Fatalf("joinAgentCall headers invalid: %+v", captured[0])
	}
	// 1: grantVisitorContentConsent (anonymous -> zero Auth, Protocol 6 Digest)
	if captured[1].auth != "" || captured[1].digest != p6.Digest {
		t.Fatalf("grantVisitorContentConsent headers invalid: %+v", captured[1])
	}
	// 2: withdrawVisitorContentConsent (anonymous -> zero Auth, Protocol 6 Digest)
	if captured[2].auth != "" || captured[2].digest != p6.Digest {
		t.Fatalf("withdrawVisitorContentConsent headers invalid: %+v", captured[2])
	}
	// 3: getRTCConnection (non-declaration -> Auth present, zero Digest)
	if captured[3].auth != "Bearer short_lived_user_token" || captured[3].digest != "" {
		t.Fatalf("getRTCConnection headers invalid: %+v", captured[3])
	}
	// 4: getDeviceAgentCall (device-principal -> Auth present, zero Digest)
	if captured[4].auth != "Bearer short_lived_user_token" || captured[4].digest != "" {
		t.Fatalf("getDeviceAgentCall headers invalid: %+v", captured[4])
	}
	// 5: lookupDevicePairing (protocol 7 -> Auth present, normalized code AB1201; zero Digest while v7 is unserved, the client's
	// declared protocol 6 Digest once it is served)
	wantPairingDigest := ""
	if p7, ok := control.LookupContractProtocol(7); ok && p7.Served {
		wantPairingDigest = p6.Digest
	}
	if captured[5].auth != "Bearer short_lived_user_token" || captured[5].digest != wantPairingDigest || captured[5].queryCode != "AB1201" {
		t.Fatalf("lookupDevicePairing headers/query invalid: %+v (want digest %q)", captured[5], wantPairingDigest)
	}

	// Explicitly passing Registry-Digest to a device-principal or non-declaration op must fail closed.
	if _, err := client.GetDeviceAgentCall(ctx, "dev_1", onesay.WithRegistryDigest(p6.Digest)); err == nil {
		t.Fatal("expected error passing Registry-Digest to device-principal op")
	}
	if _, err := client.GetRTCConnection(ctx, "conn_1", onesay.WithRegistryDigest(p6.Digest)); err == nil {
		t.Fatal("expected error passing Registry-Digest to non-declaration op")
	}
	// Passing legacy v5 digest to visitor consent must fail closed.
	p5, _ := control.LookupContractProtocol(5)
	if _, err := client.GrantVisitorContentConsent(ctx, control.VisitorConsentRequest{
		JoinSecret:   secret43,
		RejoinSecret: secret43,
	}, onesay.WithRegistryDigest(p5.Digest)); err == nil {
		t.Fatal("expected error passing v5 digest to visitor consent")
	}
}

func TestBoundedResponseLimitAndRedirectRefusalAndStructuredErrors(t *testing.T) {
	var redirectTargetHits atomic.Int32
	redirectTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectTargetHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer redirectTarget.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/rtc/connections/oversized":
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set(control.RequestIDHeader, "req_big_1")
			w.WriteHeader(http.StatusOK)
			// Exceed 64 KiB RTC limit.
			_, _ = w.Write(bytes.Repeat([]byte("a"), int(onesay.RTCAndGuestMaxResponseBytes)+128))
		case "/v1/rtc/connections/redirect302":
			w.Header().Set("Location", redirectTarget.URL+"/steal")
			w.WriteHeader(http.StatusFound)
		case "/v1/agent-calls/join":
			w.Header().Set("Location", redirectTarget.URL+"/steal-post")
			w.WriteHeader(http.StatusTemporaryRedirect)
		case "/v1/rtc/connections/err429":
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set(control.RequestIDHeader, "req_hdr_429")
			w.Header().Set("Retry-After", "3")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"code":"rate_limited","message":"Slow down","type":"quota_rate","request_id":"","retryable":true,"details":{"bucket":"rtc"}}}`))
		case "/v1/rtc/connections/slow_ok":
			time.Sleep(120 * time.Millisecond)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"connection_id":"slow_ok","room_id":"room_1","participant_id":"part_1","app_session_id":"appsess_1","service_kind":"voice_agent","connection_generation":1,"state":"active","expires_at":"2026-12-08T12:00:00Z"}}`))
		default:
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("plain text error"))
		}
	}))
	defer srv.Close()

	// Pass an unpatched srv.Client() (CheckRedirect == nil); NewClient must clone it,
	// enforce redirect refusal for both 302 and 307, and leave caller's original client untouched.
	callerHTTPClient := srv.Client()
	client, err := onesay.NewClient(
		onesay.WithEnvironment(onesay.MustCustom(srv.URL)),
		onesay.WithHTTPClient(callerHTTPClient),
		onesay.WithBearerToken("short_lived_token"),
		onesay.WithDefaultTimeout(50*time.Millisecond),
	)
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	if callerHTTPClient.CheckRedirect != nil {
		t.Fatal("NewClient must not mutate caller's *http.Client struct")
	}

	ctx := context.Background()

	// 1. Oversized body (> 64 KiB on RTC endpoint) must fail with sdk.response_too_large.
	_, err = client.GetRTCConnection(ctx, "oversized", onesay.WithRequestTimeout(2*time.Second))
	var apiErr *onesay.APIError
	if !errors.As(err, &apiErr) || apiErr.Type != "sdk.response_too_large" || apiErr.RequestID != "req_big_1" {
		t.Fatalf("expected sdk.response_too_large, got %v", err)
	}

	// 2. HTTP 302 GET redirect and HTTP 307 POST redirect must both be refused with zero hits to redirectTarget.
	_, err = client.GetRTCConnection(ctx, "redirect302", onesay.WithRequestTimeout(2*time.Second))
	if !errors.As(err, &apiErr) || apiErr.Type != "sdk.redirect_refused" || apiErr.Status != http.StatusFound {
		t.Fatalf("expected sdk.redirect_refused on 302, got %v", err)
	}
	_, err = client.JoinAgentCall(ctx, control.AgentCallJoinRequest{
		JoinSecret:  strings.Repeat("A", 43),
		DisplayName: "Alice",
	}, onesay.WithRequestTimeout(2*time.Second))
	if !errors.As(err, &apiErr) || apiErr.Type != "sdk.redirect_refused" || apiErr.Status != http.StatusTemporaryRedirect {
		t.Fatalf("expected sdk.redirect_refused on 307, got %v", err)
	}
	if redirectTargetHits.Load() != 0 {
		t.Fatalf("redirect target must receive 0 requests, got %d", redirectTargetHits.Load())
	}

	// 3. DefaultHTTPClient has zero fixed Client.Timeout / ResponseHeaderTimeout so per-request timeouts govern.
	defHC := onesay.DefaultHTTPClient()
	if defHC.Timeout != 0 {
		t.Fatalf("expected DefaultHTTPClient().Timeout == 0, got %s", defHC.Timeout)
	}
	if tr, ok := defHC.Transport.(*http.Transport); !ok || tr.ResponseHeaderTimeout != 0 {
		t.Fatalf("expected DefaultHTTPClient() ResponseHeaderTimeout == 0, got %#v", defHC.Transport)
	}
	// WithDefaultTimeout is 50ms, server sleeps 120ms:
	// - Without override -> times out (context.DeadlineExceeded).
	// - With WithRequestTimeout(1s) > WithDefaultTimeout(50ms) -> succeeds cleanly.
	if _, err := client.GetRTCConnection(ctx, "slow_ok"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected default 50ms timeout DeadlineExceeded, got %v", err)
	}
	slowResp, err := client.GetRTCConnection(ctx, "slow_ok", onesay.WithRequestTimeout(1*time.Second))
	if err != nil || slowResp.Data.ConnectionID != "slow_ok" {
		t.Fatalf("expected WithRequestTimeout(1s) > WithDefaultTimeout(50ms) to succeed, got resp=%+v err=%v", slowResp, err)
	}

	// 4. Structured error envelope decodes code, Retry-After, header request_id fallback, details, retryable.
	_, err = client.GetRTCConnection(ctx, "err429", onesay.WithRequestTimeout(2*time.Second))
	if !errors.As(err, &apiErr) || apiErr.Code != control.ErrorCodeRateLimited || !apiErr.Retryable ||
		apiErr.RequestID != "req_hdr_429" || apiErr.RetryAfterMs == nil || *apiErr.RetryAfterMs != 3000 ||
		string(apiErr.Details["bucket"]) != `"rtc"` {
		t.Fatalf("unexpected decoded 429 APIError: %+v", apiErr)
	}

	// 5. Plain-text 500 degrades cleanly into retryable service_unavailable.
	_, err = client.GetRTCConnection(ctx, "boom", onesay.WithRequestTimeout(2*time.Second))
	if !errors.As(err, &apiErr) || apiErr.Code != control.ErrorCodeServiceUnavailable || !apiErr.Retryable || apiErr.Status != 500 {
		t.Fatalf("unexpected plain 500 APIError: %+v", apiErr)
	}
}

func TestHardwarePairingQRParsingAndZeroSecretWireGuard(t *testing.T) {
	// Valid URLs with /pair, /cloud/pair/, ?code=, ?user_code=, Crockford lookalikes O/I/L, separators.
	p1, err := onesay.ParsePairingQRURL("https://developers.onesay.com/pair?code=ab-ol-i9")
	if err != nil {
		t.Fatalf("ParsePairingQRURL valid failed: %v", err)
	}
	if p1.UserCode != "AB0119" || p1.FormattedUserCode != "AB0-119" || p1.Path != "/pair" {
		t.Fatalf("unexpected parsed QR: %+v", p1)
	}

	p2, err := onesay.ParsePairingQRURL("https://portal.example.invalid/cloud/pair/?user_code=234·567", "portal.example.invalid")
	if err != nil {
		t.Fatalf("ParsePairingQRURL allowed host failed: %v", err)
	}
	if p2.UserCode != "234567" || p2.Path != "/cloud/pair" {
		t.Fatalf("unexpected parsed cloud QR: %+v", p2)
	}

	// Reject duplicate code / user_code parameters (anti-smuggling), bad schemes, credentials,
	// fragments, repeated path slashes, unsupported paths, 'U' letter, and disallowed hosts.
	badURLs := []string{
		"",
		"http://portal.example.invalid/pair?code=AB1234",
		"https://user:pass@portal.example.invalid/pair?code=AB1234",
		"https://portal.example.invalid/pair?code=AB1234#frag",
		"https://portal.example.invalid/pair?code=AB1234#",
		"https://portal.example.invalid/pair///?code=AB1234",
		"https://portal.example.invalid/cloud/pair//?code=AB1234",
		"https://portal.example.invalid/other?code=AB1234",
		"https://portal.example.invalid/pair?code=AB1234&code=CD5678",
		"https://portal.example.invalid/pair?code=AB1234&user_code=CD5678",
		"https://portal.example.invalid/pair?code=AB123U",
		"https://portal.example.invalid/pair?code=AB12",
		"https://portal.example.invalid/pair?code=AB1234;extra=1",
	}
	for _, bad := range badURLs {
		if _, err := onesay.ParsePairingQRURL(bad); err == nil {
			t.Fatalf("expected ParsePairingQRURL to reject %q", bad)
		}
	}
	if _, err := onesay.ParsePairingQRURL("https://other.example.invalid/pair?code=AB1234", "portal.example.invalid"); err == nil {
		t.Fatal("expected allowedHosts mismatch rejection")
	}

	// Companion pairing endpoints must reject responses leaking device_secret / device_code / provisioning_code / secret_hash.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"session_id":"s1","status":"claimed","device_secret":"leaked"}}`))
	}))
	defer srv.Close()

	client, err := onesay.NewClient(
		onesay.WithEnvironment(onesay.MustCustom(srv.URL)),
		onesay.WithHTTPClient(srv.Client()),
		onesay.WithBearerToken("short_lived_token"),
	)
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	_, err = client.ClaimDevicePairing(context.Background(), control.DevicePairingConfirmRequest{
		UserCode:      "ab1-234",
		WorkspaceMode: "personal_default",
	})
	var apiErr *onesay.APIError
	if !errors.As(err, &apiErr) || apiErr.Type != "sdk.pairing_secret_violation" {
		t.Fatalf("expected sdk.pairing_secret_violation, got %v", err)
	}
}

func TestWebhookHMACVerificationRotationAndReplayWindow(t *testing.T) {
	rawSecret1 := "whsec_" + base64.StdEncoding.EncodeToString([]byte("test-webhook-signing-key-primary-32b"))
	rawSecret2 := "whsec_" + base64.StdEncoding.EncodeToString([]byte("test-webhook-signing-key-rotated-32b"))

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	ts := now.Add(-30 * time.Second).Unix()
	webhookID := "msg_demo_12345"
	payload := []byte(`{"event_id":"evt_demo_1","event_type":"agent.session.ended","schema_version":"1","idempotency_key":"idem_demo_1","occurred_at":"2026-12-08T11:59:30Z","environment_id":"penv_demo_1","room_id":"room_demo_1","agent_execution_id":"aexec_demo_1","agent_call_link_id":null,"seq":1,"external_ids":{},"data":{"end_reason":"client_closed","duration_ms":4200}}`)

	sig1, err := onesay.SignWebhookPayload(rawSecret1, webhookID, ts, payload)
	if err != nil {
		t.Fatalf("SignWebhookPayload failed: %v", err)
	}
	sig2, err := onesay.SignWebhookPayload(rawSecret2, webhookID, ts, payload)
	if err != nil {
		t.Fatalf("SignWebhookPayload rotated failed: %v", err)
	}

	headers := http.Header{}
	headers.Set(onesay.WebhookIDHeader, webhookID)
	headers.Set(onesay.WebhookTimestampHeader, strconv.FormatInt(ts, 10))
	headers.Set(onesay.WebhookSignatureHeader, sig1+" "+sig2)

	// Valid primary secret & dual-signature header parses event cleanly.
	evt, err := onesay.ParseWebhookEvent(headers, payload, rawSecret1, onesay.WebhookVerifyOptions{
		Tolerance: 5 * time.Minute,
		Now:       now,
	})
	if err != nil {
		t.Fatalf("ParseWebhookEvent failed: %v", err)
	}
	if evt.EventID != "evt_demo_1" || evt.EventType != "agent.session.ended" {
		t.Fatalf("unexpected parsed webhook event: %+v", evt)
	}

	// Valid against rotated secret in dual-signature header.
	if err := onesay.VerifyWebhookRequest(headers, payload, rawSecret2, onesay.WebhookVerifyOptions{Now: now}); err != nil {
		t.Fatalf("VerifyWebhookRequest with rotated secret failed: %v", err)
	}

	// Non-canonical lowercase http.Header map literal must verify cleanly,
	// and SignWebhookPayload must reject non-positive timestamps and trim webhookID.
	nonCanonicalHeaders := http.Header{
		"webhook-id":        []string{webhookID},
		"webhook-timestamp": []string{strconv.FormatInt(ts, 10)},
		"webhook-signature": []string{sig1},
	}
	if err := onesay.VerifyWebhookRequest(nonCanonicalHeaders, payload, rawSecret1, onesay.WebhookVerifyOptions{Now: now}); err != nil {
		t.Fatalf("VerifyWebhookRequest with lowercase map literal failed: %v", err)
	}
	if _, err := onesay.SignWebhookPayload(rawSecret1, webhookID, 0, payload); err == nil {
		t.Fatal("expected SignWebhookPayload to reject timestamp <= 0")
	}
	trimmedSig, err := onesay.SignWebhookPayload(rawSecret1, "  "+webhookID+"  ", ts, payload)
	if err != nil || trimmedSig != sig1 {
		t.Fatalf("expected SignWebhookPayload to trim webhookID whitespace: got=%q want=%q err=%v", trimmedSig, sig1, err)
	}

	// Tampered body must fail constant-time HMAC verification.
	tampered := bytes.Replace(payload, []byte("client_closed"), []byte("agent_ended"), 1)
	if err := onesay.VerifyWebhookRequest(headers, tampered, rawSecret1, onesay.WebhookVerifyOptions{Now: now}); err == nil {
		t.Fatal("expected tampered webhook payload to fail HMAC verification")
	}

	// Replay outside tolerance window must fail.
	staleNow := now.Add(10 * time.Minute)
	err = onesay.VerifyWebhookRequest(headers, payload, rawSecret1, onesay.WebhookVerifyOptions{
		Tolerance: 5 * time.Minute,
		Now:       staleNow,
	})
	var apiErr *onesay.APIError
	if !errors.As(err, &apiErr) || apiErr.Type != "sdk.webhook_timestamp_out_of_range" {
		t.Fatalf("expected webhook timestamp out-of-range error, got %v", err)
	}

	// Disabling timestamp check still verifies HMAC strictly.
	if err := onesay.VerifyWebhookRequest(headers, payload, rawSecret1, onesay.WebhookVerifyOptions{DisableTimestampCheck: true}); err != nil {
		t.Fatalf("expected valid HMAC with DisableTimestampCheck=true, got %v", err)
	}

	// Concurrent verification safety under -race.
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := onesay.VerifyWebhookRequest(headers, payload, rawSecret1, onesay.WebhookVerifyOptions{Now: now}); err != nil {
				t.Errorf("concurrent verify failed: %v", err)
			}
		}()
	}
	wg.Wait()
}

func TestCanonicalJSONEdgeCases(t *testing.T) {
	// Key ordering by UTF-8 byte order, control escapes, < > &, U+2028/U+2029, __proto__ preserved.
	input := `{"z":1,"__proto__":"ordinary","a":"<tag>&>\n\t\b\f\r\u0001\u2028\u2029","b":0}`
	got, err := onesay.CanonicalJSONBytes([]byte(input))
	if err != nil {
		t.Fatalf("CanonicalJSONBytes failed: %v", err)
	}
	want := `{"__proto__":"ordinary","a":"\u003ctag\u003e\u0026\u003e\n\t\b\f\r\u0001\u2028\u2029","b":0,"z":1}`
	if got != want {
		t.Fatalf("CanonicalJSON mismatch:\n got: %s\nwant: %s", got, want)
	}

	// Strict Consent mode rejects negatives, floats, and integers above 2^53-1.
	for _, bad := range []string{`{"x":-1}`, `{"x":1.5}`, `{"x":-0}`, `{"x":9007199254740992}`} {
		if _, err := onesay.CanonicalJSONBytes([]byte(bad)); err == nil {
			t.Fatalf("expected strict Consent canonicalization to reject %s", bad)
		}
	}

	// Reject invalid UTF-8 strings in CanonicalJSON (value and map key).
	badUTF8 := string([]byte{0xff, 0xfe})
	if _, err := onesay.CanonicalJSON(badUTF8); err == nil {
		t.Fatal("expected CanonicalJSON to reject invalid UTF-8 string value")
	}
	if _, err := onesay.CanonicalJSON(map[string]string{badUTF8: "ok"}); err == nil {
		t.Fatal("expected CanonicalJSON to reject invalid UTF-8 map key")
	}

	// Verify Retry-After HTTP-date parsing.
	ref := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	futureDate := ref.Add(4 * time.Second).Format(http.TimeFormat)
	ms := onesay.ParseRetryAfterMs(futureDate, ref)
	if ms == nil || *ms != 4000 {
		t.Fatalf("expected 4000ms from HTTP-date Retry-After, got %v", ms)
	}
	var dummy json.RawMessage
	_ = dummy
}
