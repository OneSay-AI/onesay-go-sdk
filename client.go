package onesay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/OneSay-AI/onesay-go-sdk/control"
)

// TokenProvider supplies a short-lived user, app, or device bearer token on demand.
// When used with Client, any osp_* server API key returned is immediately rejected.
type TokenProvider func(ctx context.Context) (string, error)

// RawResponse captures the validated HTTP status, headers, request ID, and bounded body bytes.
type RawResponse struct {
	StatusCode   int
	RequestID    string
	Headers      http.Header
	Body         []byte
	RetryAfterMs *int
}

// Response pairs a typed decoded payload with HTTP status, correlation request ID, and headers.
type Response[T any] struct {
	Data       T
	StatusCode int
	RequestID  string
	Headers    http.Header
}

// RTCConnectionCreateResult holds the outcome of POST /v1/rtc/connections:
// either immediate 200/201 admission (Admitted != nil) or 202 room preparation (Preparing != nil).
type RTCConnectionCreateResult struct {
	Admitted  *control.RTCConnectionAdmissionResource
	Preparing *control.RTCRoomPreparationAcceptedResource
}

// DeviceAgentCallStartResult holds the outcome of POST /v1/devices/{device_id}/agent-calls:
// either immediate 200/201 active call (Started != nil) or 202 room preparation (Preparing != nil).
type DeviceAgentCallStartResult struct {
	Started   *control.DeviceAgentCallResource
	Preparing *control.RTCRoomPreparationAcceptedResource
}

// CallOption customizes a single Control API invocation.
type CallOption func(*callConfig)

type callConfig struct {
	pathParams          map[string]string
	query               map[string]string
	idempotencyKey      string
	delegationID        string
	registryDigest      string
	hasRegistryDigest   bool
	maxResponseBytes    int64
	timeout             time.Duration
	acceptedStatusCodes map[int]struct{}
}

// WithPathParams sets URL path template parameters for Execute/ExecuteRaw.
func WithPathParams(params map[string]string) CallOption {
	return func(c *callConfig) {
		if len(params) == 0 {
			return
		}
		if c.pathParams == nil {
			c.pathParams = make(map[string]string, len(params))
		}
		for k, v := range params {
			c.pathParams[k] = v
		}
	}
}

// WithQueryParams sets URL query parameters for Execute/ExecuteRaw.
func WithQueryParams(query map[string]string) CallOption {
	return func(c *callConfig) {
		if len(query) == 0 {
			return
		}
		if c.query == nil {
			c.query = make(map[string]string, len(query))
		}
		for k, v := range query {
			c.query[k] = v
		}
	}
}

// WithIdempotencyKey sets an explicit canonical Idempotency-Key header for the call.
func WithIdempotencyKey(key string) CallOption {
	return func(c *callConfig) {
		c.idempotencyKey = key
	}
}

// WithDelegationID sets the OneSay-Delegation-Id header for delegated invocations.
func WithDelegationID(delegationID string) CallOption {
	return func(c *callConfig) {
		c.delegationID = delegationID
	}
}

// WithRegistryDigest overrides the OneSay-Registry-Digest header for protocol-declaration operations.
func WithRegistryDigest(digest string) CallOption {
	return func(c *callConfig) {
		c.registryDigest = digest
		c.hasRegistryDigest = true
	}
}

// WithMaxResponseBytes overrides the maximum accepted response body byte limit for a single call.
func WithMaxResponseBytes(limit int64) CallOption {
	return func(c *callConfig) {
		c.maxResponseBytes = limit
	}
}

// WithRequestTimeout overrides the per-request Control HTTP timeout for a single call.
func WithRequestTimeout(timeout time.Duration) CallOption {
	return func(c *callConfig) {
		c.timeout = timeout
	}
}

func withAcceptedStatusCodes(codes ...int) CallOption {
	return func(c *callConfig) {
		c.acceptedStatusCodes = make(map[int]struct{}, len(codes))
		for _, code := range codes {
			c.acceptedStatusCodes[code] = struct{}{}
		}
	}
}

type authKind int

const (
	authKindAnonymous authKind = iota
	authKindStatic
	authKindProvider
)

type clientConfig struct {
	environment             control.Environment
	hasEnvironment          bool
	httpClient              *http.Client
	authKind                authKind
	staticToken             string
	tokenProvider           TokenProvider
	contractProtocol        *int
	registryDigest          string
	hasRegistryDigest       bool
	defaultTimeout          time.Duration
	defaultMaxResponseBytes int64
	idempotencyGenerator    func() string
}

// ClientOption configures a public/client-side Client.
type ClientOption func(*clientConfig)

// ServerClientOption configures a trusted backend ServerClient.
type ServerClientOption func(*clientConfig)

// WithEnvironment configures the target OneSay Control API environment (Production or Custom).
func WithEnvironment(env control.Environment) ClientOption {
	return func(c *clientConfig) {
		c.environment = env
		c.hasEnvironment = true
	}
}

// WithCustomBaseURL validates and configures a custom regional or local Control API base URL.
func WithCustomBaseURL(rawURL string) ClientOption {
	return func(c *clientConfig) {
		env, err := control.Custom(rawURL)
		if err != nil {
			c.environment = control.Environment{Name: "invalid", BaseURL: rawURL}
			c.hasEnvironment = true
			return
		}
		c.environment = env
		c.hasEnvironment = true
	}
}

// WithBearerToken configures a static short-lived bearer token on Client.
// Strictly rejects osp_* server API keys at construction time.
func WithBearerToken(token string) ClientOption {
	return func(c *clientConfig) {
		c.authKind = authKindStatic
		c.staticToken = token
	}
}

// WithTokenProvider configures a dynamic short-lived bearer token provider on Client.
// Strictly rejects osp_* server API keys on every invocation.
func WithTokenProvider(provider TokenProvider) ClientOption {
	return func(c *clientConfig) {
		c.authKind = authKindProvider
		c.tokenProvider = provider
	}
}

// WithHTTPClient injects a custom *http.Client (for testing, mTLS, or custom transports).
func WithHTTPClient(hc *http.Client) ClientOption {
	return func(c *clientConfig) {
		c.httpClient = hc
	}
}

// WithContractProtocol configures a served OneSay contract protocol version for declaration headers.
func WithContractProtocol(version int) ClientOption {
	return func(c *clientConfig) {
		v := version
		c.contractProtocol = &v
	}
}

// WithDefaultRegistryDigest configures an explicit 64-hex served OneSay-Registry-Digest header.
func WithDefaultRegistryDigest(digest string) ClientOption {
	return func(c *clientConfig) {
		c.registryDigest = digest
		c.hasRegistryDigest = true
	}
}

// WithDefaultTimeout configures the default per-request Control HTTP timeout.
func WithDefaultTimeout(timeout time.Duration) ClientOption {
	return func(c *clientConfig) {
		c.defaultTimeout = timeout
	}
}

