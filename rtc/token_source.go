package rtc

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	onesay "github.com/OneSay-AI/onesay-go-sdk"
	"github.com/OneSay-AI/onesay-go-sdk/control"
)

const (
	// MaxRoomPreparationAttempts bounds HTTP 202 room-preparation polling retries.
	MaxRoomPreparationAttempts = 20
	// MaxRoomPreparationRetryDelayMs clamps server-supplied HTTP 202 retry_after_ms delays.
	MaxRoomPreparationRetryDelayMs = 5000
	// DefaultDeviceAgentProfile is the default agent profile for Mode C device-initiated calls: "call", the Environment's
	// realtime Agent, the one profile OneSay offers. The service refuses any other profile with resource_not_found.
	DefaultDeviceAgentProfile = "call"

	guestSecretLength = 43
	maxServerURLLen   = 2048
	maxJWTLen         = 8192
)

// ControlAPI is the minimal pre-join Control API contract satisfied by both *onesay.Client and *onesay.ServerClient.
type ControlAPI interface {
	CreateRTCConnection(ctx context.Context, req control.RTCConnectionCreateRequest, opts ...onesay.CallOption) (onesay.Response[onesay.RTCConnectionCreateResult], error)
	GetRTCConnection(ctx context.Context, connectionID string, opts ...onesay.CallOption) (onesay.Response[control.RTCConnectionResource], error)
	GetRTCMediaKeys(ctx context.Context, connectionID string, opts ...onesay.CallOption) (onesay.Response[control.RTCMediaKeysResource], error)
	StartDeviceAgentCall(ctx context.Context, deviceID string, req control.DeviceAgentCallStartRequest, opts ...onesay.CallOption) (onesay.Response[onesay.DeviceAgentCallStartResult], error)
	GetDeviceAgentCall(ctx context.Context, deviceID string, opts ...onesay.CallOption) (onesay.Response[[]control.DeviceAgentCallState], error)
	JoinAgentCall(ctx context.Context, req control.AgentCallJoinRequest, opts ...onesay.CallOption) (onesay.Response[control.AgentCallJoinResource], error)
	GrantVisitorContentConsent(ctx context.Context, req control.VisitorConsentRequest, opts ...onesay.CallOption) (onesay.Response[control.VisitorContentConsentResource], error)
	WithdrawVisitorContentConsent(ctx context.Context, req control.VisitorConsentWithdrawRequest, opts ...onesay.CallOption) (onesay.Response[control.VisitorContentConsentResource], error)
}

// TokenResponse holds pre-join LiveKit server URL and participant token ready to pass directly
// into unmodified upstream github.com/livekit/server-sdk-go/v2 lksdk.ConnectToRoomWithToken.
type TokenResponse struct {
	ServerURL        string
	ParticipantToken string
	ParticipantName  string
	RoomName         string
}

// AdmissionSnapshot captures non-secret metadata from the latest successful pre-join admission.
// Intentionally omits raw bearer credentials, access tokens, and rejoin secrets.
type AdmissionSnapshot struct {
	RoomID                  string
	ConnectionID            string
	ParticipantID           string
	AgentCallLinkID         string
	ConnectionGeneration    int64
	Consent                 *ConsentSnapshot
	Capabilities            control.RTCConnectionCapabilities
	MicrophonePublicationID string
}

// GuestConfig configures Mode A anonymous shareable Agent Call Link admission (/v1/agent-calls/join).
type GuestConfig struct {
	Environment           control.Environment
	HasEnvironment        bool
	JoinSecret            string
	DisplayName           string
	RejoinSecret          string
	VisitorContentConsent *control.VisitorContentConsentDecisionInput
	ProtocolDigest        string
	IdempotencyKey        string
	HTTPClient            *http.Client
}

// AuthenticatedConfig configures Mode B authenticated Room admission (/v1/rtc/connections).
type AuthenticatedConfig struct {
	Control            ControlAPI
	RoomID             string
	AppSessionID       string
	DelegationID       string
	MediaEncryption    string
	MicrophoneSourceID string
	Agent              *control.RTCConnectionAgentOptions
	IdempotencyKey     string
}

// DeviceConfig configures Mode C device-initiated Agent Call admission (/v1/devices/{device_id}/agent-calls).
// Device-principal requests NEVER send OneSay-Registry-Digest.
type DeviceConfig struct {
	Environment         control.Environment
	HasEnvironment      bool
	DeviceID            string
	AgentProfile        string
	SourceID            string
	DeviceTokenProvider onesay.TokenProvider
	IdempotencyKey      string
	HTTPClient          *http.Client
}

// TokenSourceOption customizes TokenSource runtime helpers (primarily for deterministic testing).
type TokenSourceOption func(*tokenSourceOpts)

type tokenSourceOpts struct {
	sleep func(ctx context.Context, d time.Duration) error
	idGen func() string
}

// WithSleepFunc overrides the sleep function used during HTTP 202 room-preparation polling.
func WithSleepFunc(fn func(ctx context.Context, d time.Duration) error) TokenSourceOption {
	return func(o *tokenSourceOpts) {
		o.sleep = fn
	}
}

// WithIdempotencyGenerator overrides automatic Idempotency-Key generation on TokenSource.
func WithIdempotencyGenerator(fn func() string) TokenSourceOption {
	return func(o *tokenSourceOpts) {
		o.idGen = fn
	}
}

type tokenSourceMode int

