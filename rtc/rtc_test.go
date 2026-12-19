package rtc_test

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	onesay "github.com/OneSay-AI/onesay-go-sdk"
	"github.com/OneSay-AI/onesay-go-sdk/control"
	"github.com/OneSay-AI/onesay-go-sdk/rtc"
)

func buildTestJWT(t *testing.T, payload map[string]any) string {
	t.Helper()
	hdrBytes, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	payBytes, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal jwt payload: %v", err)
	}
	h := base64.RawURLEncoding.EncodeToString(hdrBytes)
	p := base64.RawURLEncoding.EncodeToString(payBytes)
	s := base64.RawURLEncoding.EncodeToString([]byte("test-signature-segment"))
	return h + "." + p + "." + s
}

func TestGuestModeRejoinRotationConsentAndZeroWallClockJWTExpiry(t *testing.T) {
	joinSecret := strings.Repeat("J", 43)
	rejoinSecret1 := strings.Repeat("R", 43)
	rejoinSecret2 := strings.Repeat("S", 43)

	// Deliberately mint a JWT with an exp claim far in the past (year 2000):
	// Redline 4 guarantees the SDK NEVER rejects tokens against the local wall clock.
	pastExpJWT := buildTestJWT(t, map[string]any{
		"sub": "part_demo_guest",
		"exp": 946684800,
		"attributes": map[string]string{
			rtc.ConsentAttrContentDelivery: "denied",
			rtc.ConsentAttrEpoch:           "1",
		},
	})

	var mu sync.Mutex
	var joinRequests []control.AgentCallJoinRequest
	var grantRequests []control.VisitorConsentRequest
	var withdrawRequests []control.VisitorConsentWithdrawRequest
	var joinCallCount int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("anonymous endpoint %s unexpectedly received Authorization header", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/agent-calls/join":
			var req control.AgentCallJoinRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			mu.Lock()
			joinCallCount++
			callNum := joinCallCount
			joinRequests = append(joinRequests, req)
			mu.Unlock()

			// First call fails transiently (503) to verify retry STILL sends initial visitor_content_consent.
			if callNum == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":{"code":"service_unavailable","message":"try again","type":"resource","request_id":"req_1","retryable":true}}`))
				return
			}
			nextRejoin := rejoinSecret1
			if callNum >= 3 {
				nextRejoin = rejoinSecret2
			}
			resp := map[string]any{
				"data": map[string]any{
					"agent_call_link_id":    "aclink_demo_1",
					"connection_id":         "conn_demo_1",
					"room_id":               "room_demo_1",
					"participant_id":        "part_demo_guest",
					"service_kind":          "voice_agent",
					"connection_generation": callNum,
					"state":                 "active",
					"expires_at":            "2000-01-01T00:00:00Z",
					"connection_material": map[string]any{
						"type":         "livekit.v1",
						"server_url":   "wss://realtime.onesay.com",
						"access_token": pastExpJWT,
						"expires_at":   "2000-01-01T00:00:00Z",
					},
					"capabilities": map[string]any{
						"audio": true, "data_packets": true, "data_tracks": false, "e2ee": false,
					},
					"microphone_publication": map[string]any{
						"publication_id": "pub_demo_1",
						"binding_material": map[string]any{
							"type": "livekit.track", "bind_handle": "h1", "expires_at": "2000-01-01T00:00:00Z",
						},
					},
					"rejoin_secret": nextRejoin,
				},
			}
			_ = json.NewEncoder(w).Encode(resp)

		case "/v1/agent-calls/visitor-consent/grant":
			var req control.VisitorConsentRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			mu.Lock()
			grantRequests = append(grantRequests, req)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"data":{"visitor_content_consent_id":"vcc_1","room_id":"room_demo_1","purpose":"content_delivery","state":"granted","consent_epoch":2,"notice_version":"v1","updated_at":"2026-12-08T12:00:00Z"}}`))

		case "/v1/agent-calls/visitor-consent/withdraw":
			var req control.VisitorConsentWithdrawRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			mu.Lock()
			withdrawRequests = append(withdrawRequests, req)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"data":{"visitor_content_consent_id":"vcc_1","room_id":"room_demo_1","purpose":"content_delivery","state":"withdrawn","consent_epoch":2,"updated_at":"2026-12-08T12:01:00Z"}}`))
		}
	}))
	defer srv.Close()

	nv := "v1"
	ts, err := rtc.NewGuestTokenSource(rtc.GuestConfig{
		Environment:    onesay.MustCustom(srv.URL),
		HasEnvironment: true,
		JoinSecret:     joinSecret,
		DisplayName:    "Visitor Alice",
		VisitorContentConsent: &control.VisitorContentConsentDecisionInput{
			Decision:      "granted",
			NoticeVersion: &nv,
		},
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewGuestTokenSource failed: %v", err)
	}

	ctx := context.Background()

	// Attempt 1 fails transiently with 503.
	if _, err := ts.Fetch(ctx); err == nil {
		t.Fatal("expected first transient 503 failure")
	}
	if ts.HasCachedRejoinSecret() {
		t.Fatal("must not cache rejoin secret after failed join")
	}

	// Attempt 2 succeeds (still submitting initial visitor_content_consent!) and accepts past-exp JWT.
	mat1, err := ts.Fetch(ctx)
	if err != nil {
		t.Fatalf("second Fetch failed: %v", err)
	}
	if mat1.ServerURL != "wss://realtime.onesay.com" || mat1.ParticipantToken != pastExpJWT || mat1.RoomName != "room_demo_1" {
		t.Fatalf("unexpected TokenResponse: %+v", mat1)
	}
	if !ts.HasCachedRejoinSecret() {
		t.Fatal("expected rejoin_secret cached in memory")
	}

	// Attempt 3 (reconnect) sends rejoinSecret1 and omits initial visitor_content_consent, rotating to rejoinSecret2.
	if _, err := ts.Fetch(ctx); err != nil {
		t.Fatalf("reconnect Fetch failed: %v", err)
	}

	mu.Lock()
	if len(joinRequests) != 3 {
		t.Fatalf("expected 3 join requests, got %d", len(joinRequests))
	}
	if joinRequests[0].VisitorContentConsent == nil || joinRequests[1].VisitorContentConsent == nil {
		t.Fatal("failed initial join retry must preserve initial visitor_content_consent")
	}
	if joinRequests[2].RejoinSecret == nil || *joinRequests[2].RejoinSecret != rejoinSecret1 || joinRequests[2].VisitorContentConsent != nil {
		t.Fatalf("reconnect join request unexpected: %+v", joinRequests[2])
	}
	mu.Unlock()

	// Grant & withdraw consent via ConsentObserver + TokenSource using rotated rejoinSecret2.
	sm := rtc.NewConsentStateMachine()
	sm.ApplyJWT(mat1.ParticipantToken)
	if sm.EffectiveState() != control.VisitorContentConsentStateDenied || sm.EffectiveEpoch() != 1 {
		t.Fatalf("unexpected JWT consent seed: state=%s epoch=%d", sm.EffectiveState(), sm.EffectiveEpoch())
	}
	obs := rtc.NewConsentObserver(sm, ts)
	if _, err := obs.GrantVisitorConsent(ctx, "v1"); err != nil {
		t.Fatalf("GrantVisitorConsent failed: %v", err)
	}
	if sm.EffectiveState() != control.VisitorContentConsentStateGranted || sm.EffectiveEpoch() != 2 {
		t.Fatalf("expected granted epoch 2, got %s/%d", sm.EffectiveState(), sm.EffectiveEpoch())
	}
	if _, err := obs.WithdrawVisitorConsent(ctx); err != nil {
		t.Fatalf("WithdrawVisitorConsent failed: %v", err)
	}
	if sm.EffectiveState() != control.VisitorContentConsentStateWithdrawn || sm.EffectiveEpoch() != 2 {
		t.Fatalf("expected withdrawn epoch 2, got %s/%d", sm.EffectiveState(), sm.EffectiveEpoch())
	}

	mu.Lock()
	if len(grantRequests) != 1 || grantRequests[0].RejoinSecret != rejoinSecret2 {
		t.Fatalf("grant did not use rotated rejoin secret: %+v", grantRequests)
	}
	if len(withdrawRequests) != 1 || withdrawRequests[0].RejoinSecret != rejoinSecret2 {
		t.Fatalf("withdraw did not use rotated rejoin secret: %+v", withdrawRequests)
	}
	mu.Unlock()

	// ClearSecrets zeroes in-memory secrets and refuses subsequent fetches.
	ts.ClearSecrets()
	if !ts.IsCleared() || ts.HasCachedRejoinSecret() || ts.LastAdmission() != nil {
		t.Fatal("ClearSecrets did not clear state cleanly")
	}
	if _, err := ts.Fetch(ctx); err == nil {
		t.Fatal("expected Fetch after ClearSecrets to fail")
	}
}