// WithDefaultMaxResponseBytes configures the default maximum response body size in bytes.
func WithDefaultMaxResponseBytes(limit int64) ClientOption {
	return func(c *clientConfig) {
		c.defaultMaxResponseBytes = limit
	}
}

// WithIdempotencyKeyGenerator overrides the automatic Idempotency-Key generator.
func WithIdempotencyKeyGenerator(gen func() string) ClientOption {
	return func(c *clientConfig) {
		c.idempotencyGenerator = gen
	}
}

// WithServerEnvironment configures the target OneSay environment on ServerClient.
func WithServerEnvironment(env control.Environment) ServerClientOption {
	return func(c *clientConfig) {
		c.environment = env
		c.hasEnvironment = true
	}
}

// WithServerAPIKey configures a server-side osp_* API key or bearer credential on ServerClient.
func WithServerAPIKey(apiKey string) ServerClientOption {
	return func(c *clientConfig) {
		c.authKind = authKindStatic
		c.staticToken = apiKey
	}
}

// WithServerCredentialProvider configures a dynamic credential provider on ServerClient.
func WithServerCredentialProvider(provider TokenProvider) ServerClientOption {
	return func(c *clientConfig) {
		c.authKind = authKindProvider
		c.tokenProvider = provider
	}
}

// WithServerHTTPClient injects a custom *http.Client on ServerClient.
func WithServerHTTPClient(hc *http.Client) ServerClientOption {
	return func(c *clientConfig) {
		c.httpClient = hc
	}
}

// WithServerContractProtocol configures a served OneSay contract protocol version on ServerClient.
func WithServerContractProtocol(version int) ServerClientOption {
	return func(c *clientConfig) {
		v := version
		c.contractProtocol = &v
	}
}

// WithServerRegistryDigest configures an explicit served OneSay-Registry-Digest on ServerClient.
func WithServerRegistryDigest(digest string) ServerClientOption {
	return func(c *clientConfig) {
		c.registryDigest = digest
		c.hasRegistryDigest = true
	}
}

// WithServerDefaultTimeout configures the default per-request Control HTTP timeout on ServerClient.
func WithServerDefaultTimeout(timeout time.Duration) ServerClientOption {
	return func(c *clientConfig) {
		c.defaultTimeout = timeout
	}
}

// WithServerDefaultMaxResponseBytes configures the default max response bytes on ServerClient.
func WithServerDefaultMaxResponseBytes(limit int64) ServerClientOption {
	return func(c *clientConfig) {
		c.defaultMaxResponseBytes = limit
	}
}

// baseClient holds immutable, concurrency-safe transport and protocol state shared by Client and ServerClient.
type baseClient struct {
	environment             control.Environment
	httpClient              *http.Client
	allowServerAPIKey       bool
	authKind                authKind
	staticToken             string
	tokenProvider           TokenProvider
	registryDigest          string
	defaultTimeout          time.Duration
	defaultMaxResponseBytes int64
	idempotencyGenerator    func() string
}

// Client is a concurrency-safe Control API client for public, companion, and device applications.
// It strictly rejects server-only osp_* API keys both at construction time and on every TokenProvider call.
type Client struct {
	base *baseClient
}

// ServerClient is a concurrency-safe Control API client for trusted backend services.
// Unlike Client, ServerClient explicitly permits osp_* server API keys.
type ServerClient struct {
	base *baseClient
}