const (
	modeGuest tokenSourceMode = iota + 1
	modeAuthenticated
	modeDevice
)

// TokenSource fetches pre-join OneSay RTC admission material across Guest, Authenticated,
// and Device modes for unmodified upstream LiveKit Room connections.
//
// Architectural guarantees:
//   - Zero local wall-clock JWT expiry validation (livekit-server validates exp authoritatively).
//   - Zero post-join Control mutation calls and zero client-side call-expiry or renewal timers.
//   - Rejoin secrets live strictly in memory, are zeroized immediately on ClearSecrets(),
//     and concurrent in-flight fetches cannot write secrets back after ClearSecrets().
type TokenSource struct {
	mode         tokenSourceMode
	guestCfg     GuestConfig
	authCfg      AuthenticatedConfig
	devCfg       DeviceConfig
	guestClient  *onesay.Client
	deviceClient *onesay.Client

	sleep func(ctx context.Context, d time.Duration) error
	idGen func() string

	mu                sync.Mutex
	cleared           bool
	usedInitialKey    bool
	joinSecretBytes   []byte
	rejoinSecretBytes []byte
	lastAdmission     *AdmissionSnapshot
	nextCancelID      uint64
	activeCancels     map[uint64]context.CancelFunc
}

// NewGuestTokenSource constructs a Mode A TokenSource for anonymous shareable Agent Call Links.
func NewGuestTokenSource(cfg GuestConfig, opts ...TokenSourceOption) (*TokenSource, error) {
	if !cfg.HasEnvironment && cfg.Environment.BaseURL == "" {
		cfg.Environment = control.Production()
	} else {
		validated, err := control.Custom(cfg.Environment.BaseURL)
		if err != nil {
			return nil, onesay.NewInvalidInputError(err.Error())
		}
		cfg.Environment = validated
	}
	if cfg.VisitorContentConsent != nil {
		cp := *cfg.VisitorContentConsent
		if cp.NoticeVersion != nil {
			nv := *cp.NoticeVersion
			cp.NoticeVersion = &nv
		}
		cfg.VisitorContentConsent = &cp
	}

	clientOpts := []onesay.ClientOption{
		onesay.WithEnvironment(cfg.Environment),
	}
	if cfg.HTTPClient != nil {
		clientOpts = append(clientOpts, onesay.WithHTTPClient(cfg.HTTPClient))
	}
	guestClient, err := onesay.NewClient(clientOpts...)
	if err != nil {
		return nil, err
	}

	ts := &TokenSource{
		mode:              modeGuest,
		guestCfg:          cfg,
		guestClient:       guestClient,
		joinSecretBytes:   []byte(cfg.JoinSecret),
		rejoinSecretBytes: []byte(cfg.RejoinSecret),
		activeCancels:     make(map[uint64]context.CancelFunc),
	}
	// Do not retain raw secrets in struct strings; store only zeroizable byte slices.
	ts.guestCfg.JoinSecret = ""
	ts.guestCfg.RejoinSecret = ""
	applyTokenSourceOptions(ts, opts)
	return ts, nil
}

// NewAuthenticatedTokenSource constructs a Mode B TokenSource for authenticated Room admission.
func NewAuthenticatedTokenSource(cfg AuthenticatedConfig, opts ...TokenSourceOption) (*TokenSource, error) {
	if cfg.Control == nil {
		return nil, onesay.NewInvalidInputError("control client must not be nil")
	}
	if cfg.Agent != nil {
		cp := *cfg.Agent
		cfg.Agent = &cp
	}
	ts := &TokenSource{
		mode:          modeAuthenticated,
		authCfg:       cfg,
		activeCancels: make(map[uint64]context.CancelFunc),
	}
	applyTokenSourceOptions(ts, opts)
	return ts, nil
}

// NewDeviceTokenSource constructs a Mode C TokenSource for device-initiated Agent Calls.
func NewDeviceTokenSource(cfg DeviceConfig, opts ...TokenSourceOption) (*TokenSource, error) {
	if !cfg.HasEnvironment && cfg.Environment.BaseURL == "" {
		cfg.Environment = control.Production()
	} else {
		validated, err := control.Custom(cfg.Environment.BaseURL)
		if err != nil {
			return nil, onesay.NewInvalidInputError(err.Error())
		}
		cfg.Environment = validated
	}
	if cfg.DeviceTokenProvider == nil {
		return nil, onesay.NewInvalidInputError("device token provider must not be nil")
	}
	if strings.TrimSpace(cfg.AgentProfile) == "" {
		cfg.AgentProfile = DefaultDeviceAgentProfile
	}
	// Intentionally configures NO contractProtocol or registryDigest; Client also enforces
	// zero OneSay-Registry-Digest on Device-principal operations.
	devClientOpts := []onesay.ClientOption{
		onesay.WithEnvironment(cfg.Environment),
		onesay.WithTokenProvider(cfg.DeviceTokenProvider),
	}
	if cfg.HTTPClient != nil {
		devClientOpts = append(devClientOpts, onesay.WithHTTPClient(cfg.HTTPClient))
	}
	deviceClient, err := onesay.NewClient(devClientOpts...)
	if err != nil {
		return nil, err
	}

	ts := &TokenSource{
		mode:          modeDevice,
		devCfg:        cfg,
		deviceClient:  deviceClient,
		activeCancels: make(map[uint64]context.CancelFunc),
	}
	applyTokenSourceOptions(ts, opts)
	return ts, nil
}