func TestClearSecretsPreventsLateWriteBackUnderConcurrency(t *testing.T) {
	joinSecret := strings.Repeat("K", 43)
	rejoinSecret := strings.Repeat("M", 43)
	jwt := buildTestJWT(t, map[string]any{"sub": "part_1"})

	requestStarted := make(chan struct{})
	releaseResponse := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(requestStarted)
		select {
		case <-releaseResponse:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{
			"data": map[string]any{
				"agent_call_link_id":    "aclink_1",
				"connection_id":         "conn_1",
				"room_id":               "room_1",
				"participant_id":        "part_1",
				"service_kind":          "voice_agent",
				"connection_generation": 1,
				"state":                 "active",
				"expires_at":            "2026-12-08T12:00:00Z",
				"connection_material": map[string]any{
					"type": "livekit.v1", "server_url": "wss://realtime.onesay.com", "access_token": jwt, "expires_at": "2026-12-08T12:00:00Z",
				},
				"capabilities": map[string]any{"audio": true},
				"microphone_publication": map[string]any{
					"publication_id":   "pub_1",
					"binding_material": map[string]any{"type": "livekit.track", "bind_handle": "h1", "expires_at": "2026-12-08T12:00:00Z"},
				},
				"rejoin_secret": rejoinSecret,
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	ts, err := rtc.NewGuestTokenSource(rtc.GuestConfig{
		Environment:    onesay.MustCustom(srv.URL),
		HasEnvironment: true,
		JoinSecret:     joinSecret,
		DisplayName:    "Race Visitor",
		HTTPClient:     srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewGuestTokenSource failed: %v", err)
	}

	var fetchErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, fetchErr = ts.Fetch(context.Background())
	}()

	<-requestStarted
	ts.ClearSecrets()
	close(releaseResponse)
	<-done

	var apiErr *onesay.APIError
	if !errors.As(fetchErr, &apiErr) || apiErr.Type != "sdk.request_cancelled" {
		t.Fatalf("expected sdk.request_cancelled after ClearSecrets, got %v", fetchErr)
	}
	if ts.HasCachedRejoinSecret() || ts.LastAdmission() != nil {
		t.Fatal("late response must NEVER write rejoin_secret or lastAdmission back after ClearSecrets")
	}
}

func TestAuthenticatedModeHTTP202PollingAndDelegatedGuards(t *testing.T) {
	jwt := buildTestJWT(t, map[string]any{"sub": "part_auth"})
	var mu sync.Mutex
	var keysSeen []string
	var callCount int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		callCount++
		n := callCount
		keysSeen = append(keysSeen, r.Header.Get(control.IdempotencyKeyHeader))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if n <= 2 {
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"data":{"room_id":"room_auth_1","state":"preparing","retry_after_ms":99999}}`))
			return
		}
		w.WriteHeader(http.StatusCreated)
		resp := map[string]any{
			"data": map[string]any{
				"connection_id":         "conn_auth_1",
				"room_id":               "room_auth_1",
				"participant_id":        "part_auth",
				"app_session_id":        "appsess_auth_1",
				"service_kind":          "voice_agent",
				"connection_generation": 1,
				"state":                 "active",
				"expires_at":            "2026-12-08T12:00:00Z",
				"connection_material": map[string]any{
					"type": "livekit.v1", "server_url": "wss://realtime.onesay.com", "access_token": jwt, "expires_at": "2026-12-08T12:00:00Z",
				},
				"capabilities": map[string]any{"audio": true, "data_packets": true, "data_tracks": false, "e2ee": false},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client, err := onesay.NewClient(
		onesay.WithEnvironment(onesay.MustCustom(srv.URL)),
		onesay.WithHTTPClient(srv.Client()),
		onesay.WithBearerToken("short_lived_user_token"),
	)
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}

	var sleepDelays []time.Duration
	ts, err := rtc.NewAuthenticatedTokenSource(
		rtc.AuthenticatedConfig{
			Control:        client,
			RoomID:         "room_auth_1",
			AppSessionID:   "appsess_auth_1",
			IdempotencyKey: "auth-base-key-01",
		},
		rtc.WithSleepFunc(func(ctx context.Context, d time.Duration) error {
			sleepDelays = append(sleepDelays, d)
			return nil
		}),
	)
	if err != nil {
		t.Fatalf("NewAuthenticatedTokenSource failed: %v", err)
	}

	// Connect via LiveKitRoomConnector bridge without outer timeout wrapping.
	type fakeRoom struct {
		url   string
		token string
	}
	room, mat, err := rtc.ConnectWithTokenSource(context.Background(), ts, func(serverURL, participantToken string) (*fakeRoom, error) {
		return &fakeRoom{url: serverURL, token: participantToken}, nil
	}, "Auth User")
	if err != nil {
		t.Fatalf("ConnectWithTokenSource failed: %v", err)
	}
	if room.url != "wss://realtime.onesay.com" || room.token != jwt || mat.ParticipantName != "Auth User" {
		t.Fatalf("unexpected room/material: room=%+v mat=%+v", room, mat)
	}
	if len(keysSeen) != 3 || keysSeen[0] != "auth-base-key-01" || keysSeen[1] != "auth-base-key-01:ready-1" || keysSeen[2] != "auth-base-key-01:ready-2" {
		t.Fatalf("unexpected HTTP 202 retry idempotency keys: %v", keysSeen)
	}
	if len(sleepDelays) != 2 || sleepDelays[0] != 5*time.Second || sleepDelays[1] != 5*time.Second {
		t.Fatalf("expected retry_after_ms clamped to 5s, got %v", sleepDelays)
	}

	// Delegated connection MUST require explicit idempotencyKey.
	delegTS, err := rtc.NewAuthenticatedTokenSource(rtc.AuthenticatedConfig{
		Control:      client,
		RoomID:       "room_auth_1",
		AppSessionID: "appsess_auth_1",
		DelegationID: "dlg_demo_1",
	})
	if err != nil {
		t.Fatalf("NewAuthenticatedTokenSource delegated failed: %v", err)
	}
	if _, err := delegTS.Fetch(context.Background()); err == nil {
		t.Fatal("expected delegated fetch without explicit idempotencyKey to fail")
	}

	// Long 255-byte key must surface sdk.rtc_room_preparing BEFORE sleeping on HTTP 202.
	callCount = 0
	var sleptOnOverflow bool
	overflowTS, _ := rtc.NewAuthenticatedTokenSource(
		rtc.AuthenticatedConfig{
			Control:        client,
			RoomID:         "room_auth_1",
			AppSessionID:   "appsess_auth_1",
			IdempotencyKey: strings.Repeat("x", 250),
		},
		rtc.WithSleepFunc(func(ctx context.Context, d time.Duration) error {
			sleptOnOverflow = true
			return nil
		}),
	)
	_, err = overflowTS.Fetch(context.Background())
	var apiErr *onesay.APIError
	if !errors.As(err, &apiErr) || apiErr.Type != "sdk.rtc_room_preparing" || !apiErr.Retryable {
		t.Fatalf("expected retryable sdk.rtc_room_preparing on 255-byte overflow, got %v", err)
	}
	if sleptOnOverflow {
		t.Fatal("must check 255-byte overflow BEFORE sleeping")
	}
}

func TestDeviceModeZeroRegistryDigestHTTP202AndFetchCallEndReason(t *testing.T) {
	jwt := buildTestJWT(t, map[string]any{"sub": "dev_demo_1"})
	var attempts atomic.Int32
	var receivedProfile string
	var sawDigestHeader atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(control.RegistryDigestHeader) != "" {
			sawDigestHeader.Store(true)
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && r.URL.Path == "/v1/devices/dev_demo_1/agent-calls" {
			var body control.DeviceAgentCallStartRequest
			_ = json.NewDecoder(r.Body).Decode(&body)
			receivedProfile = body.AgentProfile
			n := attempts.Add(1)
			if n == 1 {
				w.WriteHeader(http.StatusAccepted)
				_, _ = w.Write([]byte(`{"data":{"room_id":"room_dev_1","state":"preparing","retry_after_ms":25}}`))
				return
			}
			w.WriteHeader(http.StatusCreated)
			resp := map[string]any{
				"data": map[string]any{
					"room_id":        "room_dev_1",
					"app_session_id": "appsess_dev_1",
					"connection": map[string]any{
						"connection_id":         "conn_dev_1",
						"room_id":               "room_dev_1",
						"participant_id":        "dev_demo_1",
						"app_session_id":        "appsess_dev_1",
						"service_kind":          "voice_agent",
						"connection_generation": 1,
						"state":                 "active",
						"expires_at":            "2026-12-08T12:00:00Z",
						"connection_material": map[string]any{
							"type": "livekit.v1", "server_url": "ws://127.0.0.1:7880", "access_token": jwt, "expires_at": "2026-12-08T12:00:00Z",
						},
						"capabilities": map[string]any{"audio": true, "data_packets": true, "data_tracks": false, "e2ee": false},
					},
					"publication": map[string]any{
						"publication_id":         "pub_dev_1",
						"signal_id":              "sig_1",
						"room_id":                "room_dev_1",
						"participant_id":         "dev_demo_1",
						"source_id":              "src_1",
						"connection_id":          "conn_dev_1",
						"connection_generation":  1,
						"publication_generation": 1,
						"profile":                "audio.opus.v1",
						"media_direction":        "publish",
						"desired_state":          "active",
						"state":                  "active",
						"authority_expires_at":   "2026-12-08T12:00:00Z",
						"binding_material":       map[string]any{"type": "livekit.track", "bind_handle": "h1", "expires_at": "2026-12-08T12:00:00Z"},
					},
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v1/devices/dev_demo_1/agent-calls" {
			_, _ = w.Write([]byte(`{"data":[{"id":"call_1","state":"ended","room_id":"room_dev_1","end_reason":"budget_exceeded"}]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	tokenProvider := func(ctx context.Context) (string, error) { return "device_access_token_short", nil }
	ts, err := rtc.NewDeviceTokenSource(
		rtc.DeviceConfig{
			Environment:         onesay.MustCustom(srv.URL),
			HasEnvironment:      true,
			DeviceID:            "dev_demo_1",
			DeviceTokenProvider: tokenProvider,
			HTTPClient:          srv.Client(),
		},
		rtc.WithSleepFunc(func(ctx context.Context, d time.Duration) error { return nil }),
	)
	if err != nil {
		t.Fatalf("NewDeviceTokenSource failed: %v", err)
	}

	mat, err := ts.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Device Fetch failed: %v", err)
	}
	if mat.ServerURL != "ws://127.0.0.1:7880" || mat.RoomName != "room_dev_1" {
		t.Fatalf("unexpected device TokenResponse: %+v", mat)
	}
	if receivedProfile != rtc.DefaultDeviceAgentProfile {
		t.Fatalf("expected default device agent profile %q, got %q", rtc.DefaultDeviceAgentProfile, receivedProfile)
	}
	if sawDigestHeader.Load() {
		t.Fatal("Device-principal endpoint MUST NEVER receive OneSay-Registry-Digest")
	}

	// Post-disconnect diagnosis helper surfaces business end_reason ("budget_exceeded").
	devClient, _ := onesay.NewClient(
		onesay.WithEnvironment(onesay.MustCustom(srv.URL)),
		onesay.WithHTTPClient(srv.Client()),
		onesay.WithTokenProvider(tokenProvider),
	)
	diag, err := rtc.FetchCallEndReason(context.Background(), devClient, rtc.CallEndDiagnosisRequest{
		DeviceID: "dev_demo_1",
		RoomID:   "room_dev_1",
	})
	if err != nil {
		t.Fatalf("FetchCallEndReason failed: %v", err)
	}
	if diag.EndReason != "budget_exceeded" || diag.State != "ended" {
		t.Fatalf("unexpected CallEndDiagnosis: %+v", diag)
	}

	// When RoomID is explicitly provided and not found, must NOT return an unrelated call's EndReason.
	missDiag, err := rtc.FetchCallEndReason(context.Background(), devClient, rtc.CallEndDiagnosisRequest{
		DeviceID: "dev_demo_1",
		RoomID:   "room_unrelated_999",
	})
	if err != nil {
		t.Fatalf("FetchCallEndReason miss failed: %v", err)
	}
	if missDiag.RoomID != "room_unrelated_999" || missDiag.EndReason != "" || missDiag.State != "" {
		t.Fatalf("expected empty CallEndDiagnosis for unmatched RoomID, got %+v", missDiag)
	}
}

func TestConsentStateMachineMonotonicAndEmptyIdentityGuardUnderRace(t *testing.T) {
	sm := rtc.NewConsentStateMachine()
	obs := rtc.NewConsentObserver(sm, nil)

	// Empty participant or local identity MUST NEVER match "" == "".
	if obs.OnParticipantAttributesChanged("", "", map[string]string{
		rtc.ConsentAttrContentDelivery: "granted",
		rtc.ConsentAttrEpoch:           "5",
	}, nil) {
		t.Fatal("empty identity must be rejected")
	}
	if obs.OnParticipantAttributesChanged("remote_1", "local_1", map[string]string{
		rtc.ConsentAttrContentDelivery: "granted",
		rtc.ConsentAttrEpoch:           "5",
	}, nil) {
		t.Fatal("remote participant identity must be ignored")
	}

	// Partial diff merge with existing participant attributes succeeds for local participant.
	if !obs.OnParticipantAttributesChanged(
		"local_1",
		"local_1",
		map[string]string{rtc.ConsentAttrEpoch: "3"},
		map[string]string{rtc.ConsentAttrContentDelivery: "granted"},
	) {
		t.Fatal("expected merged local participant consent update to apply")
	}
	if sm.EffectiveState() != control.VisitorContentConsentStateGranted || sm.EffectiveEpoch() != 3 {
		t.Fatalf("unexpected state: %s/%d", sm.EffectiveState(), sm.EffectiveEpoch())
	}

	// Lower epoch (2) is ignored; same epoch granted->withdrawn advances; same epoch withdrawn->granted is rejected.
	if sm.Apply(rtc.ConsentSnapshot{State: control.VisitorContentConsentStateDenied, Epoch: 2}) {
		t.Fatal("must reject stale lower epoch")
	}
	if !sm.Apply(rtc.ConsentSnapshot{State: control.VisitorContentConsentStateWithdrawn, Epoch: 3}) {
		t.Fatal("same epoch transition to withdrawn must succeed")
	}
	if sm.Apply(rtc.ConsentSnapshot{State: control.VisitorContentConsentStateGranted, Epoch: 3}) {
		t.Fatal("same epoch regression from withdrawn to granted must be ignored")
	}
	if !obs.OnReconnected(map[string]string{
		rtc.ConsentAttrContentDelivery: "granted",
		rtc.ConsentAttrEpoch:           "4",
	}) {
		t.Fatal("higher epoch on reconnect must advance")
	}

	// Concurrent reads/writes/subscriptions under -race.
	var updates atomic.Int64
	unsub := sm.Subscribe(true, func(snap rtc.ConsentSnapshot) {
		updates.Add(1)
	})
	defer unsub()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for e := int64(5); e <= 25; e++ {
				sm.Apply(rtc.ConsentSnapshot{State: control.VisitorContentConsentStateGranted, Epoch: e})
				_ = sm.EffectiveState()
				_ = sm.EffectiveEpoch()
				_ = sm.Current()
			}
		}(i)
	}
	wg.Wait()
	if sm.EffectiveEpoch() != 25 || updates.Load() < 1 {
		t.Fatalf("unexpected final epoch=%d updates=%d", sm.EffectiveEpoch(), updates.Load())
	}
}

func TestDeriveHKDFSHA256RFC5869(t *testing.T) {
	// RFC 5869 Appendix A.1 SHA-256 test vector verification.
	ikm, _ := hex.DecodeString("0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b")
	salt, _ := hex.DecodeString("000102030405060708090a0b0c")
	info, _ := hex.DecodeString("f0f1f2f3f4f5f6f7f8f9")
	okm, err := rtc.DeriveHKDFSHA256(ikm, salt, info, 42)
	if err != nil {
		t.Fatalf("DeriveHKDFSHA256 failed: %v", err)
	}
	wantOKM := "3cb25f25faacd57a90434f64d0362f2a2d2d0a90cf1a5a4c5db02d56ecc4c5bf34007208d5b887185865"
	if hex.EncodeToString(okm) != wantOKM {
		t.Fatalf("RFC 5869 A.1 mismatch:\n got: %s\nwant: %s", hex.EncodeToString(okm), wantOKM)
	}
}