// NewClient constructs a Client for public, companion, or device applications.
// It rejects osp_* server API keys at construction time and enforces strict HTTPS / loopback URL validation.
func NewClient(opts ...ClientOption) (*Client, error) {
	cfg := clientConfig{
		environment:             control.Production(),
		defaultTimeout:          DefaultHTTPTimeout,
		defaultMaxResponseBytes: ControlMaxResponseBytes,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	base, err := buildBaseClient(cfg, false)
	if err != nil {
		return nil, err
	}
	return &Client{base: base}, nil
}

// NewServerClient constructs a ServerClient for trusted backend services.
// Requires an osp_* API key or backend credential provider (or explicit anonymous options for public reads).
func NewServerClient(opts ...ServerClientOption) (*ServerClient, error) {
	cfg := clientConfig{
		environment:             control.Production(),
		defaultTimeout:          DefaultHTTPTimeout,
		defaultMaxResponseBytes: ControlMaxResponseBytes,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	base, err := buildBaseClient(cfg, true)
	if err != nil {
		return nil, err
	}
	return &ServerClient{base: base}, nil
}

func buildBaseClient(cfg clientConfig, allowServerKey bool) (*baseClient, error) {
	env := cfg.environment
	if !cfg.hasEnvironment {
		env = control.Production()
	} else {
		validated, err := control.Custom(env.BaseURL)
		if err != nil {
			return nil, NewInvalidInputError(err.Error())
		}
		env.BaseURL = validated.BaseURL
		if env.Name == "" || env.Name == "invalid" {
			env.Name = validated.Name
		}
	}

	if cfg.defaultTimeout <= 0 || cfg.defaultTimeout > MaxHTTPTimeout {
		return nil, NewInvalidInputError(fmt.Sprintf("defaultTimeout must be > 0 and <= %s", MaxHTTPTimeout))
	}
	if cfg.defaultMaxResponseBytes < 1 {
		return nil, NewInvalidInputError("defaultMaxResponseBytes must be >= 1")
	}

	staticToken := cfg.staticToken
	if cfg.authKind == authKindStatic {
		var err error
		if allowServerKey {
			staticToken, err = ValidateServerCredential(cfg.staticToken)
		} else {
			staticToken, err = ValidateClientBearerToken(cfg.staticToken)
		}
		if err != nil {
			return nil, err
		}
	}
	if cfg.authKind == authKindProvider && cfg.tokenProvider == nil {
		return nil, NewInvalidInputError("token provider must not be nil")
	}

	resolvedDigest, err := resolveConfiguredProtocolDigest(cfg.contractProtocol, cfg.registryDigest, cfg.hasRegistryDigest)
	if err != nil {
		return nil, err
	}

	var hc *http.Client
	if cfg.httpClient == nil {
		hc = DefaultHTTPClient()
	} else {
		// Shallow-copy caller's *http.Client so we never mutate their struct, and unconditionally
		// refuse redirects to prevent cross-host credential/secret replay on 302/307/308 responses.
		cloned := *cfg.httpClient
		cloned.CheckRedirect = refuseRedirects
		hc = &cloned
	}
	gen := cfg.idempotencyGenerator
	if gen == nil {
		gen = func() string { return GenerateIdempotencyKey() }
	}

	return &baseClient{
		environment:             env,
		httpClient:              hc,
		allowServerAPIKey:       allowServerKey,
		authKind:                cfg.authKind,
		staticToken:             staticToken,
		tokenProvider:           cfg.tokenProvider,
		registryDigest:          resolvedDigest,
		defaultTimeout:          cfg.defaultTimeout,
		defaultMaxResponseBytes: cfg.defaultMaxResponseBytes,
		idempotencyGenerator:    gen,
	}, nil
}

// Environment returns the configured Control API Environment.
func (c *Client) Environment() control.Environment { return c.base.environment }

// Environment returns the configured Control API Environment.
func (c *ServerClient) Environment() control.Environment { return c.base.environment }

// HTTPClient returns the underlying *http.Client used by Client.
func (c *Client) HTTPClient() *http.Client { return c.base.httpClient }

// HTTPClient returns the underlying *http.Client used by ServerClient.
func (c *ServerClient) HTTPClient() *http.Client { return c.base.httpClient }

// ExecuteRaw executes any generated control.OperationID and returns the bounded raw HTTP response.
func (c *Client) ExecuteRaw(ctx context.Context, op control.OperationID, body any, opts ...CallOption) (*RawResponse, error) {
	return c.base.executeRaw(ctx, op, body, opts...)
}

// ExecuteRaw executes any generated control.OperationID using ServerClient credentials.
func (c *ServerClient) ExecuteRaw(ctx context.Context, op control.OperationID, body any, opts ...CallOption) (*RawResponse, error) {
	return c.base.executeRaw(ctx, op, body, opts...)
}

// Execute executes any generated control.OperationID with Client and decodes the JSON response into Resp.
func Execute[Resp any](ctx context.Context, c *Client, op control.OperationID, body any, opts ...CallOption) (Response[Resp], error) {
	if c == nil || c.base == nil {
		return Response[Resp]{}, NewInvalidInputError("client must not be nil")
	}
	return executeTyped[Resp](ctx, c.base, op, body, opts...)
}

// ExecuteServer executes any generated control.OperationID with ServerClient and decodes the JSON response into Resp.
func ExecuteServer[Resp any](ctx context.Context, c *ServerClient, op control.OperationID, body any, opts ...CallOption) (Response[Resp], error) {
	if c == nil || c.base == nil {
		return Response[Resp]{}, NewInvalidInputError("server client must not be nil")
	}
	return executeTyped[Resp](ctx, c.base, op, body, opts...)
}

func executeTyped[Resp any](ctx context.Context, b *baseClient, op control.OperationID, body any, opts ...CallOption) (Response[Resp], error) {
	raw, err := b.executeRaw(ctx, op, body, opts...)
	if err != nil {
		return Response[Resp]{}, err
	}
	var decoded Resp
	if err := json.Unmarshal(raw.Body, &decoded); err != nil {
		return Response[Resp]{}, NewResponseInvalidError(
			"OneSay API response failed schema decoding: "+err.Error(),
			raw.StatusCode,
			raw.RequestID,
		)
	}
	return Response[Resp]{
		Data:       decoded,
		StatusCode: raw.StatusCode,
		RequestID:  raw.RequestID,
		Headers:    raw.Headers,
	}, nil
}

func (b *baseClient) executeRaw(ctx context.Context, op control.OperationID, body any, opts ...CallOption) (*RawResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	spec, ok := control.LookupOperation(op)
	if !ok {
		return nil, NewInvalidInputError(fmt.Sprintf("unknown OneSay operation %q", op))
	}

	cfg := callConfig{
		maxResponseBytes: b.defaultMaxResponseBytes,
		timeout:          b.defaultTimeout,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.maxResponseBytes < 1 {
		return nil, NewInvalidInputError("maxResponseBytes must be >= 1")
	}
	if cfg.timeout <= 0 || cfg.timeout > MaxHTTPTimeout {
		return nil, NewInvalidInputError(fmt.Sprintf("timeout must be > 0 and <= %s", MaxHTTPTimeout))
	}

	targetURL, err := b.buildURL(spec, cfg.pathParams, cfg.query)
	if err != nil {
		return nil, err
	}

	var encodedBody []byte
	if body != nil {
		encodedBody, err = json.Marshal(body)
		if err != nil {
			return nil, NewInvalidInputError("unable to encode request body as JSON: " + err.Error())
		}
	}

	headers := make(http.Header)
	headers.Set("Accept", "application/json")

	// Authorization header: NEVER sent on anonymous or provisioning-code endpoints.
	switch spec.Auth {
	case control.AuthModeAnonymous, control.AuthModeProvisioningCode:
		// Strictly omitted.
	case control.AuthModeBearer, control.AuthModeDeviceSecret:
		token, err := b.resolveCredential(ctx)
		if err != nil {
			return nil, err
		}
		headers.Set("Authorization", "Bearer "+token)
	default:
		return nil, NewInvalidInputError(fmt.Sprintf("unsupported auth mode %q", spec.Auth))
	}

	// Canonical Idempotency-Key header.
	switch spec.Idempotency {
	case control.IdempotencyRequired:
		key := cfg.idempotencyKey
		if key == "" {
			key = b.idempotencyGenerator()
		}
		validKey, err := ValidateIdempotencyKey(key)
		if err != nil {
			return nil, err
		}
		headers.Set(control.IdempotencyKeyHeader, validKey)
	case control.IdempotencyOptional, control.IdempotencyNone:
		if cfg.idempotencyKey != "" {
			validKey, err := ValidateIdempotencyKey(cfg.idempotencyKey)
			if err != nil {
				return nil, err
			}
			headers.Set(control.IdempotencyKeyHeader, validKey)
		}
	}

	// Canonical OneSay-Delegation-Id header.
	if cfg.delegationID != "" {
		trimmedDelegation := strings.TrimSpace(cfg.delegationID)
		if trimmedDelegation == "" {
			return nil, NewInvalidInputError(control.DelegationIDHeader + " must not be empty")
		}
		if hasASCIIControl(trimmedDelegation) {
			return nil, NewInvalidInputError(control.DelegationIDHeader + " contains control characters")
		}
		headers.Set(control.DelegationIDHeader, trimmedDelegation)
	}

	// Canonical OneSay-Registry-Digest header rules:
	// 1. NEVER sent on Device-principal operations (Devices bind protocol via capability report/token).
	// 2. Sent ONLY on operations where spec.AdmitsRegistryDigest == true.
	// 3. NEVER auto-attached for unserved protocols (e.g., Protocol 7 pairing ops).
	// 4. On anonymous operations, never auto-attach client's default digest; send only if explicitly
	//    specified or required by a served protocol > SDKContractProtocol (e.g., Protocol 6 visitor consent).
	isDevicePrincipal := spec.IsDevicePrincipal || spec.Auth == control.AuthModeDeviceSecret || spec.Auth == control.AuthModeProvisioningCode
	if isDevicePrincipal {
		if cfg.hasRegistryDigest {
			return nil, NewInvalidInputError(fmt.Sprintf("device-principal operation %q must not send %s", spec.ID, control.RegistryDigestHeader))
		}
	} else if cfg.hasRegistryDigest {
		if !spec.AdmitsRegistryDigest {
			return nil, NewInvalidInputError(fmt.Sprintf("operation %q does not admit %s", spec.ID, control.RegistryDigestHeader))
		}
		validDigest, err := validateRegistryDigest(cfg.registryDigest)
		if err != nil {
			return nil, err
		}
		if proto, known := control.LookupContractProtocolByDigest(validDigest); known && !proto.Served {
			return nil, NewInvalidInputError(fmt.Sprintf("contract protocol v%d registry digest is not currently served", proto.Version))
		}
		headers.Set(control.RegistryDigestHeader, validDigest)
	} else if spec.AdmitsRegistryDigest {
		opProtoServed := spec.MinimumProtocol <= control.SDKContractProtocol
		var minProto control.ContractProtocol
		if p, found := control.LookupContractProtocol(spec.MinimumProtocol); found {
			minProto = p
			if p.Served {
				opProtoServed = true
			}
		}
		if opProtoServed {
			if spec.Auth == control.AuthModeAnonymous {
				if spec.MinimumProtocol > control.SDKContractProtocol && minProto.Served {
					headers.Set(control.RegistryDigestHeader, minProto.Digest)
				}
			} else if b.registryDigest != "" {
				headers.Set(control.RegistryDigestHeader, b.registryDigest)
			} else if spec.MinimumProtocol > control.SDKContractProtocol && minProto.Served {
				headers.Set(control.RegistryDigestHeader, minProto.Digest)
			}
		}
	}

	var bodyReader *bytes.Reader
	if encodedBody != nil {
		headers.Set("Content-Type", "application/json")
		bodyReader = bytes.NewReader(encodedBody)
	} else {
		bodyReader = bytes.NewReader(nil)
	}

	reqCtx, cancel := context.WithTimeout(ctx, cfg.timeout)
	defer cancel()

	var httpReq *http.Request
	if encodedBody != nil {
		httpReq, err = http.NewRequestWithContext(reqCtx, string(spec.Method), targetURL, bodyReader)
	} else {
		httpReq, err = http.NewRequestWithContext(reqCtx, string(spec.Method), targetURL, nil)
	}
	if err != nil {
		return nil, NewInvalidInputError("failed constructing HTTP request: " + err.Error())
	}
	httpReq.Header = headers

	resp, err := b.httpClient.Do(httpReq)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, NewCancelledError(err)
		}
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(reqCtx.Err(), context.DeadlineExceeded) {
			return nil, NewNetworkError("OneSay Control API HTTP request timed out", true, err)
		}
		return nil, NewNetworkError("OneSay Control API HTTP request failed: "+err.Error(), true, err)
	}
	defer resp.Body.Close()

	requestID := strings.TrimSpace(resp.Header.Get(control.RequestIDHeader))
	retryAfterMs := ParseRetryAfterMs(resp.Header.Get("Retry-After"), time.Now().UTC())

	if resp.ContentLength > cfg.maxResponseBytes {
		return nil, NewResponseTooLargeError(cfg.maxResponseBytes, resp.StatusCode, requestID)
	}

	respBody, err := ReadBoundedBody(resp.Body, cfg.maxResponseBytes, resp.StatusCode, requestID)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, &APIError{
			Code:      control.ErrorCodeMessageInvalid,
			RawCode:   string(control.ErrorCodeMessageInvalid),
			Status:    resp.StatusCode,
			Type:      "sdk.redirect_refused",
			Message:   fmt.Sprintf("OneSay Control API client refused HTTP %d redirect", resp.StatusCode),
			RequestID: requestID,
			Retryable: false,
		}
	}

	accepted := false
	if len(cfg.acceptedStatusCodes) > 0 {
		_, accepted = cfg.acceptedStatusCodes[resp.StatusCode]
	} else {
		accepted = resp.StatusCode >= 200 && resp.StatusCode <= 299
	}
	if !accepted {
		return nil, DecodeAPIError(respBody, resp.StatusCode, requestID, retryAfterMs)
	}

	return &RawResponse{
		StatusCode:   resp.StatusCode,
		RequestID:    requestID,
		Headers:      resp.Header.Clone(),
		Body:         respBody,
		RetryAfterMs: retryAfterMs,
	}, nil
}