func applyTokenSourceOptions(ts *TokenSource, opts []TokenSourceOption) {
	o := tokenSourceOpts{
		sleep: defaultContextSleep,
		idGen: func() string { return onesay.GenerateIdempotencyKey() },
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	ts.sleep = o.sleep
	ts.idGen = o.idGen
}

// IsCleared reports whether ClearSecrets has been invoked.
func (ts *TokenSource) IsCleared() bool {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return ts.cleared
}

// HasCachedRejoinSecret reports whether an in-memory guest rejoin_secret is cached (never exposes the raw value).
func (ts *TokenSource) HasCachedRejoinSecret() bool {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return !ts.cleared && len(ts.rejoinSecretBytes) > 0
}

// LastAdmission returns a defensive copy of the latest non-secret admission snapshot, or nil.
func (ts *TokenSource) LastAdmission() *AdmissionSnapshot {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.lastAdmission == nil {
		return nil
	}
	cp := *ts.lastAdmission
	if cp.Consent != nil {
		c := *cp.Consent
		cp.Consent = &c
	}
	return &cp
}

// ClearSecrets immediately cancels all in-flight admission HTTP calls and 202 polling sleeps,
// zeroizes in-memory join_secret and rejoin_secret buffers, and prevents late responses
// from writing secrets back or returning credentials.
func (ts *TokenSource) ClearSecrets() {
	ts.mu.Lock()
	ts.cleared = true
	cancels := make([]context.CancelFunc, 0, len(ts.activeCancels))
	for id, fn := range ts.activeCancels {
		cancels = append(cancels, fn)
		delete(ts.activeCancels, id)
	}
	zeroizeBytes(&ts.joinSecretBytes)
	zeroizeBytes(&ts.rejoinSecretBytes)
	ts.lastAdmission = nil
	ts.mu.Unlock()

	for _, cancel := range cancels {
		cancel()
	}
}

// Fetch fetches fresh pre-join LiveKit credentials from OneSay Control API.
// participantNameOverride optionally overrides the participant display name for this fetch.
func (ts *TokenSource) Fetch(ctx context.Context, participantNameOverride ...string) (TokenResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	overrideName := ""
	if len(participantNameOverride) > 0 {
		overrideName = participantNameOverride[0]
	}

	if err := ts.checkNotCleared(ctx); err != nil {
		return TokenResponse{}, err
	}

	switch ts.mode {
	case modeGuest:
		return ts.fetchGuest(ctx, overrideName)
	case modeAuthenticated:
		return ts.fetchAuthenticated(ctx, overrideName)
	case modeDevice:
		return ts.fetchDevice(ctx, overrideName)
	default:
		return TokenResponse{}, onesay.NewInvalidInputError("unsupported token source mode")
	}
}

// GrantVisitorConsent grants visitor content delivery consent using the guest TokenSource's
// in-memory join_secret and cached rejoin_secret without exposing secrets to callers.
func (ts *TokenSource) GrantVisitorConsent(ctx context.Context, noticeVersion string, idempotencyKey ...string) (control.VisitorContentConsentResource, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ts.mode != modeGuest {
		return control.VisitorContentConsentResource{}, onesay.NewInvalidInputError("GrantVisitorConsent is only available in guest mode")
	}

	ts.mu.Lock()
	if ts.cleared {
		ts.mu.Unlock()
		return control.VisitorContentConsentResource{}, onesay.NewCancelledError(nil)
	}
	if len(ts.joinSecretBytes) == 0 || len(ts.rejoinSecretBytes) == 0 {
		ts.mu.Unlock()
		return control.VisitorContentConsentResource{}, &onesay.APIError{
			Code:      control.ErrorCodeResourceStateInvalid,
			RawCode:   string(control.ErrorCodeResourceStateInvalid),
			Type:      "sdk.guest_secrets_unavailable",
			Message:   "guest seat secrets are unavailable; join the call before mutating visitor consent",
			Retryable: false,
		}
	}
	joinSecret := string(ts.joinSecretBytes)
	rejoinSecret := string(ts.rejoinSecretBytes)
	ts.mu.Unlock()

	explicitKey := ""
	if len(idempotencyKey) > 0 {
		explicitKey = idempotencyKey[0]
	}
	reqKey, err := ts.resolveExplicitOrFreshKey(explicitKey)
	if err != nil {
		return control.VisitorContentConsentResource{}, err
	}

	client := ts.guestClient
	var nvPtr *string
	if noticeVersion != "" {
		nv := noticeVersion
		nvPtr = &nv
	}
	req := control.VisitorConsentRequest{
		JoinSecret:    joinSecret,
		RejoinSecret:  rejoinSecret,
		NoticeVersion: nvPtr,
	}

	callOpts := []onesay.CallOption{onesay.WithIdempotencyKey(reqKey)}
	if ts.guestCfg.ProtocolDigest != "" {
		callOpts = append(callOpts, onesay.WithRegistryDigest(ts.guestCfg.ProtocolDigest))
	}

	callCtx, release, err := ts.beginTrackedContext(ctx)
	if err != nil {
		return control.VisitorContentConsentResource{}, err
	}
	resp, err := client.GrantVisitorContentConsent(callCtx, req, callOpts...)
	release()
	if err != nil {
		return control.VisitorContentConsentResource{}, ts.normalizeTrackedError(err)
	}

	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.cleared {
		return control.VisitorContentConsentResource{}, onesay.NewCancelledError(nil)
	}
	ts.updateAdmissionConsentLocked(resp.Data)
	return resp.Data, nil
}

// WithdrawVisitorConsent withdraws visitor content delivery consent using the guest TokenSource's
// in-memory join_secret and cached rejoin_secret (zero notice_version).
func (ts *TokenSource) WithdrawVisitorConsent(ctx context.Context, idempotencyKey ...string) (control.VisitorContentConsentResource, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ts.mode != modeGuest {
		return control.VisitorContentConsentResource{}, onesay.NewInvalidInputError("WithdrawVisitorConsent is only available in guest mode")
	}

	ts.mu.Lock()
	if ts.cleared {
		ts.mu.Unlock()
		return control.VisitorContentConsentResource{}, onesay.NewCancelledError(nil)
	}
	if len(ts.joinSecretBytes) == 0 || len(ts.rejoinSecretBytes) == 0 {
		ts.mu.Unlock()
		return control.VisitorContentConsentResource{}, &onesay.APIError{
			Code:      control.ErrorCodeResourceStateInvalid,
			RawCode:   string(control.ErrorCodeResourceStateInvalid),
			Type:      "sdk.guest_secrets_unavailable",
			Message:   "guest seat secrets are unavailable; join the call before withdrawing visitor consent",
			Retryable: false,
		}
	}
	joinSecret := string(ts.joinSecretBytes)
	rejoinSecret := string(ts.rejoinSecretBytes)
	ts.mu.Unlock()

	explicitKey := ""
	if len(idempotencyKey) > 0 {
		explicitKey = idempotencyKey[0]
	}
	reqKey, err := ts.resolveExplicitOrFreshKey(explicitKey)
	if err != nil {
		return control.VisitorContentConsentResource{}, err
	}

	client := ts.guestClient
	req := control.VisitorConsentWithdrawRequest{
		JoinSecret:   joinSecret,
		RejoinSecret: rejoinSecret,
	}

	callOpts := []onesay.CallOption{onesay.WithIdempotencyKey(reqKey)}
	if ts.guestCfg.ProtocolDigest != "" {
		callOpts = append(callOpts, onesay.WithRegistryDigest(ts.guestCfg.ProtocolDigest))
	}

	callCtx, release, err := ts.beginTrackedContext(ctx)
	if err != nil {
		return control.VisitorContentConsentResource{}, err
	}
	resp, err := client.WithdrawVisitorContentConsent(callCtx, req, callOpts...)
	release()
	if err != nil {
		return control.VisitorContentConsentResource{}, ts.normalizeTrackedError(err)
	}

	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.cleared {
		return control.VisitorContentConsentResource{}, onesay.NewCancelledError(nil)
	}
	ts.updateAdmissionConsentLocked(resp.Data)
	return resp.Data, nil
}

// --- Mode Implementations ---

func (ts *TokenSource) fetchGuest(ctx context.Context, overrideName string) (TokenResponse, error) {
	displayName := ts.guestCfg.DisplayName
	if overrideName != "" {
		displayName = overrideName
	}
	if err := validateDisplayName(displayName); err != nil {
		return TokenResponse{}, err
	}

	ts.mu.Lock()
	if ts.cleared {
		ts.mu.Unlock()
		return TokenResponse{}, onesay.NewCancelledError(nil)
	}
	joinSecret := string(ts.joinSecretBytes)
	var currentRejoin string
	hasRejoin := len(ts.rejoinSecretBytes) > 0
	if hasRejoin {
		currentRejoin = string(ts.rejoinSecretBytes)
	}
	ts.mu.Unlock()

	if !isValidGuestSecret(joinSecret) {
		return TokenResponse{}, onesay.NewInvalidInputError("joinSecret must be a 43-character URL-safe token ([A-Za-z0-9_-])")
	}
	var rejoinPtr *string
	if hasRejoin {
		if !isValidGuestSecret(currentRejoin) {
			return TokenResponse{}, onesay.NewInvalidInputError("rejoinSecret must be a 43-character URL-safe token ([A-Za-z0-9_-])")
		}
		rs := currentRejoin
		rejoinPtr = &rs
	}

	reqKey, err := ts.nextIdempotencyKey(ts.guestCfg.IdempotencyKey, false)
	if err != nil {
		return TokenResponse{}, err
	}

	// Only omit initial visitor_content_consent once a rejoin_secret is present,
	// so retrying after a transient first-join failure still submits initial consent.
	var consentInput *control.VisitorContentConsentDecisionInput
	if !hasRejoin {
		consentInput = ts.guestCfg.VisitorContentConsent
	}

	joinReq := control.AgentCallJoinRequest{
		JoinSecret:            joinSecret,
		DisplayName:           displayName,
		RejoinSecret:          rejoinPtr,
		VisitorContentConsent: consentInput,
	}

	client := ts.guestClient
	callOpts := []onesay.CallOption{onesay.WithIdempotencyKey(reqKey)}
	if ts.guestCfg.ProtocolDigest != "" {
		callOpts = append(callOpts, onesay.WithRegistryDigest(ts.guestCfg.ProtocolDigest))
	}

	callCtx, release, err := ts.beginTrackedContext(ctx)
	if err != nil {
		return TokenResponse{}, err
	}
	resp, err := client.JoinAgentCall(callCtx, joinReq, callOpts...)
	release()
	if err != nil {
		return TokenResponse{}, ts.normalizeTrackedError(err)
	}

	res := resp.Data
	if res.RoomID == "" {
		return TokenResponse{}, onesay.NewResponseInvalidError("guest admission response is missing room_id", resp.StatusCode, resp.RequestID)
	}
	if !isAdmittedConnectionState(res.State) || res.RevokedAt != nil {
		return TokenResponse{}, onesay.NewResponseInvalidError("guest admission returned non-connectable connection state", resp.StatusCode, resp.RequestID)
	}
	serverURL, participantToken, err := validateConnectionMaterial(res.ConnectionMaterial, resp.StatusCode, resp.RequestID)
	if err != nil {
		return TokenResponse{}, err
	}
	if res.RejoinSecret != nil && !isValidGuestSecret(*res.RejoinSecret) {
		return TokenResponse{}, onesay.NewResponseInvalidError("guest admission returned a malformed rejoin_secret", resp.StatusCode, resp.RequestID)
	}

	var consentSnap *ConsentSnapshot
	if snap, ok := ParseConsentSnapshot(res.ContentConsentState, res.ContentConsentEpoch); ok {
		consentSnap = &snap
	} else if snap, ok := ParseConsentFromJWTClaims(participantToken); ok {
		consentSnap = &snap
	}

	// Re-check cleared under mutex BEFORE writing rejoinSecretBytes or lastAdmission.
	ts.mu.Lock()
	if ts.cleared {
		ts.mu.Unlock()
		return TokenResponse{}, onesay.NewCancelledError(nil)
	}
	if res.RejoinSecret != nil {
		zeroizeBytes(&ts.rejoinSecretBytes)
		ts.rejoinSecretBytes = []byte(*res.RejoinSecret)
	}
	ts.lastAdmission = &AdmissionSnapshot{
		RoomID:                  res.RoomID,
		ConnectionID:            res.ConnectionID,
		ParticipantID:           res.ParticipantID,
		AgentCallLinkID:         res.AgentCallLinkID,
		ConnectionGeneration:    res.ConnectionGeneration,
		Consent:                 consentSnap,
		Capabilities:            res.Capabilities,
		MicrophonePublicationID: res.MicrophonePublication.PublicationID,
	}
	ts.mu.Unlock()

	return TokenResponse{
		ServerURL:        serverURL,
		ParticipantToken: participantToken,
		ParticipantName:  displayName,
		RoomName:         res.RoomID,
	}, nil
}

func (ts *TokenSource) fetchAuthenticated(ctx context.Context, overrideName string) (TokenResponse, error) {
	cfg := ts.authCfg
	if cfg.RoomID == "" || cfg.AppSessionID == "" {
		return TokenResponse{}, onesay.NewInvalidInputError("roomID and appSessionID must not be empty")
	}

	isDelegated := strings.TrimSpace(cfg.DelegationID) != ""
	if isDelegated && cfg.IdempotencyKey == "" {
		return TokenResponse{}, onesay.NewInvalidInputError("delegated RTC connections require an explicit Consent-bound idempotencyKey")
	}

	baseKey, err := ts.nextIdempotencyKey(cfg.IdempotencyKey, isDelegated)
	if err != nil {
		return TokenResponse{}, err
	}

	var mediaEncPtr *string
	if cfg.MediaEncryption != "" {
		me := cfg.MediaEncryption
		mediaEncPtr = &me
	}
	var micSrcPtr *string
	if cfg.MicrophoneSourceID != "" {
		ms := cfg.MicrophoneSourceID
		micSrcPtr = &ms
	}
	payload := control.RTCConnectionCreateRequest{
		RoomID:             cfg.RoomID,
		AppSessionID:       cfg.AppSessionID,
		MediaEncryption:    mediaEncPtr,
		MicrophoneSourceID: micSrcPtr,
		Agent:              cfg.Agent,
	}

	currentKey := baseKey
	for attempt := 0; attempt <= MaxRoomPreparationAttempts; attempt++ {
		if err := ts.checkNotCleared(ctx); err != nil {
			return TokenResponse{}, err
		}

		callOpts := []onesay.CallOption{onesay.WithIdempotencyKey(currentKey)}
		if isDelegated {
			callOpts = append(callOpts, onesay.WithDelegationID(cfg.DelegationID))
		}

		callCtx, release, err := ts.beginTrackedContext(ctx)
		if err != nil {
			return TokenResponse{}, err
		}
		resp, err := cfg.Control.CreateRTCConnection(callCtx, payload, callOpts...)
		release()
		if err != nil {
			return TokenResponse{}, ts.normalizeTrackedError(err)
		}

		if resp.Data.Admitted != nil {
			res := *resp.Data.Admitted
			if res.RoomID != cfg.RoomID {
				return TokenResponse{}, onesay.NewResponseInvalidError("RTC connection admission targeted a different room", resp.StatusCode, resp.RequestID)
			}
			if res.AppSessionID != cfg.AppSessionID {
				return TokenResponse{}, onesay.NewResponseInvalidError("RTC connection admission targeted a different application session", resp.StatusCode, resp.RequestID)
			}
			if !isAdmittedConnectionState(res.State) || res.RevokedAt != nil {
				return TokenResponse{}, onesay.NewResponseInvalidError("RTC connection admission returned non-connectable state", resp.StatusCode, resp.RequestID)
			}
			serverURL, participantToken, err := validateConnectionMaterial(res.ConnectionMaterial, resp.StatusCode, resp.RequestID)
			if err != nil {
				return TokenResponse{}, err
			}

			var consentSnap *ConsentSnapshot
			if snap, ok := ParseConsentFromJWTClaims(participantToken); ok {
				consentSnap = &snap
			}
			var micPubID string
			if res.MicrophonePublication != nil {
				micPubID = res.MicrophonePublication.PublicationID
			}

			ts.mu.Lock()
			if ts.cleared {
				ts.mu.Unlock()
				return TokenResponse{}, onesay.NewCancelledError(nil)
			}
			ts.lastAdmission = &AdmissionSnapshot{
				RoomID:                  res.RoomID,
				ConnectionID:            res.ConnectionID,
				ParticipantID:           res.ParticipantID,
				ConnectionGeneration:    res.ConnectionGeneration,
				Consent:                 consentSnap,
				Capabilities:            res.Capabilities,
				MicrophonePublicationID: micPubID,
			}
			ts.mu.Unlock()

			return TokenResponse{
				ServerURL:        serverURL,
				ParticipantToken: participantToken,
				ParticipantName:  overrideName,
				RoomName:         res.RoomID,
			}, nil
		}

		if resp.Data.Preparing != nil {
			prep := *resp.Data.Preparing
			if prep.RoomID != cfg.RoomID {
				return TokenResponse{}, onesay.NewResponseInvalidError("RTC room preparation response targeted a different room", resp.StatusCode, resp.RequestID)
			}
			if prep.State != "preparing" || prep.RetryAfterMs < 1 {
				return TokenResponse{}, onesay.NewResponseInvalidError("RTC room preparation response has invalid state or retry_after_ms", resp.StatusCode, resp.RequestID)
			}
			clampedMs := min(prep.RetryAfterMs, MaxRoomPreparationRetryDelayMs)
			if isDelegated || attempt >= MaxRoomPreparationAttempts {
				msg := "room preparation did not complete within maximum retry attempts"
				if isDelegated {
					msg = "room is preparing; delegated connection requires a fresh Consent-bound retry"
				}
				return TokenResponse{}, &onesay.APIError{
					Code:         control.ErrorCodeServiceUnavailable,
					RawCode:      string(control.ErrorCodeServiceUnavailable),
					Status:       resp.StatusCode,
					Type:         "sdk.rtc_room_preparing",
					Message:      msg,
					RequestID:    resp.RequestID,
					RetryAfterMs: &clampedMs,
					Retryable:    true,
				}
			}
			// Derive next key BEFORE sleeping so 255-byte overflow fails immediately as retryable preparing.
			nextKey, err := onesay.DeriveRoomPreparationKey(baseKey, attempt+1)
			if err != nil {
				return TokenResponse{}, &onesay.APIError{
					Code:         control.ErrorCodeServiceUnavailable,
					RawCode:      string(control.ErrorCodeServiceUnavailable),
					Status:       resp.StatusCode,
					Type:         "sdk.rtc_room_preparing",
					Message:      "room is preparing; retry with a shorter idempotency key",
					RequestID:    resp.RequestID,
					RetryAfterMs: &clampedMs,
					Retryable:    true,
				}
			}
			currentKey = nextKey
			if err := ts.sleepTracked(ctx, time.Duration(clampedMs)*time.Millisecond); err != nil {
				return TokenResponse{}, err
			}
			continue
		}

		return TokenResponse{}, onesay.NewResponseInvalidError("RTC connection admission returned an empty payload", resp.StatusCode, resp.RequestID)
	}

	return TokenResponse{}, &onesay.APIError{
		Code:      control.ErrorCodeServiceUnavailable,
		RawCode:   string(control.ErrorCodeServiceUnavailable),
		Type:      "sdk.rtc_room_preparing",
		Message:   "room preparation did not complete",
		Retryable: true,
	}
}

func (ts *TokenSource) fetchDevice(ctx context.Context, overrideName string) (TokenResponse, error) {
	cfg := ts.devCfg
	if strings.TrimSpace(cfg.DeviceID) == "" {
		return TokenResponse{}, onesay.NewInvalidInputError("deviceID must not be empty")
	}
	profile := strings.TrimSpace(cfg.AgentProfile)
	if profile == "" {
		profile = DefaultDeviceAgentProfile
	}

	baseKey, err := ts.nextIdempotencyKey(cfg.IdempotencyKey, false)
	if err != nil {
		return TokenResponse{}, err
	}

	client := ts.deviceClient

	var srcPtr *string
	if cfg.SourceID != "" {
		s := cfg.SourceID
		srcPtr = &s
	}
	req := control.DeviceAgentCallStartRequest{
		AgentProfile: profile,
		SourceID:     srcPtr,
	}

	currentKey := baseKey
	preparingRoomID := ""
	for attempt := 0; attempt <= MaxRoomPreparationAttempts; attempt++ {
		if err := ts.checkNotCleared(ctx); err != nil {
			return TokenResponse{}, err
		}

		callCtx, release, err := ts.beginTrackedContext(ctx)
		if err != nil {
			return TokenResponse{}, err
		}
		resp, err := client.StartDeviceAgentCall(callCtx, cfg.DeviceID, req, onesay.WithIdempotencyKey(currentKey))
		release()
		if err != nil {
			return TokenResponse{}, ts.normalizeTrackedError(err)
		}

		if resp.Data.Started != nil {
			res := *resp.Data.Started
			if res.RoomID == "" {
				return TokenResponse{}, onesay.NewResponseInvalidError("device agent call response is missing room_id", resp.StatusCode, resp.RequestID)
			}
			if res.Connection.RoomID != res.RoomID {
				return TokenResponse{}, onesay.NewResponseInvalidError("device agent call connection.room_id does not match room_id", resp.StatusCode, resp.RequestID)
			}
			if preparingRoomID != "" && res.RoomID != preparingRoomID {
				return TokenResponse{}, onesay.NewResponseInvalidError("device agent call admission targeted a different room than preparation", resp.StatusCode, resp.RequestID)
			}
			if !isAdmittedConnectionState(res.Connection.State) || res.Connection.RevokedAt != nil {
				return TokenResponse{}, onesay.NewResponseInvalidError("device agent call returned non-connectable state", resp.StatusCode, resp.RequestID)
			}
			serverURL, participantToken, err := validateConnectionMaterial(res.Connection.ConnectionMaterial, resp.StatusCode, resp.RequestID)
			if err != nil {
				return TokenResponse{}, err
			}

			var consentSnap *ConsentSnapshot
			if snap, ok := ParseConsentFromJWTClaims(participantToken); ok {
				consentSnap = &snap
			}

			ts.mu.Lock()
			if ts.cleared {
				ts.mu.Unlock()
				return TokenResponse{}, onesay.NewCancelledError(nil)
			}
			ts.lastAdmission = &AdmissionSnapshot{
				RoomID:                  res.RoomID,
				ConnectionID:            res.Connection.ConnectionID,
				ParticipantID:           res.Connection.ParticipantID,
				ConnectionGeneration:    res.Connection.ConnectionGeneration,
				Consent:                 consentSnap,
				Capabilities:            res.Connection.Capabilities,
				MicrophonePublicationID: res.Publication.PublicationID,
			}
			ts.mu.Unlock()

			return TokenResponse{
				ServerURL:        serverURL,
				ParticipantToken: participantToken,
				ParticipantName:  overrideName,
				RoomName:         res.RoomID,
			}, nil
		}

		if resp.Data.Preparing != nil {
			prep := *resp.Data.Preparing
			if prep.RoomID == "" {
				return TokenResponse{}, onesay.NewResponseInvalidError("device room preparation response is missing room_id", resp.StatusCode, resp.RequestID)
			}
			if preparingRoomID != "" && prep.RoomID != preparingRoomID {
				return TokenResponse{}, onesay.NewResponseInvalidError("device room preparation response changed room_id across retries", resp.StatusCode, resp.RequestID)
			}
			if prep.State != "preparing" || prep.RetryAfterMs < 1 {
				return TokenResponse{}, onesay.NewResponseInvalidError("device room preparation response has invalid state or retry_after_ms", resp.StatusCode, resp.RequestID)
			}
			preparingRoomID = prep.RoomID
			clampedMs := min(prep.RetryAfterMs, MaxRoomPreparationRetryDelayMs)
			if attempt >= MaxRoomPreparationAttempts {
				return TokenResponse{}, &onesay.APIError{
					Code:         control.ErrorCodeServiceUnavailable,
					RawCode:      string(control.ErrorCodeServiceUnavailable),
					Status:       resp.StatusCode,
					Type:         "sdk.rtc_room_preparing",
					Message:      "device room preparation did not complete within maximum retry attempts",
					RequestID:    resp.RequestID,
					RetryAfterMs: &clampedMs,
					Retryable:    true,
				}
			}
			nextKey, err := onesay.DeriveRoomPreparationKey(baseKey, attempt+1)
			if err != nil {
				return TokenResponse{}, &onesay.APIError{
					Code:         control.ErrorCodeServiceUnavailable,
					RawCode:      string(control.ErrorCodeServiceUnavailable),
					Status:       resp.StatusCode,
					Type:         "sdk.rtc_room_preparing",
					Message:      "device room is preparing; retry with a shorter idempotency key",
					RequestID:    resp.RequestID,
					RetryAfterMs: &clampedMs,
					Retryable:    true,
				}
			}
			currentKey = nextKey
			if err := ts.sleepTracked(ctx, time.Duration(clampedMs)*time.Millisecond); err != nil {
				return TokenResponse{}, err
			}
			continue
		}

		return TokenResponse{}, onesay.NewResponseInvalidError("device agent call returned an empty payload", resp.StatusCode, resp.RequestID)
	}

	return TokenResponse{}, &onesay.APIError{
		Code:      control.ErrorCodeServiceUnavailable,
		RawCode:   string(control.ErrorCodeServiceUnavailable),
		Type:      "sdk.rtc_room_preparing",
		Message:   "device room preparation did not complete",
		Retryable: true,
	}
}

// --- Internal Helpers ---

func (ts *TokenSource) checkNotCleared(ctx context.Context) error {
	ts.mu.Lock()
	cleared := ts.cleared
	ts.mu.Unlock()
	if cleared {
		return onesay.NewCancelledError(nil)
	}
	if ctx != nil && ctx.Err() != nil {
		return onesay.NewCancelledError(ctx.Err())
	}
	return nil
}

func (ts *TokenSource) beginTrackedContext(parent context.Context) (context.Context, func(), error) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.cleared {
		return nil, nil, onesay.NewCancelledError(nil)
	}
	if parent.Err() != nil {
		return nil, nil, onesay.NewCancelledError(parent.Err())
	}
	childCtx, cancel := context.WithCancel(parent)
	ts.nextCancelID++
	id := ts.nextCancelID
	ts.activeCancels[id] = cancel
	release := func() {
		ts.mu.Lock()
		delete(ts.activeCancels, id)
		ts.mu.Unlock()
		cancel()
	}
	return childCtx, release, nil
}