func (b *baseClient) resolveCredential(ctx context.Context) (string, error) {
	switch b.authKind {
	case authKindAnonymous:
		return "", &APIError{
			Code:      control.ErrorCodeAuthenticationRequired,
			RawCode:   string(control.ErrorCodeAuthenticationRequired),
			Type:      "sdk.auth_required",
			Message:   "this operation requires a credential; client was initialized in anonymous mode",
			Retryable: false,
		}
	case authKindStatic:
		if b.allowServerAPIKey {
			return ValidateServerCredential(b.staticToken)
		}
		return ValidateClientBearerToken(b.staticToken)
	case authKindProvider:
		raw, err := b.tokenProvider(ctx)
		if err != nil {
			var apiErr *APIError
			if errors.As(err, &apiErr) {
				return "", apiErr
			}
			if errors.Is(err, context.Canceled) {
				return "", NewCancelledError(err)
			}
			return "", NewNetworkError("token provider failed: "+err.Error(), true, err)
		}
		if b.allowServerAPIKey {
			return ValidateServerCredential(raw)
		}
		return ValidateClientBearerToken(raw)
	default:
		return "", NewInvalidInputError("unsupported client authentication mode")
	}
}

func (b *baseClient) buildURL(spec control.OperationSpec, pathParams, query map[string]string) (string, error) {
	resolvedPath := spec.Path
	for _, name := range spec.PathParams {
		val := pathParams[name]
		if val == "" {
			return "", NewInvalidInputError(fmt.Sprintf("missing required path parameter %q for %s", name, spec.ID))
		}
		encoded := url.PathEscape(val)
		resolvedPath = strings.ReplaceAll(resolvedPath, "{"+name+"}", encoded)
	}
	if strings.Contains(resolvedPath, "{") {
		return "", NewInvalidInputError(fmt.Sprintf("unresolved path template parameter in %q", resolvedPath))
	}

	fullURL := b.environment.ResolveURL(resolvedPath)
	if len(query) == 0 {
		return fullURL, nil
	}
	u, err := url.Parse(fullURL)
	if err != nil {
		return "", NewInvalidInputError("failed parsing resolved operation URL: " + err.Error())
	}
	keys := make([]string, 0, len(query))
	for k := range query {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	q := u.Query()
	for _, k := range keys {
		q.Set(k, query[k])
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// --- Strongly-Typed RTC Operations ---

// CreateRTCConnection invokes POST /v1/rtc/connections, handling both 200/201 admission and 202 room preparation.
func (c *Client) CreateRTCConnection(ctx context.Context, req control.RTCConnectionCreateRequest, opts ...CallOption) (Response[RTCConnectionCreateResult], error) {
	return c.base.createRTCConnection(ctx, req, opts...)
}

// CreateRTCConnection invokes POST /v1/rtc/connections using ServerClient.
func (c *ServerClient) CreateRTCConnection(ctx context.Context, req control.RTCConnectionCreateRequest, opts ...CallOption) (Response[RTCConnectionCreateResult], error) {
	return c.base.createRTCConnection(ctx, req, opts...)
}

func (b *baseClient) createRTCConnection(ctx context.Context, req control.RTCConnectionCreateRequest, opts ...CallOption) (Response[RTCConnectionCreateResult], error) {
	callOpts := make([]CallOption, 0, len(opts)+2)
	callOpts = append(callOpts, WithMaxResponseBytes(RTCAndGuestMaxResponseBytes))
	callOpts = append(callOpts, opts...)
	callOpts = append(callOpts, withAcceptedStatusCodes(http.StatusOK, http.StatusCreated, http.StatusAccepted))

	raw, err := b.executeRaw(ctx, control.OperationCreateRTCConnection, req, callOpts...)
	if err != nil {
		return Response[RTCConnectionCreateResult]{}, err
	}
	if raw.StatusCode == http.StatusAccepted {
		var prep control.RTCRoomPreparationAcceptedResponse
		if err := json.Unmarshal(raw.Body, &prep); err != nil {
			return Response[RTCConnectionCreateResult]{}, NewResponseInvalidError("failed decoding 202 room preparation response: "+err.Error(), raw.StatusCode, raw.RequestID)
		}
		p := prep.Data
		return Response[RTCConnectionCreateResult]{
			Data:       RTCConnectionCreateResult{Preparing: &p},
			StatusCode: raw.StatusCode,
			RequestID:  raw.RequestID,
			Headers:    raw.Headers,
		}, nil
	}
	var admitted control.RTCConnectionCreateResponse
	if err := json.Unmarshal(raw.Body, &admitted); err != nil {
		return Response[RTCConnectionCreateResult]{}, NewResponseInvalidError("failed decoding RTC admission response: "+err.Error(), raw.StatusCode, raw.RequestID)
	}
	a := admitted.Data
	return Response[RTCConnectionCreateResult]{
		Data:       RTCConnectionCreateResult{Admitted: &a},
		StatusCode: raw.StatusCode,
		RequestID:  raw.RequestID,
		Headers:    raw.Headers,
	}, nil
}

// GetRTCConnection invokes GET /v1/rtc/connections/{connection_id}.
func (c *Client) GetRTCConnection(ctx context.Context, connectionID string, opts ...CallOption) (Response[control.RTCConnectionResource], error) {
	return c.base.getRTCConnection(ctx, connectionID, opts...)
}

// GetRTCConnection invokes GET /v1/rtc/connections/{connection_id} using ServerClient.
func (c *ServerClient) GetRTCConnection(ctx context.Context, connectionID string, opts ...CallOption) (Response[control.RTCConnectionResource], error) {
	return c.base.getRTCConnection(ctx, connectionID, opts...)
}

func (b *baseClient) getRTCConnection(ctx context.Context, connectionID string, opts ...CallOption) (Response[control.RTCConnectionResource], error) {
	callOpts := make([]CallOption, 0, len(opts)+2)
	callOpts = append(callOpts, WithMaxResponseBytes(RTCAndGuestMaxResponseBytes))
	callOpts = append(callOpts, opts...)
	callOpts = append(callOpts, WithPathParams(map[string]string{"connection_id": connectionID}))

	resp, err := executeTyped[control.RTCConnectionResponse](ctx, b, control.OperationGetRTCConnection, nil, callOpts...)
	if err != nil {
		return Response[control.RTCConnectionResource]{}, err
	}
	if resp.Data.Data.ConnectionID != connectionID {
		return Response[control.RTCConnectionResource]{}, &APIError{
			Code:      control.ErrorCodeMessageInvalid,
			RawCode:   string(control.ErrorCodeMessageInvalid),
			Status:    resp.StatusCode,
			Type:      "sdk.rtc_connection_mismatch",
			Message:   "RTC connection response targeted a different connection identifier",
			RequestID: resp.RequestID,
			Retryable: false,
		}
	}
	return Response[control.RTCConnectionResource]{
		Data:       resp.Data.Data,
		StatusCode: resp.StatusCode,
		RequestID:  resp.RequestID,
		Headers:    resp.Headers,
	}, nil
}

// RevokeRTCConnection invokes POST /v1/rtc/connections/{connection_id}/revoke.
func (c *Client) RevokeRTCConnection(ctx context.Context, connectionID string, opts ...CallOption) (Response[control.RTCConnectionResource], error) {
	return c.base.revokeRTCConnection(ctx, connectionID, opts...)
}

// RevokeRTCConnection invokes POST /v1/rtc/connections/{connection_id}/revoke using ServerClient.
func (c *ServerClient) RevokeRTCConnection(ctx context.Context, connectionID string, opts ...CallOption) (Response[control.RTCConnectionResource], error) {
	return c.base.revokeRTCConnection(ctx, connectionID, opts...)
}

func (b *baseClient) revokeRTCConnection(ctx context.Context, connectionID string, opts ...CallOption) (Response[control.RTCConnectionResource], error) {
	callOpts := make([]CallOption, 0, len(opts)+2)
	callOpts = append(callOpts, WithMaxResponseBytes(RTCAndGuestMaxResponseBytes))
	callOpts = append(callOpts, opts...)
	callOpts = append(callOpts, WithPathParams(map[string]string{"connection_id": connectionID}))

	resp, err := executeTyped[control.RTCConnectionResponse](ctx, b, control.OperationRevokeRTCConnection, struct{}{}, callOpts...)
	if err != nil {
		return Response[control.RTCConnectionResource]{}, err
	}
	if resp.Data.Data.ConnectionID != connectionID {
		return Response[control.RTCConnectionResource]{}, &APIError{
			Code:      control.ErrorCodeMessageInvalid,
			RawCode:   string(control.ErrorCodeMessageInvalid),
			Status:    resp.StatusCode,
			Type:      "sdk.rtc_connection_mismatch",
			Message:   "RTC revoke response targeted a different connection identifier",
			RequestID: resp.RequestID,
			Retryable: false,
		}
	}
	return Response[control.RTCConnectionResource]{
		Data:       resp.Data.Data,
		StatusCode: resp.StatusCode,
		RequestID:  resp.RequestID,
		Headers:    resp.Headers,
	}, nil
}

// GetRTCMediaKeys invokes GET /v1/rtc/connections/{connection_id}/media-keys.
func (c *Client) GetRTCMediaKeys(ctx context.Context, connectionID string, opts ...CallOption) (Response[control.RTCMediaKeysResource], error) {
	return c.base.getRTCMediaKeys(ctx, connectionID, opts...)
}

// GetRTCMediaKeys invokes GET /v1/rtc/connections/{connection_id}/media-keys using ServerClient.
func (c *ServerClient) GetRTCMediaKeys(ctx context.Context, connectionID string, opts ...CallOption) (Response[control.RTCMediaKeysResource], error) {
	return c.base.getRTCMediaKeys(ctx, connectionID, opts...)
}

func (b *baseClient) getRTCMediaKeys(ctx context.Context, connectionID string, opts ...CallOption) (Response[control.RTCMediaKeysResource], error) {
	callOpts := make([]CallOption, 0, len(opts)+2)
	callOpts = append(callOpts, WithMaxResponseBytes(RTCAndGuestMaxResponseBytes))
	callOpts = append(callOpts, opts...)
	callOpts = append(callOpts, WithPathParams(map[string]string{"connection_id": connectionID}))

	resp, err := executeTyped[control.RTCMediaKeysResponse](ctx, b, control.OperationGetRTCMediaKeys, nil, callOpts...)
	if err != nil {
		return Response[control.RTCMediaKeysResource]{}, err
	}
	return Response[control.RTCMediaKeysResource]{
		Data:       resp.Data.Data,
		StatusCode: resp.StatusCode,
		RequestID:  resp.RequestID,
		Headers:    resp.Headers,
	}, nil
}

// StartDeviceAgentCall invokes POST /v1/devices/{device_id}/agent-calls (Device principal; zero OneSay-Registry-Digest).
func (c *Client) StartDeviceAgentCall(ctx context.Context, deviceID string, req control.DeviceAgentCallStartRequest, opts ...CallOption) (Response[DeviceAgentCallStartResult], error) {
	return c.base.startDeviceAgentCall(ctx, deviceID, req, opts...)
}

// StartDeviceAgentCall invokes POST /v1/devices/{device_id}/agent-calls using ServerClient.
func (c *ServerClient) StartDeviceAgentCall(ctx context.Context, deviceID string, req control.DeviceAgentCallStartRequest, opts ...CallOption) (Response[DeviceAgentCallStartResult], error) {
	return c.base.startDeviceAgentCall(ctx, deviceID, req, opts...)
}

func (b *baseClient) startDeviceAgentCall(ctx context.Context, deviceID string, req control.DeviceAgentCallStartRequest, opts ...CallOption) (Response[DeviceAgentCallStartResult], error) {
	callOpts := make([]CallOption, 0, len(opts)+3)
	callOpts = append(callOpts, WithMaxResponseBytes(RTCAndGuestMaxResponseBytes))
	callOpts = append(callOpts, opts...)
	callOpts = append(callOpts, WithPathParams(map[string]string{"device_id": deviceID}))
	callOpts = append(callOpts, withAcceptedStatusCodes(http.StatusOK, http.StatusCreated, http.StatusAccepted))

	raw, err := b.executeRaw(ctx, control.OperationStartDeviceAgentCall, req, callOpts...)
	if err != nil {
		return Response[DeviceAgentCallStartResult]{}, err
	}
	if raw.StatusCode == http.StatusAccepted {
		var prep control.RTCRoomPreparationAcceptedResponse
		if err := json.Unmarshal(raw.Body, &prep); err != nil {
			return Response[DeviceAgentCallStartResult]{}, NewResponseInvalidError("failed decoding 202 device room preparation response: "+err.Error(), raw.StatusCode, raw.RequestID)
		}
		p := prep.Data
		return Response[DeviceAgentCallStartResult]{
			Data:       DeviceAgentCallStartResult{Preparing: &p},
			StatusCode: raw.StatusCode,
			RequestID:  raw.RequestID,
			Headers:    raw.Headers,
		}, nil
	}
	var started control.DeviceAgentCallResponse
	if err := json.Unmarshal(raw.Body, &started); err != nil {
		return Response[DeviceAgentCallStartResult]{}, NewResponseInvalidError("failed decoding device agent call response: "+err.Error(), raw.StatusCode, raw.RequestID)
	}
	s := started.Data
	return Response[DeviceAgentCallStartResult]{
		Data:       DeviceAgentCallStartResult{Started: &s},
		StatusCode: raw.StatusCode,
		RequestID:  raw.RequestID,
		Headers:    raw.Headers,
	}, nil
}

// GetDeviceAgentCall invokes GET /v1/devices/{device_id}/agent-calls (Device principal; zero OneSay-Registry-Digest).
func (c *Client) GetDeviceAgentCall(ctx context.Context, deviceID string, opts ...CallOption) (Response[[]control.DeviceAgentCallState], error) {
	return c.base.getDeviceAgentCall(ctx, deviceID, opts...)
}

// GetDeviceAgentCall invokes GET /v1/devices/{device_id}/agent-calls using ServerClient.
func (c *ServerClient) GetDeviceAgentCall(ctx context.Context, deviceID string, opts ...CallOption) (Response[[]control.DeviceAgentCallState], error) {
	return c.base.getDeviceAgentCall(ctx, deviceID, opts...)
}

func (b *baseClient) getDeviceAgentCall(ctx context.Context, deviceID string, opts ...CallOption) (Response[[]control.DeviceAgentCallState], error) {
	callOpts := make([]CallOption, 0, len(opts)+2)
	callOpts = append(callOpts, WithMaxResponseBytes(RTCAndGuestMaxResponseBytes))
	callOpts = append(callOpts, opts...)
	callOpts = append(callOpts, WithPathParams(map[string]string{"device_id": deviceID}))

	resp, err := executeTyped[control.DeviceAgentCallListResponse](ctx, b, control.OperationGetDeviceAgentCall, nil, callOpts...)
	if err != nil {
		return Response[[]control.DeviceAgentCallState]{}, err
	}
	return Response[[]control.DeviceAgentCallState]{
		Data:       resp.Data.Data,
		StatusCode: resp.StatusCode,
		RequestID:  resp.RequestID,
		Headers:    resp.Headers,
	}, nil
}

// --- Strongly-Typed Anonymous Guest & Visitor Consent Operations ---

// JoinAgentCall invokes anonymous POST /v1/agent-calls/join (NEVER sends Authorization).
func (c *Client) JoinAgentCall(ctx context.Context, req control.AgentCallJoinRequest, opts ...CallOption) (Response[control.AgentCallJoinResource], error) {
	return c.base.joinAgentCall(ctx, req, opts...)
}

// JoinAgentCall invokes anonymous POST /v1/agent-calls/join (NEVER sends Authorization).
func (c *ServerClient) JoinAgentCall(ctx context.Context, req control.AgentCallJoinRequest, opts ...CallOption) (Response[control.AgentCallJoinResource], error) {
	return c.base.joinAgentCall(ctx, req, opts...)
}

func (b *baseClient) joinAgentCall(ctx context.Context, req control.AgentCallJoinRequest, opts ...CallOption) (Response[control.AgentCallJoinResource], error) {
	var probe callConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&probe)
		}
	}

	callOpts := make([]CallOption, 0, len(opts)+2)
	callOpts = append(callOpts, WithMaxResponseBytes(RTCAndGuestMaxResponseBytes))
	callOpts = append(callOpts, opts...)

	if req.VisitorContentConsent != nil {
		digest, err := resolveVisitorConsentDigest(probe.registryDigest, probe.hasRegistryDigest)
		if err != nil {
			return Response[control.AgentCallJoinResource]{}, err
		}
		callOpts = append(callOpts, WithRegistryDigest(digest))
	}

	resp, err := executeTyped[control.AgentCallJoinResponse](ctx, b, control.OperationJoinAgentCall, req, callOpts...)
	if err != nil {
		return Response[control.AgentCallJoinResource]{}, err
	}
	return Response[control.AgentCallJoinResource]{
		Data:       resp.Data.Data,
		StatusCode: resp.StatusCode,
		RequestID:  resp.RequestID,
		Headers:    resp.Headers,
	}, nil
}