func (ts *TokenSource) normalizeTrackedError(err error) error {
	ts.mu.Lock()
	cleared := ts.cleared
	ts.mu.Unlock()
	if cleared {
		return onesay.NewCancelledError(err)
	}
	var apiErr *onesay.APIError
	if errors.As(err, &apiErr) {
		return apiErr
	}
	if errors.Is(err, context.Canceled) {
		return onesay.NewCancelledError(err)
	}
	return err
}

func (ts *TokenSource) sleepTracked(ctx context.Context, d time.Duration) error {
	sleepCtx, release, err := ts.beginTrackedContext(ctx)
	if err != nil {
		return err
	}
	err = ts.sleep(sleepCtx, d)
	release()
	if err != nil {
		return onesay.NewCancelledError(err)
	}
	return ts.checkNotCleared(ctx)
}

func (ts *TokenSource) nextIdempotencyKey(initialKey string, isDelegated bool) (string, error) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if !ts.usedInitialKey {
		raw := initialKey
		if raw == "" {
			raw = ts.idGen()
		}
		valid, err := onesay.ValidateIdempotencyKey(raw)
		if err != nil {
			return "", err
		}
		ts.usedInitialKey = true
		return valid, nil
	}
	if isDelegated && initialKey != "" {
		return onesay.ValidateIdempotencyKey(initialKey)
	}
	return onesay.ValidateIdempotencyKey(ts.idGen())
}