// GrantVisitorContentConsent invokes anonymous POST /v1/agent-calls/visitor-consent/grant (NEVER sends Authorization).
func (c *Client) GrantVisitorContentConsent(ctx context.Context, req control.VisitorConsentRequest, opts ...CallOption) (Response[control.VisitorContentConsentResource], error) {
	return c.base.grantVisitorContentConsent(ctx, req, opts...)
}

// GrantVisitorContentConsent invokes anonymous POST /v1/agent-calls/visitor-consent/grant (NEVER sends Authorization).
func (c *ServerClient) GrantVisitorContentConsent(ctx context.Context, req control.VisitorConsentRequest, opts ...CallOption) (Response[control.VisitorContentConsentResource], error) {
	return c.base.grantVisitorContentConsent(ctx, req, opts...)
}

func (b *baseClient) grantVisitorContentConsent(ctx context.Context, req control.VisitorConsentRequest, opts ...CallOption) (Response[control.VisitorContentConsentResource], error) {
	var probe callConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&probe)
		}
	}
	digest, err := resolveVisitorConsentDigest(probe.registryDigest, probe.hasRegistryDigest)
	if err != nil {
		return Response[control.VisitorContentConsentResource]{}, err
	}
	callOpts := make([]CallOption, 0, len(opts)+2)
	callOpts = append(callOpts, WithMaxResponseBytes(RTCAndGuestMaxResponseBytes))
	callOpts = append(callOpts, opts...)
	callOpts = append(callOpts, WithRegistryDigest(digest))

	resp, err := executeTyped[control.VisitorConsentResponse](ctx, b, control.OperationGrantVisitorContentConsent, req, callOpts...)
	if err != nil {
		return Response[control.VisitorContentConsentResource]{}, err
	}
	return Response[control.VisitorContentConsentResource]{
		Data:       resp.Data.Data,
		StatusCode: resp.StatusCode,
		RequestID:  resp.RequestID,
		Headers:    resp.Headers,
	}, nil
}

// WithdrawVisitorContentConsent invokes anonymous POST /v1/agent-calls/visitor-consent/withdraw (NEVER sends Authorization).
func (c *Client) WithdrawVisitorContentConsent(ctx context.Context, req control.VisitorConsentWithdrawRequest, opts ...CallOption) (Response[control.VisitorContentConsentResource], error) {
	return c.base.withdrawVisitorContentConsent(ctx, req, opts...)
}

// WithdrawVisitorContentConsent invokes anonymous POST /v1/agent-calls/visitor-consent/withdraw (NEVER sends Authorization).
func (c *ServerClient) WithdrawVisitorContentConsent(ctx context.Context, req control.VisitorConsentWithdrawRequest, opts ...CallOption) (Response[control.VisitorContentConsentResource], error) {
	return c.base.withdrawVisitorContentConsent(ctx, req, opts...)
}

func (b *baseClient) withdrawVisitorContentConsent(ctx context.Context, req control.VisitorConsentWithdrawRequest, opts ...CallOption) (Response[control.VisitorContentConsentResource], error) {
	var probe callConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&probe)
		}
	}
	digest, err := resolveVisitorConsentDigest(probe.registryDigest, probe.hasRegistryDigest)
	if err != nil {
		return Response[control.VisitorContentConsentResource]{}, err
	}
	callOpts := make([]CallOption, 0, len(opts)+2)
	callOpts = append(callOpts, WithMaxResponseBytes(RTCAndGuestMaxResponseBytes))
	callOpts = append(callOpts, opts...)
	callOpts = append(callOpts, WithRegistryDigest(digest))

	resp, err := executeTyped[control.VisitorConsentResponse](ctx, b, control.OperationWithdrawVisitorContentConsent, req, callOpts...)
	if err != nil {
		return Response[control.VisitorContentConsentResource]{}, err
	}
	return Response[control.VisitorContentConsentResource]{
		Data:       resp.Data.Data,
		StatusCode: resp.StatusCode,
		RequestID:  resp.RequestID,
		Headers:    resp.Headers,
	}, nil
}