func (ts *TokenSource) resolveExplicitOrFreshKey(explicit string) (string, error) {
	if explicit != "" {
		return onesay.ValidateIdempotencyKey(explicit)
	}
	return onesay.ValidateIdempotencyKey(ts.idGen())
}

func (ts *TokenSource) updateAdmissionConsentLocked(res control.VisitorContentConsentResource) {
	if ts.lastAdmission == nil {
		return
	}
	state := res.State
	epoch := res.ConsentEpoch
	snap, ok := ParseConsentSnapshot(&state, &epoch)
	if !ok {
		return
	}
	reducer := NewConsentReducer(ts.lastAdmission.Consent)
	if reducer.Apply(snap) {
		ts.lastAdmission.Consent = reducer.Current()
	}
}

func validateConnectionMaterial(mat control.RTCConnectionMaterial, status int, requestID string) (string, string, error) {
	if mat.Type != "livekit.v1" {
		return "", "", onesay.NewResponseInvalidError("unsupported RTC connection material type", status, requestID)
	}
	trimmedURL := strings.TrimSpace(mat.ServerURL)
	if trimmedURL == "" || len(trimmedURL) > maxServerURLLen || strings.ContainsAny(trimmedURL, " \t\r\n?#") {
		return "", "", onesay.NewResponseInvalidError("RTC connection material server_url is invalid", status, requestID)
	}
	parsed, err := url.Parse(trimmedURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", "", onesay.NewResponseInvalidError("RTC connection material server_url is invalid", status, requestID)
	}
	scheme := strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Hostname())
	isLoopback := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if !(scheme == "wss" || (scheme == "ws" && isLoopback)) {
		return "", "", onesay.NewResponseInvalidError("RTC connection material server_url must use wss:// (or loopback ws://)", status, requestID)
	}

	// Deliberately NEVER inspects or rejects JWT expiry against the local wall clock:
	// livekit-server validates JWT expiry authoritatively.
	token := strings.TrimSpace(mat.AccessToken)
	if !isValidThreeSegmentJWT(token) {
		return "", "", onesay.NewResponseInvalidError("RTC connection material access_token is not a valid 3-segment JWT", status, requestID)
	}
	return trimmedURL, token, nil
}