// --- Strongly-Typed RFC 8628 Hardware Companion Pairing Operations ---

// LookupDevicePairing invokes GET /v1/device-pairings/lookup?user_code=... and verifies zero secret fields in wire payload.
func (c *Client) LookupDevicePairing(ctx context.Context, userCode string, opts ...CallOption) (Response[control.DevicePairingLookupResource], error) {
	return c.base.lookupDevicePairing(ctx, userCode, opts...)
}

// LookupDevicePairing invokes GET /v1/device-pairings/lookup?user_code=... using ServerClient.
func (c *ServerClient) LookupDevicePairing(ctx context.Context, userCode string, opts ...CallOption) (Response[control.DevicePairingLookupResource], error) {
	return c.base.lookupDevicePairing(ctx, userCode, opts...)
}

func (b *baseClient) lookupDevicePairing(ctx context.Context, userCode string, opts ...CallOption) (Response[control.DevicePairingLookupResource], error) {
	normalized, err := NormalizePairingUserCode(userCode)
	if err != nil {
		return Response[control.DevicePairingLookupResource]{}, err
	}
	callOpts := make([]CallOption, 0, len(opts)+1)
	callOpts = append(callOpts, opts...)
	callOpts = append(callOpts, WithQueryParams(map[string]string{"user_code": normalized}))

	raw, err := b.executeRaw(ctx, control.OperationLookupDevicePairingSession, nil, callOpts...)
	if err != nil {
		return Response[control.DevicePairingLookupResource]{}, err
	}
	if err := AssertNoForbiddenPairingSecrets(raw.Body); err != nil {
		return Response[control.DevicePairingLookupResource]{}, err
	}
	var env control.DevicePairingLookupResponse
	if err := json.Unmarshal(raw.Body, &env); err != nil {
		return Response[control.DevicePairingLookupResource]{}, NewResponseInvalidError("failed decoding pairing lookup response: "+err.Error(), raw.StatusCode, raw.RequestID)
	}
	return Response[control.DevicePairingLookupResource]{
		Data:       env.Data,
		StatusCode: raw.StatusCode,
		RequestID:  raw.RequestID,
		Headers:    raw.Headers,
	}, nil
}

// ClaimDevicePairing invokes POST /v1/device-pairings/claim, normalizing user_code and verifying zero secret fields.
func (c *Client) ClaimDevicePairing(ctx context.Context, req control.DevicePairingConfirmRequest, opts ...CallOption) (Response[control.DevicePairingClaimResource], error) {
	return c.base.claimDevicePairing(ctx, req, opts...)
}

// ClaimDevicePairing invokes POST /v1/device-pairings/claim using ServerClient.
func (c *ServerClient) ClaimDevicePairing(ctx context.Context, req control.DevicePairingConfirmRequest, opts ...CallOption) (Response[control.DevicePairingClaimResource], error) {
	return c.base.claimDevicePairing(ctx, req, opts...)
}

func (b *baseClient) claimDevicePairing(ctx context.Context, req control.DevicePairingConfirmRequest, opts ...CallOption) (Response[control.DevicePairingClaimResource], error) {
	normalized, err := NormalizePairingUserCode(req.UserCode)
	if err != nil {
		return Response[control.DevicePairingClaimResource]{}, err
	}
	req.UserCode = normalized

	raw, err := b.executeRaw(ctx, control.OperationClaimDevicePairingSession, req, opts...)
	if err != nil {
		return Response[control.DevicePairingClaimResource]{}, err
	}
	if err := AssertNoForbiddenPairingSecrets(raw.Body); err != nil {
		return Response[control.DevicePairingClaimResource]{}, err
	}
	var env control.DevicePairingConfirmResponse
	if err := json.Unmarshal(raw.Body, &env); err != nil {
		return Response[control.DevicePairingClaimResource]{}, NewResponseInvalidError("failed decoding pairing claim response: "+err.Error(), raw.StatusCode, raw.RequestID)
	}
	return Response[control.DevicePairingClaimResource]{
		Data:       env.Data,
		StatusCode: raw.StatusCode,
		RequestID:  raw.RequestID,
		Headers:    raw.Headers,
	}, nil
}

// ListMyDevices invokes GET /v1/me/devices and verifies zero secret fields in wire payload.
func (c *Client) ListMyDevices(ctx context.Context, includeRevoked bool, opts ...CallOption) (Response[[]control.MyDeviceSummary], error) {
	return c.base.listMyDevices(ctx, includeRevoked, opts...)
}

// ListMyDevices invokes GET /v1/me/devices using ServerClient.
func (c *ServerClient) ListMyDevices(ctx context.Context, includeRevoked bool, opts ...CallOption) (Response[[]control.MyDeviceSummary], error) {
	return c.base.listMyDevices(ctx, includeRevoked, opts...)
}

func (b *baseClient) listMyDevices(ctx context.Context, includeRevoked bool, opts ...CallOption) (Response[[]control.MyDeviceSummary], error) {
	callOpts := make([]CallOption, 0, len(opts)+1)
	callOpts = append(callOpts, opts...)
	if includeRevoked {
		callOpts = append(callOpts, WithQueryParams(map[string]string{"include_revoked": "true"}))
	}

	raw, err := b.executeRaw(ctx, control.OperationListMyDevices, nil, callOpts...)
	if err != nil {
		return Response[[]control.MyDeviceSummary]{}, err
	}
	if err := AssertNoForbiddenPairingSecrets(raw.Body); err != nil {
		return Response[[]control.MyDeviceSummary]{}, err
	}
	var env control.MyDeviceListResponse
	if err := json.Unmarshal(raw.Body, &env); err != nil {
		return Response[[]control.MyDeviceSummary]{}, NewResponseInvalidError("failed decoding my-devices response: "+err.Error(), raw.StatusCode, raw.RequestID)
	}
	return Response[[]control.MyDeviceSummary]{
		Data:       env.Data,
		StatusCode: raw.StatusCode,
		RequestID:  raw.RequestID,
		Headers:    raw.Headers,
	}, nil
}

// --- Protocol Digest Helpers ---

func validateRegistryDigest(raw string) (string, error) {
	if len(raw) != 64 {
		return "", NewInvalidInputError("OneSay-Registry-Digest must be a 64-character lowercase hex SHA-256 digest")
	}
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f')) {
			return "", NewInvalidInputError("OneSay-Registry-Digest must be a 64-character lowercase hex SHA-256 digest")
		}
	}
	return raw, nil
}

func resolveConfiguredProtocolDigest(protocolVersion *int, explicitDigest string, hasExplicitDigest bool) (string, error) {
	var versionProto control.ContractProtocol
	if protocolVersion != nil {
		p, ok := control.LookupContractProtocol(*protocolVersion)
		if !ok {
			return "", NewInvalidInputError(fmt.Sprintf("unknown contract protocol version v%d", *protocolVersion))
		}
		if !p.Served {
			return "", NewInvalidInputError(fmt.Sprintf("contract protocol v%d is not currently served; choose a served protocol", p.Version))
		}
		versionProto = p
	}
	if hasExplicitDigest {
		valid, err := validateRegistryDigest(explicitDigest)
		if err != nil {
			return "", err
		}
		if matched, ok := control.LookupContractProtocolByDigest(valid); ok && !matched.Served {
			return "", NewInvalidInputError(fmt.Sprintf("contract protocol v%d registry digest is not currently served", matched.Version))
		}
		if protocolVersion != nil && versionProto.Digest != valid {
			return "", NewInvalidInputError("configured contractProtocol and registryDigest refer to different contract protocols")
		}
		return valid, nil
	}
	if protocolVersion != nil {
		return versionProto.Digest, nil
	}
	return "", nil
}

func resolveVisitorConsentDigest(explicitDigest string, hasExplicit bool) (string, error) {
	if hasExplicit {
		valid, err := validateRegistryDigest(explicitDigest)
		if err != nil {
			return "", err
		}
		if matched, ok := control.LookupContractProtocolByDigest(valid); ok {
			if matched.Version <= 5 {
				return "", NewInvalidInputError("visitor content consent requires contract protocol 6 or newer")
			}
			if !matched.Served {
				return "", NewInvalidInputError(fmt.Sprintf("contract protocol v%d is not currently served", matched.Version))
			}
		}
		return valid, nil
	}
	p6, ok := control.LookupContractProtocol(6)
	if !ok {
		return "", NewInvalidInputError("contract protocol v6 metadata is unavailable")
	}
	return p6.Digest, nil
}