func validateDisplayName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || len([]rune(name)) > 64 {
		return onesay.NewInvalidInputError("displayName must be 1 to 64 printable characters")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7F {
			return onesay.NewInvalidInputError("displayName must not contain control characters")
		}
	}
	return nil
}

func isValidGuestSecret(val string) bool {
	if len(val) != guestSecretLength {
		return false
	}
	for i := 0; i < len(val); i++ {
		b := val[i]
		isUpper := b >= 'A' && b <= 'Z'
		isLower := b >= 'a' && b <= 'z'
		isDigit := b >= '0' && b <= '9'
		isURLSafe := b == '-' || b == '_'
		if !(isUpper || isLower || isDigit || isURLSafe) {
			return false
		}
	}
	return true
}

func isAdmittedConnectionState(state string) bool {
	return state == "prepared" || state == "active"
}

func isValidThreeSegmentJWT(token string) bool {
	if token == "" || len(token) > maxJWTLen {
		return false
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return false
	}
	for _, seg := range parts {
		if seg == "" {
			return false
		}
		for i := 0; i < len(seg); i++ {
			b := seg[i]
			isUpper := b >= 'A' && b <= 'Z'
			isLower := b >= 'a' && b <= 'z'
			isDigit := b >= '0' && b <= '9'
			isURLSafe := b == '-' || b == '_'
			if !(isUpper || isLower || isDigit || isURLSafe) {
				return false
			}
		}
	}
	return true
}

func defaultContextSleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func zeroizeBytes(buf *[]byte) {
	if buf == nil || len(*buf) == 0 {
		return
	}
	clear(*buf)
	*buf = nil
}

func newRTCInvalidInput(msg string) error {
	return onesay.NewInvalidInputError(msg)
}
