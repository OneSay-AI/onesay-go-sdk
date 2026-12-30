// Code generated from OneSay canonical specs (SHA-256: 420a29b11204e51c46186cd6f814146ba35c8abce5808ab228c44376cb5c8ca9). DO NOT EDIT.

package control

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
)

const (
	SpecSHA256               = "420a29b11204e51c46186cd6f814146ba35c8abce5808ab228c44376cb5c8ca9"
	DefaultProductionBaseURL = "https://api.onesay.com"
	CurrentContractProtocol  = 11
	SDKContractProtocol      = 5
	OperationCount           = 193
	ErrorCodeCount           = 112
	RegistryDigestHeader     = "OneSay-Registry-Digest"
	IdempotencyKeyHeader     = "Idempotency-Key"
	DelegationIDHeader       = "OneSay-Delegation-Id"
	RequestIDHeader          = "X-OneSay-Request-ID"
)

var (
	servedContractProtocols           = []int{5, 6, 7, 8, 9, 10, 11}
	forbiddenClientCredentialPrefixes = []string{"osp_"}
	legacyForbiddenDomain             = strings.Join([]string{"onesay", "io"}, ".")
)

// ServedContractProtocols returns a defensive copy of the served contract protocol versions.
func ServedContractProtocols() []int {
	return slices.Clone(servedContractProtocols)
}

// ForbiddenClientCredentialPrefixes returns a defensive copy of credential prefixes forbidden in client apps.
func ForbiddenClientCredentialPrefixes() []string {
	return slices.Clone(forbiddenClientCredentialPrefixes)
}

// Environment configures the target OneSay Control API base URL for Production or custom regions.
type Environment struct {
	Name    string
	BaseURL string
}

// Production returns the default multi-region OneSay Production Control API environment.
func Production() Environment {
	return Environment{
		Name:    "production",
		BaseURL: DefaultProductionBaseURL,
	}
}

// DefaultEnvironment returns the default OneSay Production environment.
func DefaultEnvironment() Environment {
	return Production()
}

// Custom validates and creates an Environment targeting a custom Control API root URL.
// Enforces HTTPS (or loopback HTTP on localhost / 127.0.0.1 / ::1), rejects userinfo, query,
// fragment, and retired legacy domains, and normalizes trailing slashes and `/v1`.
func Custom(rawURL string) (Environment, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || strings.ContainsAny(trimmed, " \t\r\n") {
		return Environment{}, errors.New("onesay: environment base URL is invalid")
	}
	if strings.ContainsAny(trimmed, "?#") {
		return Environment{}, errors.New("onesay: environment base URL must not contain credentials, query parameters, or fragments")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.Hostname() == "" {
		return Environment{}, errors.New("onesay: environment base URL is invalid")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || parsed.RawFragment != "" {
		return Environment{}, errors.New("onesay: environment base URL must not contain credentials, query parameters, or fragments")
	}
	scheme := strings.ToLower(parsed.Scheme)
	hostname := strings.ToLower(parsed.Hostname())
	normalizedHost := strings.TrimRight(hostname, ".")
	if normalizedHost == legacyForbiddenDomain || strings.HasSuffix(normalizedHost, "."+legacyForbiddenDomain) {
		return Environment{}, errors.New("onesay: environment base URL must not target a retired legacy domain")
	}
	isLoopback := hostname == "localhost" || hostname == "127.0.0.1" || hostname == "::1"
	if !(scheme == "https" || (scheme == "http" && isLoopback)) {
		return Environment{}, errors.New("onesay: environment base URL must use HTTPS (or loopback HTTP for local development)")
	}
	cleanPath := strings.TrimRight(parsed.Path, "/")
	if cleanPath == "/v1" || strings.HasSuffix(cleanPath, "/v1") {
		cleanPath = strings.TrimRight(strings.TrimSuffix(cleanPath, "/v1"), "/")
	}
	normalized := url.URL{
		Scheme: scheme,
		Host:   strings.ToLower(parsed.Host),
		Path:   cleanPath,
	}
	result := strings.TrimRight(normalized.String(), "/")
	if result == "" {
		return Environment{}, errors.New("onesay: environment base URL is invalid")
	}
	return Environment{
		Name:    "custom",
		BaseURL: result,
	}, nil
}

// MustCustom validates rawURL via Custom and panics if invalid.
func MustCustom(rawURL string) Environment {
	env, err := Custom(rawURL)
	if err != nil {
		panic(fmt.Sprintf("invalid OneSay custom environment URL %q: %v", rawURL, err))
	}
	return env
}

// APIBaseURL returns the versioned `/v1` API root URL for the environment.
func (e Environment) APIBaseURL() string {
	return strings.TrimRight(e.BaseURL, "/") + "/v1"
}

// ResolveURL joins a canonical operation path against the environment root URL.
func (e Environment) ResolveURL(path string) string {
	normalized := path
	if !strings.HasPrefix(normalized, "/") {
		normalized = "/" + normalized
	}
	return strings.TrimRight(e.BaseURL, "/") + normalized
}

// ContractProtocol describes a canonical OneSay contract protocol version and registry digest.
type ContractProtocol struct {
	Version int
	Digest  string
	Served  bool
}

var contractProtocols = map[int]ContractProtocol{
	1:  {Version: 1, Digest: "9b51fe333df7b3136d2eb20bc0725b810663a40bf66dc62ae234d1f593d850bf", Served: false},
	2:  {Version: 2, Digest: "c372c6fc5dab8ed24436d6fcb6585f4d12ff4dd9ba5a94e9e7f466847194c959", Served: false},
	3:  {Version: 3, Digest: "c9b916e050fc3a91e086ee2b8ea6dc49d5ca6fe5dc70eb66422df07750f17cbe", Served: false},
	4:  {Version: 4, Digest: "7b6208391d017afd946df1f141590365c6c8f66d178eefdda04bf5f0ea257f72", Served: false},
	5:  {Version: 5, Digest: "b442540b23c2af9877d21bd0a993e9be041fc7970c6f92ea9703a0402a15fbd7", Served: true},
	6:  {Version: 6, Digest: "a4c96fea09f5a2f0b9dd7587208f2d85a7c51db65a6b53a283a3960d8460c24b", Served: true},
	7:  {Version: 7, Digest: "24a36dbdc049996010ac0bfe5a209967d9f23dc7f7915a7f979363eb9f1fedd5", Served: true},
	8:  {Version: 8, Digest: "4f49b0e27f0fd7c3e158ea8b64a6b3225de862aed4745483342ffbc789b60227", Served: true},
	9:  {Version: 9, Digest: "7aafc612011dbf95ff651fcc81d7dd503045184d02ed2342c75f7d4fc177285b", Served: true},
	10: {Version: 10, Digest: "b3f1e7772a569b71650ce0c1c1486f4eb34395c8e16430a05ead76a56cd62432", Served: true},
	11: {Version: 11, Digest: "2470b44be9e7ffc33ea3adbd3036dcd50dd0f72d298d21e03ca1d6832b6b4e2c", Served: true},
}

// CurrentProtocol returns the current canonical ContractProtocol metadata.
func CurrentProtocol() ContractProtocol {
	return contractProtocols[CurrentContractProtocol]
}

// SDKDefaultProtocol returns the default SDK ContractProtocol metadata.
func SDKDefaultProtocol() ContractProtocol {
	return contractProtocols[SDKContractProtocol]
}

// ContractProtocolsMap returns a defensive copy of all known contract protocols keyed by version.
func ContractProtocolsMap() map[int]ContractProtocol {
	return maps.Clone(contractProtocols)
}

// LookupContractProtocol returns the ContractProtocol matching version, if known.
func LookupContractProtocol(version int) (ContractProtocol, bool) {
	proto, ok := contractProtocols[version]
	return proto, ok
}

// LookupContractProtocolByDigest returns the ContractProtocol matching a registry digest.
func LookupContractProtocolByDigest(digest string) (ContractProtocol, bool) {
	for _, proto := range contractProtocols {
		if proto.Digest == digest {
			return proto, true
		}
	}
	return ContractProtocol{}, false
}

// ErrorCode represents a canonical OneSay error code derived from the OneSay error catalog.
type ErrorCode string

const (
	ErrorCodeAclListFull                          ErrorCode = "acl_list_full"
	ErrorCodeAgentBusy                            ErrorCode = "agent_busy"
	ErrorCodeAgentControlTimeout                  ErrorCode = "agent_control_timeout"
	ErrorCodeAgentControlUnsupported              ErrorCode = "agent_control_unsupported"
	ErrorCodeAgentExecutionNotActive              ErrorCode = "agent_execution_not_active"
	ErrorCodeAgentOutputDisabled                  ErrorCode = "agent_output_disabled"
	ErrorCodeAgentProfileBindingRequiresRepublish ErrorCode = "agent_profile_binding_requires_republish"
	ErrorCodeAgentProfileInvalid                  ErrorCode = "agent_profile_invalid"
	ErrorCodeAgentProfileVersionStale             ErrorCode = "agent_profile_version_stale"
	ErrorCodeAgentVerbatimSpeechUnsupported       ErrorCode = "agent_verbatim_speech_unsupported"
	ErrorCodeAppSessionClosed                     ErrorCode = "app_session_closed"
	ErrorCodeAppSessionExpired                    ErrorCode = "app_session_expired"
	ErrorCodeAppSessionRevoked                    ErrorCode = "app_session_revoked"
	ErrorCodeApplicationIncompatible              ErrorCode = "application_incompatible"
	ErrorCodeApplicationRequirementsMissing       ErrorCode = "application_requirements_missing"
	ErrorCodeArtifactNotFound                     ErrorCode = "artifact_not_found"
	ErrorCodeArtifactUnavailable                  ErrorCode = "artifact_unavailable"
	ErrorCodeAudioFormatUnsupported               ErrorCode = "audio_format_unsupported"
	ErrorCodeAuthenticationRequired               ErrorCode = "authentication_required"
	ErrorCodeAuthorityRevisionExhausted           ErrorCode = "authority_revision_exhausted"
	ErrorCodeBillingProductUnavailable            ErrorCode = "billing_product_unavailable"
	ErrorCodeBillingProviderUnavailable           ErrorCode = "billing_provider_unavailable"
	ErrorCodeBillingRefundExceedsRemaining        ErrorCode = "billing_refund_exceeds_remaining"
	ErrorCodeBoardNotEnabled                      ErrorCode = "board_not_enabled"
	ErrorCodeBudgetExceeded                       ErrorCode = "budget_exceeded"
	ErrorCodeCapabilityAuthorityUnavailable       ErrorCode = "capability_authority_unavailable"
	ErrorCodeCapabilityEvidenceInvalid            ErrorCode = "capability_evidence_invalid"
	ErrorCodeCapabilityNotEnabled                 ErrorCode = "capability_not_enabled"
	ErrorCodeCapabilityRegistryMismatch           ErrorCode = "capability_registry_mismatch"
	ErrorCodeCapabilityRevisionConflict           ErrorCode = "capability_revision_conflict"
	ErrorCodeCapacityBusy                         ErrorCode = "capacity_busy"
	ErrorCodeCapacityExceeded                     ErrorCode = "capacity_exceeded"
	ErrorCodeCatalogDraftStale                    ErrorCode = "catalog_draft_stale"
	ErrorCodeClientAudioCaptureFailed             ErrorCode = "client_audio_capture_failed"
	ErrorCodeClientBufferOverflow                 ErrorCode = "client_buffer_overflow"
	ErrorCodeClientDeviceNotFound                 ErrorCode = "client_device_not_found"
	ErrorCodeClientNetworkUnavailable             ErrorCode = "client_network_unavailable"
	ErrorCodeClientNoMemory                       ErrorCode = "client_no_memory"
	ErrorCodeClientPermissionDenied               ErrorCode = "client_permission_denied"
	ErrorCodeConsentDenied                        ErrorCode = "consent_denied"
	ErrorCodeConsentRequestMismatch               ErrorCode = "consent_request_mismatch"
	ErrorCodeConsentRequired                      ErrorCode = "consent_required"
	ErrorCodeContentBlocked                       ErrorCode = "content_blocked"
	ErrorCodeCredentialExpired                    ErrorCode = "credential_expired"
	ErrorCodeCredentialRevoked                    ErrorCode = "credential_revoked"
	ErrorCodeDelegationExpired                    ErrorCode = "delegation_expired"
	ErrorCodeDelegationRequired                   ErrorCode = "delegation_required"
	ErrorCodeDelegationRevoked                    ErrorCode = "delegation_revoked"
	ErrorCodeDelegationScopeExceeded              ErrorCode = "delegation_scope_exceeded"
	ErrorCodeDeviceAlreadyClaimed                 ErrorCode = "device_already_claimed"
	ErrorCodeDeviceCapabilityReportMissing        ErrorCode = "device_capability_report_missing"
	ErrorCodeDeviceCapabilityReportStale          ErrorCode = "device_capability_report_stale"
	ErrorCodeDeviceCapabilityUnavailable          ErrorCode = "device_capability_unavailable"
	ErrorCodeDeviceConfigurationInvalid           ErrorCode = "device_configuration_invalid"
	ErrorCodeDeviceConfigurationVersionStale      ErrorCode = "device_configuration_version_stale"
	ErrorCodeDeviceRevoked                        ErrorCode = "device_revoked"
	ErrorCodeFrameInvalid                         ErrorCode = "frame_invalid"
	ErrorCodeFrameTooLarge                        ErrorCode = "frame_too_large"
	ErrorCodeGrantMissing                         ErrorCode = "grant_missing"
	ErrorCodeHeartbeatTimeout                     ErrorCode = "heartbeat_timeout"
	ErrorCodeIdempotencyConflict                  ErrorCode = "idempotency_conflict"
	ErrorCodeMemoryBackendUnavailable             ErrorCode = "memory_backend_unavailable"
	ErrorCodeMemoryConfigInvalid                  ErrorCode = "memory_config_invalid"
	ErrorCodeMemoryConfigUnsupported              ErrorCode = "memory_config_unsupported"
	ErrorCodeMessageIDConflict                    ErrorCode = "message_id_conflict"
	ErrorCodeMessageInvalid                       ErrorCode = "message_invalid"
	ErrorCodeNoActiveTurn                         ErrorCode = "no_active_turn"
	ErrorCodeNoSpeech                             ErrorCode = "no_speech"
	ErrorCodeOauthClientNotAllowed                ErrorCode = "oauth_client_not_allowed"
	ErrorCodeOauthResourceInvalid                 ErrorCode = "oauth_resource_invalid"
	ErrorCodeOrderQuoteStale                      ErrorCode = "order_quote_stale"
	ErrorCodeOrderRevisionStale                   ErrorCode = "order_revision_stale"
	ErrorCodePairingCodeInvalid                   ErrorCode = "pairing_code_invalid"
	ErrorCodePairingSessionExpired                ErrorCode = "pairing_session_expired"
	ErrorCodeParticipantLimitReached              ErrorCode = "participant_limit_reached"
	ErrorCodePrincipalSuspended                   ErrorCode = "principal_suspended"
	ErrorCodeProjectEnvironmentMismatch           ErrorCode = "project_environment_mismatch"
	ErrorCodeProtocolSequenceConflict             ErrorCode = "protocol_sequence_conflict"
	ErrorCodeProtocolVersionUnsupported           ErrorCode = "protocol_version_unsupported"
	ErrorCodeProviderAuthenticationFailed         ErrorCode = "provider_authentication_failed"
	ErrorCodeProviderInvalidResponse              ErrorCode = "provider_invalid_response"
	ErrorCodeProviderRateLimited                  ErrorCode = "provider_rate_limited"
	ErrorCodeProviderTimeout                      ErrorCode = "provider_timeout"
	ErrorCodeProviderUnavailable                  ErrorCode = "provider_unavailable"
	ErrorCodeQuotaExceeded                        ErrorCode = "quota_exceeded"
	ErrorCodeRateLimited                          ErrorCode = "rate_limited"
	ErrorCodeReservationFailed                    ErrorCode = "reservation_failed"
	ErrorCodeResourceBusy                         ErrorCode = "resource_busy"
	ErrorCodeResourceNotFound                     ErrorCode = "resource_not_found"
	ErrorCodeResourceOwnerMismatch                ErrorCode = "resource_owner_mismatch"
	ErrorCodeResourceStateInvalid                 ErrorCode = "resource_state_invalid"
	ErrorCodeResumeStateExpired                   ErrorCode = "resume_state_expired"
	ErrorCodeRoomClosed                           ErrorCode = "room_closed"
	ErrorCodeSandboxNotConfigured                 ErrorCode = "sandbox_not_configured"
	ErrorCodeSequenceGap                          ErrorCode = "sequence_gap"
	ErrorCodeServiceUnavailable                   ErrorCode = "service_unavailable"
	ErrorCodeSignalNotFound                       ErrorCode = "signal_not_found"
	ErrorCodeSourceNotFound                       ErrorCode = "source_not_found"
	ErrorCodeTaskCancelled                        ErrorCode = "task_cancelled"
	ErrorCodeTaskInputInvalid                     ErrorCode = "task_input_invalid"
	ErrorCodeTaskNotFound                         ErrorCode = "task_not_found"
	ErrorCodeTaskProfileInputUnsupported          ErrorCode = "task_profile_input_unsupported"
	ErrorCodeTaskTimeout                          ErrorCode = "task_timeout"
	ErrorCodeTicketConsumed                       ErrorCode = "ticket_consumed"
	ErrorCodeTicketExpired                        ErrorCode = "ticket_expired"
	ErrorCodeTicketInvalid                        ErrorCode = "ticket_invalid"
	ErrorCodeTokenAudienceInvalid                 ErrorCode = "token_audience_invalid"
	ErrorCodeTokenExpired                         ErrorCode = "token_expired"
	ErrorCodeTokenInvalid                         ErrorCode = "token_invalid"
	ErrorCodeUnsupportedContent                   ErrorCode = "unsupported_content"
	ErrorCodeUsagePipelineUnavailable             ErrorCode = "usage_pipeline_unavailable"
	ErrorCodeVisitorBusy                          ErrorCode = "visitor_busy"
)

// ErrorCodeMetadata holds canonical HTTP status, retryability, and category for an ErrorCode.
type ErrorCodeMetadata struct {
	Code       ErrorCode
	Category   string
	HTTPStatus int
	Retryable  bool
}

var errorCodes = map[ErrorCode]ErrorCodeMetadata{
	ErrorCodeAclListFull:                          {Code: ErrorCodeAclListFull, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeAgentBusy:                            {Code: ErrorCodeAgentBusy, Category: "resource", HTTPStatus: 409, Retryable: true},
	ErrorCodeAgentControlTimeout:                  {Code: ErrorCodeAgentControlTimeout, Category: "task_provider", HTTPStatus: 504, Retryable: true},
	ErrorCodeAgentControlUnsupported:              {Code: ErrorCodeAgentControlUnsupported, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeAgentExecutionNotActive:              {Code: ErrorCodeAgentExecutionNotActive, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeAgentOutputDisabled:                  {Code: ErrorCodeAgentOutputDisabled, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeAgentProfileBindingRequiresRepublish: {Code: ErrorCodeAgentProfileBindingRequiresRepublish, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeAgentProfileInvalid:                  {Code: ErrorCodeAgentProfileInvalid, Category: "validation", HTTPStatus: 422, Retryable: false},
	ErrorCodeAgentProfileVersionStale:             {Code: ErrorCodeAgentProfileVersionStale, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeAgentVerbatimSpeechUnsupported:       {Code: ErrorCodeAgentVerbatimSpeechUnsupported, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeAppSessionClosed:                     {Code: ErrorCodeAppSessionClosed, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeAppSessionExpired:                    {Code: ErrorCodeAppSessionExpired, Category: "resource", HTTPStatus: 410, Retryable: false},
	ErrorCodeAppSessionRevoked:                    {Code: ErrorCodeAppSessionRevoked, Category: "authorization", HTTPStatus: 403, Retryable: false},
	ErrorCodeApplicationIncompatible:              {Code: ErrorCodeApplicationIncompatible, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeApplicationRequirementsMissing:       {Code: ErrorCodeApplicationRequirementsMissing, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeArtifactNotFound:                     {Code: ErrorCodeArtifactNotFound, Category: "resource", HTTPStatus: 404, Retryable: false},
	ErrorCodeArtifactUnavailable:                  {Code: ErrorCodeArtifactUnavailable, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeAudioFormatUnsupported:               {Code: ErrorCodeAudioFormatUnsupported, Category: "protocol", HTTPStatus: 415, Retryable: false},
	ErrorCodeAuthenticationRequired:               {Code: ErrorCodeAuthenticationRequired, Category: "authentication", HTTPStatus: 401, Retryable: false},
	ErrorCodeAuthorityRevisionExhausted:           {Code: ErrorCodeAuthorityRevisionExhausted, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeBillingProductUnavailable:            {Code: ErrorCodeBillingProductUnavailable, Category: "resource", HTTPStatus: 404, Retryable: false},
	ErrorCodeBillingProviderUnavailable:           {Code: ErrorCodeBillingProviderUnavailable, Category: "task_provider", HTTPStatus: 503, Retryable: true},
	ErrorCodeBillingRefundExceedsRemaining:        {Code: ErrorCodeBillingRefundExceedsRemaining, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeBoardNotEnabled:                      {Code: ErrorCodeBoardNotEnabled, Category: "authorization", HTTPStatus: 403, Retryable: false},
	ErrorCodeBudgetExceeded:                       {Code: ErrorCodeBudgetExceeded, Category: "quota_rate", HTTPStatus: 429, Retryable: false},
	ErrorCodeCapabilityAuthorityUnavailable:       {Code: ErrorCodeCapabilityAuthorityUnavailable, Category: "resource", HTTPStatus: 503, Retryable: true},
	ErrorCodeCapabilityEvidenceInvalid:            {Code: ErrorCodeCapabilityEvidenceInvalid, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeCapabilityNotEnabled:                 {Code: ErrorCodeCapabilityNotEnabled, Category: "resource", HTTPStatus: 403, Retryable: false},
	ErrorCodeCapabilityRegistryMismatch:           {Code: ErrorCodeCapabilityRegistryMismatch, Category: "protocol", HTTPStatus: 409, Retryable: false},
	ErrorCodeCapabilityRevisionConflict:           {Code: ErrorCodeCapabilityRevisionConflict, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeCapacityBusy:                         {Code: ErrorCodeCapacityBusy, Category: "quota_rate", HTTPStatus: 429, Retryable: true},
	ErrorCodeCapacityExceeded:                     {Code: ErrorCodeCapacityExceeded, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeCatalogDraftStale:                    {Code: ErrorCodeCatalogDraftStale, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeClientAudioCaptureFailed:             {Code: ErrorCodeClientAudioCaptureFailed, Category: "client_esp32", HTTPStatus: 0, Retryable: true},
	ErrorCodeClientBufferOverflow:                 {Code: ErrorCodeClientBufferOverflow, Category: "client_esp32", HTTPStatus: 0, Retryable: false},
	ErrorCodeClientDeviceNotFound:                 {Code: ErrorCodeClientDeviceNotFound, Category: "client_esp32", HTTPStatus: 0, Retryable: false},
	ErrorCodeClientNetworkUnavailable:             {Code: ErrorCodeClientNetworkUnavailable, Category: "client_esp32", HTTPStatus: 0, Retryable: true},
	ErrorCodeClientNoMemory:                       {Code: ErrorCodeClientNoMemory, Category: "client_esp32", HTTPStatus: 0, Retryable: false},
	ErrorCodeClientPermissionDenied:               {Code: ErrorCodeClientPermissionDenied, Category: "client_esp32", HTTPStatus: 0, Retryable: false},
	ErrorCodeConsentDenied:                        {Code: ErrorCodeConsentDenied, Category: "agent", HTTPStatus: 403, Retryable: false},
	ErrorCodeConsentRequestMismatch:               {Code: ErrorCodeConsentRequestMismatch, Category: "agent", HTTPStatus: 409, Retryable: false},
	ErrorCodeConsentRequired:                      {Code: ErrorCodeConsentRequired, Category: "agent", HTTPStatus: 409, Retryable: false},
	ErrorCodeContentBlocked:                       {Code: ErrorCodeContentBlocked, Category: "task_provider", HTTPStatus: 422, Retryable: false},
	ErrorCodeCredentialExpired:                    {Code: ErrorCodeCredentialExpired, Category: "authentication", HTTPStatus: 401, Retryable: false},
	ErrorCodeCredentialRevoked:                    {Code: ErrorCodeCredentialRevoked, Category: "authentication", HTTPStatus: 401, Retryable: false},
	ErrorCodeDelegationExpired:                    {Code: ErrorCodeDelegationExpired, Category: "agent", HTTPStatus: 410, Retryable: false},
	ErrorCodeDelegationRequired:                   {Code: ErrorCodeDelegationRequired, Category: "agent", HTTPStatus: 403, Retryable: false},
	ErrorCodeDelegationRevoked:                    {Code: ErrorCodeDelegationRevoked, Category: "agent", HTTPStatus: 403, Retryable: false},
	ErrorCodeDelegationScopeExceeded:              {Code: ErrorCodeDelegationScopeExceeded, Category: "agent", HTTPStatus: 403, Retryable: false},
	ErrorCodeDeviceAlreadyClaimed:                 {Code: ErrorCodeDeviceAlreadyClaimed, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeDeviceCapabilityReportMissing:        {Code: ErrorCodeDeviceCapabilityReportMissing, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeDeviceCapabilityReportStale:          {Code: ErrorCodeDeviceCapabilityReportStale, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeDeviceCapabilityUnavailable:          {Code: ErrorCodeDeviceCapabilityUnavailable, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeDeviceConfigurationInvalid:           {Code: ErrorCodeDeviceConfigurationInvalid, Category: "validation", HTTPStatus: 422, Retryable: false},
	ErrorCodeDeviceConfigurationVersionStale:      {Code: ErrorCodeDeviceConfigurationVersionStale, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeDeviceRevoked:                        {Code: ErrorCodeDeviceRevoked, Category: "authorization", HTTPStatus: 403, Retryable: false},
	ErrorCodeFrameInvalid:                         {Code: ErrorCodeFrameInvalid, Category: "protocol", HTTPStatus: 400, Retryable: false},
	ErrorCodeFrameTooLarge:                        {Code: ErrorCodeFrameTooLarge, Category: "protocol", HTTPStatus: 413, Retryable: false},
	ErrorCodeGrantMissing:                         {Code: ErrorCodeGrantMissing, Category: "authorization", HTTPStatus: 403, Retryable: false},
	ErrorCodeHeartbeatTimeout:                     {Code: ErrorCodeHeartbeatTimeout, Category: "protocol", HTTPStatus: 408, Retryable: true},
	ErrorCodeIdempotencyConflict:                  {Code: ErrorCodeIdempotencyConflict, Category: "request", HTTPStatus: 409, Retryable: false},
	ErrorCodeMemoryBackendUnavailable:             {Code: ErrorCodeMemoryBackendUnavailable, Category: "validation", HTTPStatus: 422, Retryable: false},
	ErrorCodeMemoryConfigInvalid:                  {Code: ErrorCodeMemoryConfigInvalid, Category: "validation", HTTPStatus: 422, Retryable: false},
	ErrorCodeMemoryConfigUnsupported:              {Code: ErrorCodeMemoryConfigUnsupported, Category: "validation", HTTPStatus: 422, Retryable: false},
	ErrorCodeMessageIDConflict:                    {Code: ErrorCodeMessageIDConflict, Category: "protocol", HTTPStatus: 409, Retryable: false},
	ErrorCodeMessageInvalid:                       {Code: ErrorCodeMessageInvalid, Category: "protocol", HTTPStatus: 400, Retryable: false},
	ErrorCodeNoActiveTurn:                         {Code: ErrorCodeNoActiveTurn, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeNoSpeech:                             {Code: ErrorCodeNoSpeech, Category: "task_provider", HTTPStatus: 422, Retryable: false},
	ErrorCodeOauthClientNotAllowed:                {Code: ErrorCodeOauthClientNotAllowed, Category: "agent", HTTPStatus: 403, Retryable: false},
	ErrorCodeOauthResourceInvalid:                 {Code: ErrorCodeOauthResourceInvalid, Category: "agent", HTTPStatus: 401, Retryable: false},
	ErrorCodeOrderQuoteStale:                      {Code: ErrorCodeOrderQuoteStale, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeOrderRevisionStale:                   {Code: ErrorCodeOrderRevisionStale, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodePairingCodeInvalid:                   {Code: ErrorCodePairingCodeInvalid, Category: "validation", HTTPStatus: 400, Retryable: false},
	ErrorCodePairingSessionExpired:                {Code: ErrorCodePairingSessionExpired, Category: "resource", HTTPStatus: 410, Retryable: false},
	ErrorCodeParticipantLimitReached:              {Code: ErrorCodeParticipantLimitReached, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodePrincipalSuspended:                   {Code: ErrorCodePrincipalSuspended, Category: "authorization", HTTPStatus: 403, Retryable: false},
	ErrorCodeProjectEnvironmentMismatch:           {Code: ErrorCodeProjectEnvironmentMismatch, Category: "authorization", HTTPStatus: 403, Retryable: false},
	ErrorCodeProtocolSequenceConflict:             {Code: ErrorCodeProtocolSequenceConflict, Category: "protocol", HTTPStatus: 409, Retryable: false},
	ErrorCodeProtocolVersionUnsupported:           {Code: ErrorCodeProtocolVersionUnsupported, Category: "protocol", HTTPStatus: 400, Retryable: false},
	ErrorCodeProviderAuthenticationFailed:         {Code: ErrorCodeProviderAuthenticationFailed, Category: "task_provider", HTTPStatus: 502, Retryable: false},
	ErrorCodeProviderInvalidResponse:              {Code: ErrorCodeProviderInvalidResponse, Category: "task_provider", HTTPStatus: 502, Retryable: true},
	ErrorCodeProviderRateLimited:                  {Code: ErrorCodeProviderRateLimited, Category: "task_provider", HTTPStatus: 503, Retryable: true},
	ErrorCodeProviderTimeout:                      {Code: ErrorCodeProviderTimeout, Category: "task_provider", HTTPStatus: 504, Retryable: true},
	ErrorCodeProviderUnavailable:                  {Code: ErrorCodeProviderUnavailable, Category: "task_provider", HTTPStatus: 503, Retryable: true},
	ErrorCodeQuotaExceeded:                        {Code: ErrorCodeQuotaExceeded, Category: "quota_rate", HTTPStatus: 429, Retryable: false},
	ErrorCodeRateLimited:                          {Code: ErrorCodeRateLimited, Category: "quota_rate", HTTPStatus: 429, Retryable: true},
	ErrorCodeReservationFailed:                    {Code: ErrorCodeReservationFailed, Category: "quota_rate", HTTPStatus: 409, Retryable: true},
	ErrorCodeResourceBusy:                         {Code: ErrorCodeResourceBusy, Category: "client_esp32", HTTPStatus: 0, Retryable: true},
	ErrorCodeResourceNotFound:                     {Code: ErrorCodeResourceNotFound, Category: "resource", HTTPStatus: 404, Retryable: false},
	ErrorCodeResourceOwnerMismatch:                {Code: ErrorCodeResourceOwnerMismatch, Category: "authorization", HTTPStatus: 403, Retryable: false},
	ErrorCodeResourceStateInvalid:                 {Code: ErrorCodeResourceStateInvalid, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeResumeStateExpired:                   {Code: ErrorCodeResumeStateExpired, Category: "protocol", HTTPStatus: 410, Retryable: false},
	ErrorCodeRoomClosed:                           {Code: ErrorCodeRoomClosed, Category: "resource", HTTPStatus: 409, Retryable: false},
	ErrorCodeSandboxNotConfigured:                 {Code: ErrorCodeSandboxNotConfigured, Category: "resource", HTTPStatus: 503, Retryable: false},
	ErrorCodeSequenceGap:                          {Code: ErrorCodeSequenceGap, Category: "protocol", HTTPStatus: 409, Retryable: true},
	ErrorCodeServiceUnavailable:                   {Code: ErrorCodeServiceUnavailable, Category: "resource", HTTPStatus: 503, Retryable: true},
	ErrorCodeSignalNotFound:                       {Code: ErrorCodeSignalNotFound, Category: "resource", HTTPStatus: 404, Retryable: false},
	ErrorCodeSourceNotFound:                       {Code: ErrorCodeSourceNotFound, Category: "resource", HTTPStatus: 404, Retryable: false},
	ErrorCodeTaskCancelled:                        {Code: ErrorCodeTaskCancelled, Category: "task_provider", HTTPStatus: 409, Retryable: false},
	ErrorCodeTaskInputInvalid:                     {Code: ErrorCodeTaskInputInvalid, Category: "validation", HTTPStatus: 422, Retryable: false},
	ErrorCodeTaskNotFound:                         {Code: ErrorCodeTaskNotFound, Category: "resource", HTTPStatus: 404, Retryable: false},
	ErrorCodeTaskProfileInputUnsupported:          {Code: ErrorCodeTaskProfileInputUnsupported, Category: "validation", HTTPStatus: 422, Retryable: false},
	ErrorCodeTaskTimeout:                          {Code: ErrorCodeTaskTimeout, Category: "task_provider", HTTPStatus: 504, Retryable: true},
	ErrorCodeTicketConsumed:                       {Code: ErrorCodeTicketConsumed, Category: "authentication", HTTPStatus: 409, Retryable: false},
	ErrorCodeTicketExpired:                        {Code: ErrorCodeTicketExpired, Category: "authentication", HTTPStatus: 401, Retryable: false},
	ErrorCodeTicketInvalid:                        {Code: ErrorCodeTicketInvalid, Category: "authentication", HTTPStatus: 401, Retryable: false},
	ErrorCodeTokenAudienceInvalid:                 {Code: ErrorCodeTokenAudienceInvalid, Category: "authentication", HTTPStatus: 401, Retryable: false},
	ErrorCodeTokenExpired:                         {Code: ErrorCodeTokenExpired, Category: "authentication", HTTPStatus: 401, Retryable: false},
	ErrorCodeTokenInvalid:                         {Code: ErrorCodeTokenInvalid, Category: "authentication", HTTPStatus: 401, Retryable: false},
	ErrorCodeUnsupportedContent:                   {Code: ErrorCodeUnsupportedContent, Category: "request", HTTPStatus: 409, Retryable: false},
	ErrorCodeUsagePipelineUnavailable:             {Code: ErrorCodeUsagePipelineUnavailable, Category: "quota_rate", HTTPStatus: 503, Retryable: true},
	ErrorCodeVisitorBusy:                          {Code: ErrorCodeVisitorBusy, Category: "quota_rate", HTTPStatus: 429, Retryable: false},
}

// ErrorCodesMap returns a defensive copy of all canonical error code metadata.
func ErrorCodesMap() map[ErrorCode]ErrorCodeMetadata {
	return maps.Clone(errorCodes)
}

// Metadata returns the canonical metadata for c.
func (c ErrorCode) Metadata() (ErrorCodeMetadata, bool) {
	meta, ok := errorCodes[c]
	return meta, ok
}

// HTTPStatus returns the canonical HTTP status code for c, or 0 for client-local errors.
func (c ErrorCode) HTTPStatus() int {
	return errorCodes[c].HTTPStatus
}

// Retryable reports whether c is canonically retryable.
func (c ErrorCode) Retryable() bool {
	return errorCodes[c].Retryable
}

// Category returns the canonical error category for c.
func (c ErrorCode) Category() string {
	return errorCodes[c].Category
}

// HTTPMethod represents an HTTP method used by a canonical OneSay operation.
type HTTPMethod string

const (
	HTTPMethodGET     HTTPMethod = "GET"
	HTTPMethodPOST    HTTPMethod = "POST"
	HTTPMethodPUT     HTTPMethod = "PUT"
	HTTPMethodPATCH   HTTPMethod = "PATCH"
	HTTPMethodDELETE  HTTPMethod = "DELETE"
	HTTPMethodHEAD    HTTPMethod = "HEAD"
	HTTPMethodOPTIONS HTTPMethod = "OPTIONS"
	HTTPMethodTRACE   HTTPMethod = "TRACE"
)

// AuthMode classifies the authentication requirement of a OneSay operation.
type AuthMode string

const (
	AuthModeBearer           AuthMode = "bearer"
	AuthModeAnonymous        AuthMode = "anonymous"
	AuthModeDeviceSecret     AuthMode = "device_secret"
	AuthModeProvisioningCode AuthMode = "provisioning_code"
)

// IdempotencyMode classifies the Idempotency-Key requirement of a OneSay operation.
type IdempotencyMode string

const (
	IdempotencyRequired IdempotencyMode = "required"
	IdempotencyOptional IdempotencyMode = "optional"
	IdempotencyNone     IdempotencyMode = "none"
)

// OperationID identifies a canonical public OneSay OpenAPI operation.
type OperationID string

const (
	OperationAcceptMerchantOrder                    OperationID = "acceptMerchantOrder"
	OperationAcceptOrganizationInvitation           OperationID = "acceptOrganizationInvitation"
	OperationApproveAgentSandboxAction              OperationID = "approveAgentSandboxAction"
	OperationArchiveAgentDefinition                 OperationID = "archiveAgentDefinition"
	OperationArchiveProject                         OperationID = "archiveProject"
	OperationAuthorizeIntegrationConnection         OperationID = "authorizeIntegrationConnection"
	OperationCancelMerchantOrder                    OperationID = "cancelMerchantOrder"
	OperationCancelTask                             OperationID = "cancelTask"
	OperationClaimDevicePairingSession              OperationID = "claimDevicePairingSession"
	OperationClearAgentDefinitionBrainSecret        OperationID = "clearAgentDefinitionBrainSecret"
	OperationCloseAppSession                        OperationID = "closeAppSession"
	OperationCloseRoom                              OperationID = "closeRoom"
	OperationCompleteMerchantOrder                  OperationID = "completeMerchantOrder"
	OperationCreateAgentDefinition                  OperationID = "createAgentDefinition"
	OperationCreateAgentExecution                   OperationID = "createAgentExecution"
	OperationCreateAgentSandboxSession              OperationID = "createAgentSandboxSession"
	OperationCreateAppSession                       OperationID = "createAppSession"
	OperationCreateApplication                      OperationID = "createApplication"
	OperationCreateCallSummary                      OperationID = "createCallSummary"
	OperationCreateCatalog                          OperationID = "createCatalog"
	OperationCreateConsentRequest                   OperationID = "createConsentRequest"
	OperationCreateContextSnapshot                  OperationID = "createContextSnapshot"
	OperationCreateCredential                       OperationID = "createCredential"
	OperationCreateDelegation                       OperationID = "createDelegation"
	OperationCreateDevice                           OperationID = "createDevice"
	OperationCreateDevicePairingSession             OperationID = "createDevicePairingSession"
	OperationCreateDeviceProvisioningSession        OperationID = "createDeviceProvisioningSession"
	OperationCreateIntegrationConnection            OperationID = "createIntegrationConnection"
	OperationCreateMerchantOrder                    OperationID = "createMerchantOrder"
	OperationCreateOrganization                     OperationID = "createOrganization"
	OperationCreateOrganizationInvitation           OperationID = "createOrganizationInvitation"
	OperationCreateOrganizationMembership           OperationID = "createOrganizationMembership"
	OperationCreateProject                          OperationID = "createProject"
	OperationCreateRTCConnection                    OperationID = "createRTCConnection"
	OperationCreateRealtimeConnection               OperationID = "createRealtimeConnection"
	OperationCreateRoom                             OperationID = "createRoom"
	OperationCreateRoomInvitation                   OperationID = "createRoomInvitation"
	OperationCreateRoomInvitationConnection         OperationID = "createRoomInvitationConnection"
	OperationCreateSource                           OperationID = "createSource"
	OperationCreateStandingDelegation               OperationID = "createStandingDelegation"
	OperationCreateTask                             OperationID = "createTask"
	OperationCreateVoiceWidget                      OperationID = "createVoiceWidget"
	OperationCreateVoiceWidgetCall                  OperationID = "createVoiceWidgetCall"
	OperationCreateWebhookEndpoint                  OperationID = "createWebhookEndpoint"
	OperationDecideConsentRequest                   OperationID = "decideConsentRequest"
	OperationDeleteWebhookEndpoint                  OperationID = "deleteWebhookEndpoint"
	OperationDisableInbox                           OperationID = "disableInbox"
	OperationDisableWebhookEndpoint                 OperationID = "disableWebhookEndpoint"
	OperationEnableInbox                            OperationID = "enableInbox"
	OperationEnableWebhookEndpoint                  OperationID = "enableWebhookEndpoint"
	OperationEndRTCPublication                      OperationID = "endRTCPublication"
	OperationEvaluateApplicationCompatibility       OperationID = "evaluateApplicationCompatibility"
	OperationExchangeDeviceAccessToken              OperationID = "exchangeDeviceAccessToken"
	OperationExchangeDeviceProvisioningCode         OperationID = "exchangeDeviceProvisioningCode"
	OperationGetAction                              OperationID = "getAction"
	OperationGetAgentDefinition                     OperationID = "getAgentDefinition"
	OperationGetAgentExecution                      OperationID = "getAgentExecution"
	OperationGetAgentSandboxSession                 OperationID = "getAgentSandboxSession"
	OperationGetAppSession                          OperationID = "getAppSession"
	OperationGetAppSessionCapabilities              OperationID = "getAppSessionCapabilities"
	OperationGetApplication                         OperationID = "getApplication"
	OperationGetApplicationRequirements             OperationID = "getApplicationRequirements"
	OperationGetArtifact                            OperationID = "getArtifact"
	OperationGetBillingBalance                      OperationID = "getBillingBalance"
	OperationGetBillingOrder                        OperationID = "getBillingOrder"
	OperationGetCapability                          OperationID = "getCapability"
	OperationGetCatalog                             OperationID = "getCatalog"
	OperationGetConsentRequest                      OperationID = "getConsentRequest"
	OperationGetContextSnapshot                     OperationID = "getContextSnapshot"
	OperationGetCredential                          OperationID = "getCredential"
	OperationGetCurrentCredential                   OperationID = "getCurrentCredential"
	OperationGetCurrentUser                         OperationID = "getCurrentUser"
	OperationGetDelegation                          OperationID = "getDelegation"
	OperationGetDeveloperLogTimeline                OperationID = "getDeveloperLogTimeline"
	OperationGetDevice                              OperationID = "getDevice"
	OperationGetDeviceAgentCall                     OperationID = "getDeviceAgentCall"
	OperationGetDeviceConfigurationOptions          OperationID = "getDeviceConfigurationOptions"
	OperationGetDeviceConfigurationOverrides        OperationID = "getDeviceConfigurationOverrides"
	OperationGetDeviceFlashConfiguration            OperationID = "getDeviceFlashConfiguration"
	OperationGetEffectiveDeviceConfiguration        OperationID = "getEffectiveDeviceConfiguration"
	OperationGetEnvironmentDeviceConfiguration      OperationID = "getEnvironmentDeviceConfiguration"
	OperationGetIntegrationConnection               OperationID = "getIntegrationConnection"
	OperationGetMerchantOrder                       OperationID = "getMerchantOrder"
	OperationGetOrganization                        OperationID = "getOrganization"
	OperationGetOrganizationDeviceConfiguration     OperationID = "getOrganizationDeviceConfiguration"
	OperationGetOwnDeviceConfiguration              OperationID = "getOwnDeviceConfiguration"
	OperationGetPayOrder                            OperationID = "getPayOrder"
	OperationGetProject                             OperationID = "getProject"
	OperationGetProjectDeviceConfiguration          OperationID = "getProjectDeviceConfiguration"
	OperationGetPublishedCatalog                    OperationID = "getPublishedCatalog"
	OperationGetRTCConnection                       OperationID = "getRTCConnection"
	OperationGetRTCConnectionPresence               OperationID = "getRTCConnectionPresence"
	OperationGetRTCMediaKeys                        OperationID = "getRTCMediaKeys"
	OperationGetRealtimeCapabilities                OperationID = "getRealtimeCapabilities"
	OperationGetRoom                                OperationID = "getRoom"
	OperationGetSource                              OperationID = "getSource"
	OperationGetTask                                OperationID = "getTask"
	OperationGetUsageSummary                        OperationID = "getUsageSummary"
	OperationGetVoiceWidget                         OperationID = "getVoiceWidget"
	OperationGetVoiceWidgetPublicConfig             OperationID = "getVoiceWidgetPublicConfig"
	OperationGetWebhookEndpoint                     OperationID = "getWebhookEndpoint"
	OperationGrantAgentCallVisitorContentConsent    OperationID = "grantAgentCallVisitorContentConsent"
	OperationGrantVisitorContentConsent             OperationID = "grantVisitorContentConsent"
	OperationJoinAgentCall                          OperationID = "joinAgentCall"
	OperationListActions                            OperationID = "listActions"
	OperationListAgentDefinitionVersions            OperationID = "listAgentDefinitionVersions"
	OperationListAgentDefinitions                   OperationID = "listAgentDefinitions"
	OperationListApplications                       OperationID = "listApplications"
	OperationListArtifacts                          OperationID = "listArtifacts"
	OperationListBillingDocuments                   OperationID = "listBillingDocuments"
	OperationListBillingOrders                      OperationID = "listBillingOrders"
	OperationListBillingProducts                    OperationID = "listBillingProducts"
	OperationListCapabilities                       OperationID = "listCapabilities"
	OperationListCatalogs                           OperationID = "listCatalogs"
	OperationListCredentials                        OperationID = "listCredentials"
	OperationListDelegations                        OperationID = "listDelegations"
	OperationListDeveloperLogs                      OperationID = "listDeveloperLogs"
	OperationListDevices                            OperationID = "listDevices"
	OperationListInboxBindings                      OperationID = "listInboxBindings"
	OperationListIntegrationConnections             OperationID = "listIntegrationConnections"
	OperationListMerchantOrders                     OperationID = "listMerchantOrders"
	OperationListMyDevices                          OperationID = "listMyDevices"
	OperationListOrganizationInvitations            OperationID = "listOrganizationInvitations"
	OperationListOrganizationMemberships            OperationID = "listOrganizationMemberships"
	OperationListOrganizations                      OperationID = "listOrganizations"
	OperationListProjectEnvironments                OperationID = "listProjectEnvironments"
	OperationListProjects                           OperationID = "listProjects"
	OperationListRoomParticipants                   OperationID = "listRoomParticipants"
	OperationListRoomSignals                        OperationID = "listRoomSignals"
	OperationListRooms                              OperationID = "listRooms"
	OperationListSources                            OperationID = "listSources"
	OperationListStandingDelegations                OperationID = "listStandingDelegations"
	OperationListTasks                              OperationID = "listTasks"
	OperationListUsageEvents                        OperationID = "listUsageEvents"
	OperationListVoiceWidgetUsageEvents             OperationID = "listVoiceWidgetUsageEvents"
	OperationListVoiceWidgets                       OperationID = "listVoiceWidgets"
	OperationListWebhookEndpoints                   OperationID = "listWebhookEndpoints"
	OperationLookupDevicePairingSession             OperationID = "lookupDevicePairingSession"
	OperationMarkMerchantOrderReady                 OperationID = "markMerchantOrderReady"
	OperationOpenPayOrder                           OperationID = "openPayOrder"
	OperationPollDevicePairingSession               OperationID = "pollDevicePairingSession"
	OperationPublishCatalog                         OperationID = "publishCatalog"
	OperationPublishDeviceCapabilities              OperationID = "publishDeviceCapabilities"
	OperationPublishDeviceRPCMethods                OperationID = "publishDeviceRPCMethods"
	OperationPublishVoiceWidget                     OperationID = "publishVoiceWidget"
	OperationQuoteMerchantOrder                     OperationID = "quoteMerchantOrder"
	OperationRegisterAgentCallApplication           OperationID = "registerAgentCallApplication"
	OperationReplaceApplicationRequirements         OperationID = "replaceApplicationRequirements"
	OperationReplaceCatalogDraft                    OperationID = "replaceCatalogDraft"
	OperationReplaceDeviceConfigurationOverrides    OperationID = "replaceDeviceConfigurationOverrides"
	OperationReplaceEnvironmentDeviceConfiguration  OperationID = "replaceEnvironmentDeviceConfiguration"
	OperationReplaceMerchantOrderLines              OperationID = "replaceMerchantOrderLines"
	OperationReplaceOrganizationDeviceConfiguration OperationID = "replaceOrganizationDeviceConfiguration"
	OperationReplaceProjectDeviceConfiguration      OperationID = "replaceProjectDeviceConfiguration"
	OperationRequestMerchantOrderPayment            OperationID = "requestMerchantOrderPayment"
	OperationResumeRealtimeConnection               OperationID = "resumeRealtimeConnection"
	OperationRetainCallContent                      OperationID = "retainCallContent"
	OperationRevokeAgentCallApplication             OperationID = "revokeAgentCallApplication"
	OperationRevokeAppSession                       OperationID = "revokeAppSession"
	OperationRevokeApplication                      OperationID = "revokeApplication"
	OperationRevokeCredential                       OperationID = "revokeCredential"
	OperationRevokeDelegation                       OperationID = "revokeDelegation"
	OperationRevokeDevice                           OperationID = "revokeDevice"
	OperationRevokeIntegrationConnection            OperationID = "revokeIntegrationConnection"
	OperationRevokeOrganizationInvitation           OperationID = "revokeOrganizationInvitation"
	OperationRevokeRTCConnection                    OperationID = "revokeRTCConnection"
	OperationRevokeRoomInvitation                   OperationID = "revokeRoomInvitation"
	OperationRevokeStandingDelegation               OperationID = "revokeStandingDelegation"
	OperationRevokeVoiceWidget                      OperationID = "revokeVoiceWidget"
	OperationRotateCredential                       OperationID = "rotateCredential"
	OperationRotateDeviceCredential                 OperationID = "rotateDeviceCredential"
	OperationRotateInboxCredentials                 OperationID = "rotateInboxCredentials"
	OperationRotateWebhookEndpointSecret            OperationID = "rotateWebhookEndpointSecret"
	OperationSayAgentExecution                      OperationID = "sayAgentExecution"
	OperationSetAgentDefinitionBrainSecret          OperationID = "setAgentDefinitionBrainSecret"
	OperationSetCatalogAvailability                 OperationID = "setCatalogAvailability"
	OperationStartAgentCall                         OperationID = "startAgentCall"
	OperationStartDeviceAgentCall                   OperationID = "startDeviceAgentCall"
	OperationStopAgentExecution                     OperationID = "stopAgentExecution"
	OperationStopAgentSandboxSession                OperationID = "stopAgentSandboxSession"
	OperationSubmitMerchantOrder                    OperationID = "submitMerchantOrder"
	OperationUpdateAgentDefinition                  OperationID = "updateAgentDefinition"
	OperationUpdateApplication                      OperationID = "updateApplication"
	OperationUpdateCurrentUser                      OperationID = "updateCurrentUser"
	OperationUpdateDevice                           OperationID = "updateDevice"
	OperationUpdateOrganization                     OperationID = "updateOrganization"
	OperationUpdateProject                          OperationID = "updateProject"
	OperationUpdateVoiceWidget                      OperationID = "updateVoiceWidget"
	OperationUpdateWebhookEndpoint                  OperationID = "updateWebhookEndpoint"
	OperationUpgradeOrganizationToEnterprise        OperationID = "upgradeOrganizationToEnterprise"
	OperationWithdrawAgentCallVisitorContentConsent OperationID = "withdrawAgentCallVisitorContentConsent"
	OperationWithdrawCallContent                    OperationID = "withdrawCallContent"
	OperationWithdrawVisitorContentConsent          OperationID = "withdrawVisitorContentConsent"
)

// OperationSpec describes the canonical wire metadata for a OneSay OpenAPI operation.
type OperationSpec struct {
	ID                   OperationID
	Method               HTTPMethod
	Path                 string
	Auth                 AuthMode
	Idempotency          IdempotencyMode
	MinimumProtocol      int
	AdmitsRegistryDigest bool
	IsDevicePrincipal    bool
	HasRequestBody       bool
	PathParams           []string
	QueryParams          []string
	Summary              string
}

var operations = map[OperationID]OperationSpec{
	OperationAcceptMerchantOrder: {
		ID:                   OperationAcceptMerchantOrder,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/merchant-orders/{merchant_order_id}/accept",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"merchant_order_id"},
		QueryParams:          nil,
		Summary:              "Accept a Merchant Order",
	},
	OperationAcceptOrganizationInvitation: {
		ID:                   OperationAcceptOrganizationInvitation,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/organization-invitations/accept",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Accept a member invitation as the signed-in user",
	},
	OperationApproveAgentSandboxAction: {
		ID:                   OperationApproveAgentSandboxAction,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/rooms/{room_id}/agent-sandbox-sessions/{agent_sandbox_session_id}/actions",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      2,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"room_id", "agent_sandbox_session_id"},
		QueryParams:          nil,
		Summary:              "Approve Agent sandbox action",
	},
	OperationArchiveAgentDefinition: {
		ID:                   OperationArchiveAgentDefinition,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/agent-definitions/{agent_definition_id}/archive",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"agent_definition_id"},
		QueryParams:          nil,
		Summary:              "Archive an Agent Definition",
	},
	OperationArchiveProject: {
		ID:                   OperationArchiveProject,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/projects/{project_id}/archive",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"project_id"},
		QueryParams:          nil,
		Summary:              "Draft archiveProject",
	},
	OperationAuthorizeIntegrationConnection: {
		ID:                   OperationAuthorizeIntegrationConnection,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/integration-connections/{integration_connection_id}/authorize",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"integration_connection_id"},
		QueryParams:          nil,
		Summary:              "Complete a pending integration connection with the provider's authorization code",
	},
	OperationCancelMerchantOrder: {
		ID:                   OperationCancelMerchantOrder,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/merchant-orders/{merchant_order_id}/cancel",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"merchant_order_id"},
		QueryParams:          nil,
		Summary:              "Cancel a Merchant Order",
	},
	OperationCancelTask: {
		ID:                   OperationCancelTask,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/tasks/{task_id}/cancel",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"task_id"},
		QueryParams:          nil,
		Summary:              "Cancel one non-terminal Task",
	},
	OperationClaimDevicePairingSession: {
		ID:                   OperationClaimDevicePairingSession,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/device-pairings/claim",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      7,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Claim a pending device pairing session",
	},
	OperationClearAgentDefinitionBrainSecret: {
		ID:                   OperationClearAgentDefinitionBrainSecret,
		Method:               HTTPMethodDELETE,
		Path:                 "/v1/agent-definitions/{agent_definition_id}/brain-secret",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"agent_definition_id"},
		QueryParams:          nil,
		Summary:              "Clear Agent Definition brain secret",
	},
	OperationCloseAppSession: {
		ID:                   OperationCloseAppSession,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/app-sessions/{app_session_id}/close",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"app_session_id"},
		QueryParams:          nil,
		Summary:              "closeAppSession",
	},
	OperationCloseRoom: {
		ID:                   OperationCloseRoom,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/rooms/{room_id}/close",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"room_id"},
		QueryParams:          nil,
		Summary:              "Close a Room and terminalize its realtime children",
	},
	OperationCompleteMerchantOrder: {
		ID:                   OperationCompleteMerchantOrder,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/merchant-orders/{merchant_order_id}/complete",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"merchant_order_id"},
		QueryParams:          nil,
		Summary:              "Complete a Merchant Order",
	},
	OperationCreateAgentDefinition: {
		ID:                   OperationCreateAgentDefinition,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/agent-definitions",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Create an Agent Definition",
	},
	OperationCreateAgentExecution: {
		ID:                   OperationCreateAgentExecution,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/rooms/{room_id}/agent-executions",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"room_id"},
		QueryParams:          nil,
		Summary:              "Create explicit Agent execution",
	},
	OperationCreateAgentSandboxSession: {
		ID:                   OperationCreateAgentSandboxSession,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/rooms/{room_id}/agent-sandbox-sessions",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      2,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"room_id"},
		QueryParams:          nil,
		Summary:              "Start Agent sandbox session",
	},
	OperationCreateAppSession: {
		ID:                   OperationCreateAppSession,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/app-sessions",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "createAppSession",
	},
	OperationCreateApplication: {
		ID:                   OperationCreateApplication,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/applications",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Create a Project-owned Application",
	},
	OperationCreateCallSummary: {
		ID:                   OperationCreateCallSummary,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/rooms/{room_id}/agent-executions/{agent_execution_id}/summary",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      2,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"room_id", "agent_execution_id"},
		QueryParams:          nil,
		Summary:              "Create call summary",
	},
	OperationCreateCatalog: {
		ID:                   OperationCreateCatalog,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/catalogs",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Create a Catalog",
	},
	OperationCreateConsentRequest: {
		ID:                   OperationCreateConsentRequest,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/consent-requests",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "createConsentRequest",
	},
	OperationCreateContextSnapshot: {
		ID:                   OperationCreateContextSnapshot,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/context-snapshots",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Create bounded immutable private context in one Project Environment",
	},
	OperationCreateCredential: {
		ID:                   OperationCreateCredential,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/credentials",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Create a Service Principal credential",
	},
	OperationCreateDelegation: {
		ID:                   OperationCreateDelegation,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/delegations",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "createDelegation",
	},
	OperationCreateDevice: {
		ID:                   OperationCreateDevice,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/devices",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Draft createDevice",
	},
	OperationCreateDevicePairingSession: {
		ID:                   OperationCreateDevicePairingSession,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/device-pairings",
		Auth:                 AuthModeAnonymous,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      7,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Start a device pairing session",
	},
	OperationCreateDeviceProvisioningSession: {
		ID:                   OperationCreateDeviceProvisioningSession,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/devices/{device_id}/provisioning-sessions",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"device_id"},
		QueryParams:          nil,
		Summary:              "Draft createDeviceProvisioningSession",
	},
	OperationCreateIntegrationConnection: {
		ID:                   OperationCreateIntegrationConnection,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/integration-connections",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Start an integration connection to a provider",
	},
	OperationCreateMerchantOrder: {
		ID:                   OperationCreateMerchantOrder,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/merchant-orders",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Create a Merchant Order",
	},
	OperationCreateOrganization: {
		ID:                   OperationCreateOrganization,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/organizations",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Draft createOrganization",
	},
	OperationCreateOrganizationInvitation: {
		ID:                   OperationCreateOrganizationInvitation,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/organizations/{organization_id}/invitations",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"organization_id"},
		QueryParams:          nil,
		Summary:              "Invite a member to an enterprise Organization",
	},
	OperationCreateOrganizationMembership: {
		ID:                   OperationCreateOrganizationMembership,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/organizations/{organization_id}/memberships",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"organization_id"},
		QueryParams:          nil,
		Summary:              "Draft createOrganizationMembership",
	},
	OperationCreateProject: {
		ID:                   OperationCreateProject,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/projects",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Draft createProject",
	},
	OperationCreateRTCConnection: {
		ID:                   OperationCreateRTCConnection,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/rtc/connections",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "create RTC connection",
	},
	OperationCreateRealtimeConnection: {
		ID:                   OperationCreateRealtimeConnection,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/realtime/connections",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Create a short-lived single-use Realtime connection ticket",
	},
	OperationCreateRoom: {
		ID:                   OperationCreateRoom,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/rooms",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Create a Room",
	},
	OperationCreateRoomInvitation: {
		ID:                   OperationCreateRoomInvitation,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/rooms/{room_id}/invitations",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"room_id"},
		QueryParams:          nil,
		Summary:              "Invite guests to a Room by a revocable join link",
	},
	OperationCreateRoomInvitationConnection: {
		ID:                   OperationCreateRoomInvitationConnection,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/room-invitations/connections",
		Auth:                 AuthModeAnonymous,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Join a Room as a guest by an invitation",
	},
	OperationCreateSource: {
		ID:                   OperationCreateSource,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/sources",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Register a semantic signal origin in one Project Environment",
	},
	OperationCreateStandingDelegation: {
		ID:                   OperationCreateStandingDelegation,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/devices/{device_id}/standing-delegations",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"device_id"},
		QueryParams:          nil,
		Summary:              "createStandingDelegation",
	},
	OperationCreateTask: {
		ID:                   OperationCreateTask,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/tasks",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Create a bounded dictation Task from typed inputs",
	},
	OperationCreateVoiceWidget: {
		ID:                   OperationCreateVoiceWidget,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/voice-widgets",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Create a Voice Widget",
	},
	OperationCreateVoiceWidgetCall: {
		ID:                   OperationCreateVoiceWidgetCall,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/voice-widgets/{voice_widget_id}/calls",
		Auth:                 AuthModeAnonymous,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"voice_widget_id"},
		QueryParams:          nil,
		Summary:              "Start a call from a Voice Widget",
	},
	OperationCreateWebhookEndpoint: {
		ID:                   OperationCreateWebhookEndpoint,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/webhook-endpoints",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Create a webhook endpoint",
	},
	OperationDecideConsentRequest: {
		ID:                   OperationDecideConsentRequest,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/consent-requests/{consent_request_id}/decision",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"consent_request_id"},
		QueryParams:          nil,
		Summary:              "decideConsentRequest",
	},
	OperationDeleteWebhookEndpoint: {
		ID:                   OperationDeleteWebhookEndpoint,
		Method:               HTTPMethodDELETE,
		Path:                 "/v1/webhook-endpoints/{webhook_endpoint_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"webhook_endpoint_id"},
		QueryParams:          nil,
		Summary:              "Delete a webhook endpoint",
	},
	OperationDisableInbox: {
		ID:                   OperationDisableInbox,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/inbox/disable",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      2,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Disable Inbox",
	},
	OperationDisableWebhookEndpoint: {
		ID:                   OperationDisableWebhookEndpoint,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/webhook-endpoints/{webhook_endpoint_id}/disable",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"webhook_endpoint_id"},
		QueryParams:          nil,
		Summary:              "Disable a webhook endpoint",
	},
	OperationEnableInbox: {
		ID:                   OperationEnableInbox,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/inbox/enable",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      2,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Enable Inbox",
	},
	OperationEnableWebhookEndpoint: {
		ID:                   OperationEnableWebhookEndpoint,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/webhook-endpoints/{webhook_endpoint_id}/enable",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"webhook_endpoint_id"},
		QueryParams:          nil,
		Summary:              "Enable a webhook endpoint",
	},
	OperationEndRTCPublication: {
		ID:                   OperationEndRTCPublication,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/rooms/{room_id}/rtc/publications/{publication_id}/end",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"room_id", "publication_id"},
		QueryParams:          nil,
		Summary:              "request RTC publication end",
	},
	OperationEvaluateApplicationCompatibility: {
		ID:                   OperationEvaluateApplicationCompatibility,
		Method:               HTTPMethodGET,
		Path:                 "/v1/applications/{application_id}/compatibility",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"application_id"},
		QueryParams:          []string{"device_id", "environment_id", "expected_requirement_revision"},
		Summary:              "evaluateApplicationCompatibility",
	},
	OperationExchangeDeviceAccessToken: {
		ID:                   OperationExchangeDeviceAccessToken,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/device-access-tokens",
		Auth:                 AuthModeDeviceSecret,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    true,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Exchange a Device secret for a short-lived Control API access token",
	},
	OperationExchangeDeviceProvisioningCode: {
		ID:                   OperationExchangeDeviceProvisioningCode,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/device-provisioning/exchange",
		Auth:                 AuthModeProvisioningCode,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    true,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Draft exchangeDeviceProvisioningCode",
	},
	OperationGetAction: {
		ID:                   OperationGetAction,
		Method:               HTTPMethodGET,
		Path:                 "/v1/actions/{action_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"action_id"},
		QueryParams:          nil,
		Summary:              "Get a canonical action available to the principal",
	},
	OperationGetAgentDefinition: {
		ID:                   OperationGetAgentDefinition,
		Method:               HTTPMethodGET,
		Path:                 "/v1/agent-definitions/{agent_definition_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"agent_definition_id"},
		QueryParams:          nil,
		Summary:              "Get an Agent Definition",
	},
	OperationGetAgentExecution: {
		ID:                   OperationGetAgentExecution,
		Method:               HTTPMethodGET,
		Path:                 "/v1/rooms/{room_id}/agent-executions/{agent_execution_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"room_id", "agent_execution_id"},
		QueryParams:          nil,
		Summary:              "Read Agent execution",
	},
	OperationGetAgentSandboxSession: {
		ID:                   OperationGetAgentSandboxSession,
		Method:               HTTPMethodGET,
		Path:                 "/v1/rooms/{room_id}/agent-sandbox-sessions/{agent_sandbox_session_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"room_id", "agent_sandbox_session_id"},
		QueryParams:          nil,
		Summary:              "Read Agent sandbox session",
	},
	OperationGetAppSession: {
		ID:                   OperationGetAppSession,
		Method:               HTTPMethodGET,
		Path:                 "/v1/app-sessions/{app_session_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"app_session_id"},
		QueryParams:          nil,
		Summary:              "getAppSession",
	},
	OperationGetAppSessionCapabilities: {
		ID:                   OperationGetAppSessionCapabilities,
		Method:               HTTPMethodGET,
		Path:                 "/v1/app-sessions/{app_session_id}/capabilities",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"app_session_id"},
		QueryParams:          nil,
		Summary:              "getAppSessionCapabilities",
	},
	OperationGetApplication: {
		ID:                   OperationGetApplication,
		Method:               HTTPMethodGET,
		Path:                 "/v1/applications/{application_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"application_id"},
		QueryParams:          nil,
		Summary:              "Get an Application",
	},
	OperationGetApplicationRequirements: {
		ID:                   OperationGetApplicationRequirements,
		Method:               HTTPMethodGET,
		Path:                 "/v1/applications/{application_id}/requirements",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"application_id"},
		QueryParams:          nil,
		Summary:              "getApplicationRequirements",
	},
	OperationGetArtifact: {
		ID:                   OperationGetArtifact,
		Method:               HTTPMethodGET,
		Path:                 "/v1/artifacts/{artifact_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      2,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"artifact_id"},
		QueryParams:          nil,
		Summary:              "Read call artifact",
	},
	OperationGetBillingBalance: {
		ID:                   OperationGetBillingBalance,
		Method:               HTTPMethodGET,
		Path:                 "/v1/organizations/{organization_id}/billing/balance",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"organization_id"},
		QueryParams:          nil,
		Summary:              "Get the Organization's billing balance",
	},
	OperationGetBillingOrder: {
		ID:                   OperationGetBillingOrder,
		Method:               HTTPMethodGET,
		Path:                 "/v1/organizations/{organization_id}/billing/orders/{order_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"organization_id", "order_id"},
		QueryParams:          nil,
		Summary:              "Get one of the Organization's billing orders",
	},
	OperationGetCapability: {
		ID:                   OperationGetCapability,
		Method:               HTTPMethodGET,
		Path:                 "/v1/capabilities/{capability_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"capability_id"},
		QueryParams:          nil,
		Summary:              "Get a canonical capability",
	},
	OperationGetCatalog: {
		ID:                   OperationGetCatalog,
		Method:               HTTPMethodGET,
		Path:                 "/v1/catalogs/{catalog_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"catalog_id"},
		QueryParams:          nil,
		Summary:              "Get a Catalog",
	},
	OperationGetConsentRequest: {
		ID:                   OperationGetConsentRequest,
		Method:               HTTPMethodGET,
		Path:                 "/v1/consent-requests/{consent_request_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"consent_request_id"},
		QueryParams:          nil,
		Summary:              "getConsentRequest",
	},
	OperationGetContextSnapshot: {
		ID:                   OperationGetContextSnapshot,
		Method:               HTTPMethodGET,
		Path:                 "/v1/context-snapshots/{context_snapshot_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"context_snapshot_id"},
		QueryParams:          nil,
		Summary:              "Read independently authorized immutable context",
	},
	OperationGetCredential: {
		ID:                   OperationGetCredential,
		Method:               HTTPMethodGET,
		Path:                 "/v1/credentials/{credential_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"credential_id"},
		QueryParams:          nil,
		Summary:              "Get Service Principal credential metadata",
	},
	OperationGetCurrentCredential: {
		ID:                   OperationGetCurrentCredential,
		Method:               HTTPMethodGET,
		Path:                 "/v1/me/credential",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Get the presenting API key's own credential",
	},
	OperationGetCurrentUser: {
		ID:                   OperationGetCurrentUser,
		Method:               HTTPMethodGET,
		Path:                 "/v1/me",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Get the signed-in user",
	},
	OperationGetDelegation: {
		ID:                   OperationGetDelegation,
		Method:               HTTPMethodGET,
		Path:                 "/v1/delegations/{delegation_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"delegation_id"},
		QueryParams:          nil,
		Summary:              "getDelegation",
	},
	OperationGetDeveloperLogTimeline: {
		ID:                   OperationGetDeveloperLogTimeline,
		Method:               HTTPMethodGET,
		Path:                 "/v1/logs/{request_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"request_id"},
		QueryParams:          nil,
		Summary:              "Get the safe Developer Log timeline for one request",
	},
	OperationGetDevice: {
		ID:                   OperationGetDevice,
		Method:               HTTPMethodGET,
		Path:                 "/v1/devices/{device_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"device_id"},
		QueryParams:          nil,
		Summary:              "Draft getDevice",
	},
	OperationGetDeviceAgentCall: {
		ID:                   OperationGetDeviceAgentCall,
		Method:               HTTPMethodGET,
		Path:                 "/v1/devices/{device_id}/agent-calls",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    true,
		HasRequestBody:       false,
		PathParams:           []string{"device_id"},
		QueryParams:          nil,
		Summary:              "Read a Device's Agent call",
	},
	OperationGetDeviceConfigurationOptions: {
		ID:                   OperationGetDeviceConfigurationOptions,
		Method:               HTTPMethodGET,
		Path:                 "/v1/device-configuration/options",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"environment_id", "project_id"},
		Summary:              "Get the Device Configuration Options",
	},
	OperationGetDeviceConfigurationOverrides: {
		ID:                   OperationGetDeviceConfigurationOverrides,
		Method:               HTTPMethodGET,
		Path:                 "/v1/devices/{device_id}/device-configuration",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"device_id"},
		QueryParams:          nil,
		Summary:              "Get a Device's Configuration Overrides",
	},
	OperationGetDeviceFlashConfiguration: {
		ID:                   OperationGetDeviceFlashConfiguration,
		Method:               HTTPMethodGET,
		Path:                 "/v1/devices/{device_id}/flash-configuration",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"device_id"},
		QueryParams:          []string{"board", "nvs_layout"},
		Summary:              "Get a Device's Flash Configuration",
	},
	OperationGetEffectiveDeviceConfiguration: {
		ID:                   OperationGetEffectiveDeviceConfiguration,
		Method:               HTTPMethodGET,
		Path:                 "/v1/devices/{device_id}/device-configuration/effective",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"device_id"},
		QueryParams:          nil,
		Summary:              "Get the Effective Device Configuration",
	},
	OperationGetEnvironmentDeviceConfiguration: {
		ID:                   OperationGetEnvironmentDeviceConfiguration,
		Method:               HTTPMethodGET,
		Path:                 "/v1/device-configuration",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"environment_id", "project_id"},
		Summary:              "Get an Environment's Device Configuration",
	},
	OperationGetIntegrationConnection: {
		ID:                   OperationGetIntegrationConnection,
		Method:               HTTPMethodGET,
		Path:                 "/v1/integration-connections/{integration_connection_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"integration_connection_id"},
		QueryParams:          nil,
		Summary:              "Get an integration connection",
	},
	OperationGetMerchantOrder: {
		ID:                   OperationGetMerchantOrder,
		Method:               HTTPMethodGET,
		Path:                 "/v1/merchant-orders/{merchant_order_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"merchant_order_id"},
		QueryParams:          nil,
		Summary:              "Get a Merchant Order",
	},
	OperationGetOrganization: {
		ID:                   OperationGetOrganization,
		Method:               HTTPMethodGET,
		Path:                 "/v1/organizations/{organization_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"organization_id"},
		QueryParams:          nil,
		Summary:              "Draft getOrganization",
	},
	OperationGetOrganizationDeviceConfiguration: {
		ID:                   OperationGetOrganizationDeviceConfiguration,
		Method:               HTTPMethodGET,
		Path:                 "/v1/organizations/{organization_id}/device-configuration",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"organization_id"},
		QueryParams:          nil,
		Summary:              "Get an Organization's Device Configuration",
	},
	OperationGetOwnDeviceConfiguration: {
		ID:                   OperationGetOwnDeviceConfiguration,
		Method:               HTTPMethodGET,
		Path:                 "/v1/devices/{device_id}/device-configuration/self",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    true,
		HasRequestBody:       false,
		PathParams:           []string{"device_id"},
		QueryParams:          nil,
		Summary:              "Get a Device's Own Effective Configuration",
	},
	OperationGetPayOrder: {
		ID:                   OperationGetPayOrder,
		Method:               HTTPMethodGET,
		Path:                 "/v1/pay-orders/{pay_order_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"pay_order_id"},
		QueryParams:          nil,
		Summary:              "Get a Pay Order",
	},
	OperationGetProject: {
		ID:                   OperationGetProject,
		Method:               HTTPMethodGET,
		Path:                 "/v1/projects/{project_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"project_id"},
		QueryParams:          nil,
		Summary:              "Draft getProject",
	},
	OperationGetProjectDeviceConfiguration: {
		ID:                   OperationGetProjectDeviceConfiguration,
		Method:               HTTPMethodGET,
		Path:                 "/v1/projects/{project_id}/device-configuration",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"project_id"},
		QueryParams:          nil,
		Summary:              "Get a Project's Device Configuration",
	},
	OperationGetPublishedCatalog: {
		ID:                   OperationGetPublishedCatalog,
		Method:               HTTPMethodGET,
		Path:                 "/v1/catalogs/{catalog_id}/published",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"catalog_id"},
		QueryParams:          []string{"version"},
		Summary:              "Get a Published Catalog",
	},
	OperationGetRTCConnection: {
		ID:                   OperationGetRTCConnection,
		Method:               HTTPMethodGET,
		Path:                 "/v1/rtc/connections/{connection_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"connection_id"},
		QueryParams:          nil,
		Summary:              "read RTC connection",
	},
	OperationGetRTCConnectionPresence: {
		ID:                   OperationGetRTCConnectionPresence,
		Method:               HTTPMethodGET,
		Path:                 "/v1/rtc/connections/{connection_id}/presence",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"connection_id"},
		QueryParams:          nil,
		Summary:              "read RTC connection presence",
	},
	OperationGetRTCMediaKeys: {
		ID:                   OperationGetRTCMediaKeys,
		Method:               HTTPMethodGET,
		Path:                 "/v1/rtc/connections/{connection_id}/media-keys",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"connection_id"},
		QueryParams:          nil,
		Summary:              "read RTC media keys",
	},
	OperationGetRealtimeCapabilities: {
		ID:                   OperationGetRealtimeCapabilities,
		Method:               HTTPMethodGET,
		Path:                 "/v1/realtime/capabilities",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Read the canonical Realtime transport capabilities",
	},
	OperationGetRoom: {
		ID:                   OperationGetRoom,
		Method:               HTTPMethodGET,
		Path:                 "/v1/rooms/{room_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"room_id"},
		QueryParams:          nil,
		Summary:              "Get a Room",
	},
	OperationGetSource: {
		ID:                   OperationGetSource,
		Method:               HTTPMethodGET,
		Path:                 "/v1/sources/{source_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"source_id"},
		QueryParams:          nil,
		Summary:              "Get an authorized Source",
	},
	OperationGetTask: {
		ID:                   OperationGetTask,
		Method:               HTTPMethodGET,
		Path:                 "/v1/tasks/{task_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"task_id"},
		QueryParams:          nil,
		Summary:              "Get one Task",
	},
	OperationGetUsageSummary: {
		ID:                   OperationGetUsageSummary,
		Method:               HTTPMethodGET,
		Path:                 "/v1/usage/summary",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"environment_id", "project_id"},
		Summary:              "Get the canonical Usage summary for one Project Environment",
	},
	OperationGetVoiceWidget: {
		ID:                   OperationGetVoiceWidget,
		Method:               HTTPMethodGET,
		Path:                 "/v1/voice-widgets/{voice_widget_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"voice_widget_id"},
		QueryParams:          nil,
		Summary:              "Get a Voice Widget",
	},
	OperationGetVoiceWidgetPublicConfig: {
		ID:                   OperationGetVoiceWidgetPublicConfig,
		Method:               HTTPMethodGET,
		Path:                 "/v1/voice-widgets/{voice_widget_id}/public-config",
		Auth:                 AuthModeAnonymous,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"voice_widget_id"},
		QueryParams:          nil,
		Summary:              "Get a Voice Widget's public settings",
	},
	OperationGetWebhookEndpoint: {
		ID:                   OperationGetWebhookEndpoint,
		Method:               HTTPMethodGET,
		Path:                 "/v1/webhook-endpoints/{webhook_endpoint_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"webhook_endpoint_id"},
		QueryParams:          nil,
		Summary:              "Get a webhook endpoint",
	},
	OperationGrantAgentCallVisitorContentConsent: {
		ID:                   OperationGrantAgentCallVisitorContentConsent,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/agent-calls/{agent_call_link_id}/visitor-consent/grant",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"agent_call_link_id"},
		QueryParams:          nil,
		Summary:              "Relay visitor content delivery consent grant for an Agent call",
	},
	OperationGrantVisitorContentConsent: {
		ID:                   OperationGrantVisitorContentConsent,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/agent-calls/visitor-consent/grant",
		Auth:                 AuthModeAnonymous,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Record visitor content delivery consent with seat secrets",
	},
	OperationJoinAgentCall: {
		ID:                   OperationJoinAgentCall,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/agent-calls/join",
		Auth:                 AuthModeAnonymous,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Join an Agent call by its link",
	},
	OperationListActions: {
		ID:                   OperationListActions,
		Method:               HTTPMethodGET,
		Path:                 "/v1/actions",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"cursor", "limit"},
		Summary:              "List canonical actions available to the principal",
	},
	OperationListAgentDefinitionVersions: {
		ID:                   OperationListAgentDefinitionVersions,
		Method:               HTTPMethodGET,
		Path:                 "/v1/agent-definitions/{agent_definition_id}/versions",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"agent_definition_id"},
		QueryParams:          []string{"cursor", "limit"},
		Summary:              "List Agent Definition versions",
	},
	OperationListAgentDefinitions: {
		ID:                   OperationListAgentDefinitions,
		Method:               HTTPMethodGET,
		Path:                 "/v1/agent-definitions",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"cursor", "environment_id", "limit", "project_id"},
		Summary:              "List Agent Definitions",
	},
	OperationListApplications: {
		ID:                   OperationListApplications,
		Method:               HTTPMethodGET,
		Path:                 "/v1/applications",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"cursor", "limit", "project_id"},
		Summary:              "List Applications in one Project",
	},
	OperationListArtifacts: {
		ID:                   OperationListArtifacts,
		Method:               HTTPMethodGET,
		Path:                 "/v1/artifacts",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      2,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"agent_execution_id", "cursor", "environment_id", "kind", "limit", "room_id"},
		Summary:              "List call artifacts",
	},
	OperationListBillingDocuments: {
		ID:                   OperationListBillingDocuments,
		Method:               HTTPMethodGET,
		Path:                 "/v1/organizations/{organization_id}/billing/documents",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"organization_id"},
		QueryParams:          []string{"cursor", "limit"},
		Summary:              "List the Organization's billing documents, newest first",
	},
	OperationListBillingOrders: {
		ID:                   OperationListBillingOrders,
		Method:               HTTPMethodGET,
		Path:                 "/v1/organizations/{organization_id}/billing/orders",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"organization_id"},
		QueryParams:          []string{"cursor", "limit"},
		Summary:              "List the Organization's billing orders, newest first",
	},
	OperationListBillingProducts: {
		ID:                   OperationListBillingProducts,
		Method:               HTTPMethodGET,
		Path:                 "/v1/organizations/{organization_id}/billing/products",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"organization_id"},
		QueryParams:          nil,
		Summary:              "List the top-up products of the serving region",
	},
	OperationListCapabilities: {
		ID:                   OperationListCapabilities,
		Method:               HTTPMethodGET,
		Path:                 "/v1/capabilities",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"cursor", "limit"},
		Summary:              "List canonical capabilities",
	},
	OperationListCatalogs: {
		ID:                   OperationListCatalogs,
		Method:               HTTPMethodGET,
		Path:                 "/v1/catalogs",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"cursor", "environment_id", "limit", "project_id"},
		Summary:              "List Catalogs",
	},
	OperationListCredentials: {
		ID:                   OperationListCredentials,
		Method:               HTTPMethodGET,
		Path:                 "/v1/credentials",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"cursor", "environment_id", "limit", "project_id"},
		Summary:              "List Service Principal credentials",
	},
	OperationListDelegations: {
		ID:                   OperationListDelegations,
		Method:               HTTPMethodGET,
		Path:                 "/v1/delegations",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"cursor", "environment_id", "limit", "project_id"},
		Summary:              "listDelegations",
	},
	OperationListDeveloperLogs: {
		ID:                   OperationListDeveloperLogs,
		Method:               HTTPMethodGET,
		Path:                 "/v1/logs",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"cursor", "environment_id", "limit", "project_id"},
		Summary:              "List safe Developer Logs in one Project Environment",
	},
	OperationListDevices: {
		ID:                   OperationListDevices,
		Method:               HTTPMethodGET,
		Path:                 "/v1/devices",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"cursor", "environment_id", "limit", "project_id"},
		Summary:              "Draft listDevices",
	},
	OperationListInboxBindings: {
		ID:                   OperationListInboxBindings,
		Method:               HTTPMethodGET,
		Path:                 "/v1/inbox",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"environment_id", "project_id"},
		Summary:              "List Inbox Bindings",
	},
	OperationListIntegrationConnections: {
		ID:                   OperationListIntegrationConnections,
		Method:               HTTPMethodGET,
		Path:                 "/v1/integration-connections",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"agent_definition_id", "application_id", "cursor", "environment_id", "limit", "project_id", "scope_kind"},
		Summary:              "List the caller's integration connections",
	},
	OperationListMerchantOrders: {
		ID:                   OperationListMerchantOrders,
		Method:               HTTPMethodGET,
		Path:                 "/v1/merchant-orders",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"cursor", "environment_id", "limit", "project_id", "state"},
		Summary:              "List Merchant Orders",
	},
	OperationListMyDevices: {
		ID:                   OperationListMyDevices,
		Method:               HTTPMethodGET,
		Path:                 "/v1/me/devices",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      7,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"include_revoked"},
		Summary:              "List canonical devices across the signed-in user's workspaces",
	},
	OperationListOrganizationInvitations: {
		ID:                   OperationListOrganizationInvitations,
		Method:               HTTPMethodGET,
		Path:                 "/v1/organizations/{organization_id}/invitations",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"organization_id"},
		QueryParams:          []string{"cursor", "limit"},
		Summary:              "List an Organization's member invitations",
	},
	OperationListOrganizationMemberships: {
		ID:                   OperationListOrganizationMemberships,
		Method:               HTTPMethodGET,
		Path:                 "/v1/organizations/{organization_id}/memberships",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"organization_id"},
		QueryParams:          []string{"cursor", "limit"},
		Summary:              "Draft listOrganizationMemberships",
	},
	OperationListOrganizations: {
		ID:                   OperationListOrganizations,
		Method:               HTTPMethodGET,
		Path:                 "/v1/organizations",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"cursor", "limit"},
		Summary:              "Draft listOrganizations",
	},
	OperationListProjectEnvironments: {
		ID:                   OperationListProjectEnvironments,
		Method:               HTTPMethodGET,
		Path:                 "/v1/projects/{project_id}/environments",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"project_id"},
		QueryParams:          []string{"cursor", "limit"},
		Summary:              "List the Environments of one Project",
	},
	OperationListProjects: {
		ID:                   OperationListProjects,
		Method:               HTTPMethodGET,
		Path:                 "/v1/projects",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"cursor", "limit"},
		Summary:              "List the Projects the caller can access",
	},
	OperationListRoomParticipants: {
		ID:                   OperationListRoomParticipants,
		Method:               HTTPMethodGET,
		Path:                 "/v1/rooms/{room_id}/participants",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"room_id"},
		QueryParams:          []string{"cursor", "limit"},
		Summary:              "List canonical Participants in a Room",
	},
	OperationListRoomSignals: {
		ID:                   OperationListRoomSignals,
		Method:               HTTPMethodGET,
		Path:                 "/v1/rooms/{room_id}/signals",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"room_id"},
		QueryParams:          []string{"cursor", "limit"},
		Summary:              "List canonical SignalStreams in a Room",
	},
	OperationListRooms: {
		ID:                   OperationListRooms,
		Method:               HTTPMethodGET,
		Path:                 "/v1/rooms",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"cursor", "environment_id", "limit", "project_id"},
		Summary:              "List Rooms in one Project Environment",
	},
	OperationListSources: {
		ID:                   OperationListSources,
		Method:               HTTPMethodGET,
		Path:                 "/v1/sources",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"cursor", "environment_id", "limit", "project_id"},
		Summary:              "List authorized Sources in one Project Environment",
	},
	OperationListStandingDelegations: {
		ID:                   OperationListStandingDelegations,
		Method:               HTTPMethodGET,
		Path:                 "/v1/devices/{device_id}/standing-delegations",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"device_id"},
		QueryParams:          nil,
		Summary:              "listStandingDelegations",
	},
	OperationListTasks: {
		ID:                   OperationListTasks,
		Method:               HTTPMethodGET,
		Path:                 "/v1/tasks",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"cursor", "environment_id", "limit", "project_id"},
		Summary:              "List Tasks in one Project Environment",
	},
	OperationListUsageEvents: {
		ID:                   OperationListUsageEvents,
		Method:               HTTPMethodGET,
		Path:                 "/v1/usage/events",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"cursor", "environment_id", "limit", "project_id"},
		Summary:              "List immutable UsageEvents in one Project Environment",
	},
	OperationListVoiceWidgetUsageEvents: {
		ID:                   OperationListVoiceWidgetUsageEvents,
		Method:               HTTPMethodGET,
		Path:                 "/v1/voice-widgets/{voice_widget_id}/usage-events",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      4,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"voice_widget_id"},
		QueryParams:          []string{"cursor", "limit"},
		Summary:              "List one Voice Widget's UsageEvents",
	},
	OperationListVoiceWidgets: {
		ID:                   OperationListVoiceWidgets,
		Method:               HTTPMethodGET,
		Path:                 "/v1/voice-widgets",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"cursor", "environment_id", "limit", "project_id"},
		Summary:              "List Voice Widgets",
	},
	OperationListWebhookEndpoints: {
		ID:                   OperationListWebhookEndpoints,
		Method:               HTTPMethodGET,
		Path:                 "/v1/webhook-endpoints",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"cursor", "environment_id", "limit", "project_id"},
		Summary:              "List webhook endpoints",
	},
	OperationLookupDevicePairingSession: {
		ID:                   OperationLookupDevicePairingSession,
		Method:               HTTPMethodGET,
		Path:                 "/v1/device-pairings/lookup",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      7,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           nil,
		QueryParams:          []string{"user_code"},
		Summary:              "Look up a pending device pairing session by short user code",
	},
	OperationMarkMerchantOrderReady: {
		ID:                   OperationMarkMerchantOrderReady,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/merchant-orders/{merchant_order_id}/ready",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"merchant_order_id"},
		QueryParams:          nil,
		Summary:              "Mark a Merchant Order Ready",
	},
	OperationOpenPayOrder: {
		ID:                   OperationOpenPayOrder,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/pay-orders",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Open a Pay Order",
	},
	OperationPollDevicePairingSession: {
		ID:                   OperationPollDevicePairingSession,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/device-pairings/poll",
		Auth:                 AuthModeAnonymous,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      7,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Poll a device pairing session for one-shot credentials",
	},
	OperationPublishCatalog: {
		ID:                   OperationPublishCatalog,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/catalogs/{catalog_id}/publish",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"catalog_id"},
		QueryParams:          nil,
		Summary:              "Publish a Catalog",
	},
	OperationPublishDeviceCapabilities: {
		ID:                   OperationPublishDeviceCapabilities,
		Method:               HTTPMethodPUT,
		Path:                 "/v1/devices/{device_id}/capabilities",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    true,
		HasRequestBody:       true,
		PathParams:           []string{"device_id"},
		QueryParams:          nil,
		Summary:              "Replace the authenticated Device's semantic capability report",
	},
	OperationPublishDeviceRPCMethods: {
		ID:                   OperationPublishDeviceRPCMethods,
		Method:               HTTPMethodPUT,
		Path:                 "/v1/devices/{device_id}/rpc-methods",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    true,
		HasRequestBody:       true,
		PathParams:           []string{"device_id"},
		QueryParams:          nil,
		Summary:              "Replace the authenticated Device's declared RPC methods",
	},
	OperationPublishVoiceWidget: {
		ID:                   OperationPublishVoiceWidget,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/voice-widget-publications",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Publish a Voice Widget",
	},
	OperationQuoteMerchantOrder: {
		ID:                   OperationQuoteMerchantOrder,
		Method:               HTTPMethodGET,
		Path:                 "/v1/merchant-orders/{merchant_order_id}/quote",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyNone,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"merchant_order_id"},
		QueryParams:          nil,
		Summary:              "Quote a Merchant Order",
	},
	OperationRegisterAgentCallApplication: {
		ID:                   OperationRegisterAgentCallApplication,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/environments/{environment_id}/agent-call-applications",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"environment_id"},
		QueryParams:          nil,
		Summary:              "Register an Application for Agent calls",
	},
	OperationReplaceApplicationRequirements: {
		ID:                   OperationReplaceApplicationRequirements,
		Method:               HTTPMethodPUT,
		Path:                 "/v1/applications/{application_id}/requirements",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"application_id"},
		QueryParams:          nil,
		Summary:              "replaceApplicationRequirements",
	},
	OperationReplaceCatalogDraft: {
		ID:                   OperationReplaceCatalogDraft,
		Method:               HTTPMethodPUT,
		Path:                 "/v1/catalogs/{catalog_id}/draft",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"catalog_id"},
		QueryParams:          nil,
		Summary:              "Replace a Catalog Draft",
	},
	OperationReplaceDeviceConfigurationOverrides: {
		ID:                   OperationReplaceDeviceConfigurationOverrides,
		Method:               HTTPMethodPUT,
		Path:                 "/v1/devices/{device_id}/device-configuration",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"device_id"},
		QueryParams:          nil,
		Summary:              "Replace a Device's Configuration Overrides",
	},
	OperationReplaceEnvironmentDeviceConfiguration: {
		ID:                   OperationReplaceEnvironmentDeviceConfiguration,
		Method:               HTTPMethodPUT,
		Path:                 "/v1/device-configuration",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          []string{"environment_id", "project_id"},
		Summary:              "Replace an Environment's Device Configuration",
	},
	OperationReplaceMerchantOrderLines: {
		ID:                   OperationReplaceMerchantOrderLines,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/merchant-orders/{merchant_order_id}/lines",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"merchant_order_id"},
		QueryParams:          nil,
		Summary:              "Replace Merchant Order Lines",
	},
	OperationReplaceOrganizationDeviceConfiguration: {
		ID:                   OperationReplaceOrganizationDeviceConfiguration,
		Method:               HTTPMethodPUT,
		Path:                 "/v1/organizations/{organization_id}/device-configuration",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"organization_id"},
		QueryParams:          nil,
		Summary:              "Replace an Organization's Device Configuration",
	},
	OperationReplaceProjectDeviceConfiguration: {
		ID:                   OperationReplaceProjectDeviceConfiguration,
		Method:               HTTPMethodPUT,
		Path:                 "/v1/projects/{project_id}/device-configuration",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"project_id"},
		QueryParams:          nil,
		Summary:              "Replace a Project's Device Configuration",
	},
	OperationRequestMerchantOrderPayment: {
		ID:                   OperationRequestMerchantOrderPayment,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/merchant-orders/{merchant_order_id}/payment",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"merchant_order_id"},
		QueryParams:          nil,
		Summary:              "Request Merchant Order Payment",
	},
	OperationResumeRealtimeConnection: {
		ID:                   OperationResumeRealtimeConnection,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/realtime/connections/resume",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Exchange one resume token for a new single-use Realtime ticket",
	},
	OperationRetainCallContent: {
		ID:                   OperationRetainCallContent,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/rooms/{room_id}/call-content-retention",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      2,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"room_id"},
		QueryParams:          nil,
		Summary:              "Keep call content",
	},
	OperationRevokeAgentCallApplication: {
		ID:                   OperationRevokeAgentCallApplication,
		Method:               HTTPMethodDELETE,
		Path:                 "/v1/environments/{environment_id}/agent-call-applications/{application_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"environment_id", "application_id"},
		QueryParams:          nil,
		Summary:              "Revoke an Agent call Application registration",
	},
	OperationRevokeAppSession: {
		ID:                   OperationRevokeAppSession,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/app-sessions/{app_session_id}/revoke",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"app_session_id"},
		QueryParams:          nil,
		Summary:              "revokeAppSession",
	},
	OperationRevokeApplication: {
		ID:                   OperationRevokeApplication,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/applications/{application_id}/revoke",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"application_id"},
		QueryParams:          nil,
		Summary:              "Revoke an active Application",
	},
	OperationRevokeCredential: {
		ID:                   OperationRevokeCredential,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/credentials/{credential_id}/revoke",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"credential_id"},
		QueryParams:          nil,
		Summary:              "Revoke a Service Principal credential",
	},
	OperationRevokeDelegation: {
		ID:                   OperationRevokeDelegation,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/delegations/{delegation_id}/revoke",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"delegation_id"},
		QueryParams:          nil,
		Summary:              "revokeDelegation",
	},
	OperationRevokeDevice: {
		ID:                   OperationRevokeDevice,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/devices/{device_id}/revoke",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"device_id"},
		QueryParams:          nil,
		Summary:              "Draft revokeDevice",
	},
	OperationRevokeIntegrationConnection: {
		ID:                   OperationRevokeIntegrationConnection,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/integration-connections/{integration_connection_id}/revoke",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"integration_connection_id"},
		QueryParams:          nil,
		Summary:              "Revoke an integration connection",
	},
	OperationRevokeOrganizationInvitation: {
		ID:                   OperationRevokeOrganizationInvitation,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/organizations/{organization_id}/invitations/{invitation_id}/revoke",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"organization_id", "invitation_id"},
		QueryParams:          nil,
		Summary:              "Revoke a pending member invitation",
	},
	OperationRevokeRTCConnection: {
		ID:                   OperationRevokeRTCConnection,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/rtc/connections/{connection_id}/revoke",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"connection_id"},
		QueryParams:          nil,
		Summary:              "revoke RTC connection",
	},
	OperationRevokeRoomInvitation: {
		ID:                   OperationRevokeRoomInvitation,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/rooms/{room_id}/invitations/{invitation_id}/revoke",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"room_id", "invitation_id"},
		QueryParams:          nil,
		Summary:              "Revoke a Room invitation and remove its guests",
	},
	OperationRevokeStandingDelegation: {
		ID:                   OperationRevokeStandingDelegation,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/devices/{device_id}/standing-delegations/{delegation_id}/revoke",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"device_id", "delegation_id"},
		QueryParams:          nil,
		Summary:              "revokeStandingDelegation",
	},
	OperationRevokeVoiceWidget: {
		ID:                   OperationRevokeVoiceWidget,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/voice-widgets/{voice_widget_id}/revoke",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"voice_widget_id"},
		QueryParams:          nil,
		Summary:              "Revoke a Voice Widget",
	},
	OperationRotateCredential: {
		ID:                   OperationRotateCredential,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/credentials/{credential_id}/rotate",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"credential_id"},
		QueryParams:          nil,
		Summary:              "Rotate a Service Principal credential",
	},
	OperationRotateDeviceCredential: {
		ID:                   OperationRotateDeviceCredential,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/devices/{device_id}/credentials/rotate",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"device_id"},
		QueryParams:          nil,
		Summary:              "Draft rotateDeviceCredential",
	},
	OperationRotateInboxCredentials: {
		ID:                   OperationRotateInboxCredentials,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/inbox/credentials/rotate",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Rotate Inbox Credentials",
	},
	OperationRotateWebhookEndpointSecret: {
		ID:                   OperationRotateWebhookEndpointSecret,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/webhook-endpoints/{webhook_endpoint_id}/rotate-secret",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"webhook_endpoint_id"},
		QueryParams:          nil,
		Summary:              "Rotate a webhook endpoint signing secret",
	},
	OperationSayAgentExecution: {
		ID:                   OperationSayAgentExecution,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/rooms/{room_id}/agent-executions/{agent_execution_id}/say",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"room_id", "agent_execution_id"},
		QueryParams:          nil,
		Summary:              "Speak verbatim text in an active Agent Execution",
	},
	OperationSetAgentDefinitionBrainSecret: {
		ID:                   OperationSetAgentDefinitionBrainSecret,
		Method:               HTTPMethodPUT,
		Path:                 "/v1/agent-definitions/{agent_definition_id}/brain-secret",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"agent_definition_id"},
		QueryParams:          nil,
		Summary:              "Set Agent Definition brain secret",
	},
	OperationSetCatalogAvailability: {
		ID:                   OperationSetCatalogAvailability,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/catalogs/{catalog_id}/availability",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"catalog_id"},
		QueryParams:          nil,
		Summary:              "Set Catalog Availability",
	},
	OperationStartAgentCall: {
		ID:                   OperationStartAgentCall,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/agent-calls",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      2,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Start an Agent call with a join link",
	},
	OperationStartDeviceAgentCall: {
		ID:                   OperationStartDeviceAgentCall,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/devices/{device_id}/agent-calls",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    true,
		HasRequestBody:       true,
		PathParams:           []string{"device_id"},
		QueryParams:          nil,
		Summary:              "Start an Agent call from a Device",
	},
	OperationStopAgentExecution: {
		ID:                   OperationStopAgentExecution,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/rooms/{room_id}/agent-executions/{agent_execution_id}/stop",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"room_id", "agent_execution_id"},
		QueryParams:          nil,
		Summary:              "Request Agent execution stop",
	},
	OperationStopAgentSandboxSession: {
		ID:                   OperationStopAgentSandboxSession,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/rooms/{room_id}/agent-sandbox-sessions/{agent_sandbox_session_id}/stop",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      2,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"room_id", "agent_sandbox_session_id"},
		QueryParams:          nil,
		Summary:              "Stop Agent sandbox session",
	},
	OperationSubmitMerchantOrder: {
		ID:                   OperationSubmitMerchantOrder,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/merchant-orders/{merchant_order_id}/submit",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"merchant_order_id"},
		QueryParams:          nil,
		Summary:              "Submit a Merchant Order",
	},
	OperationUpdateAgentDefinition: {
		ID:                   OperationUpdateAgentDefinition,
		Method:               HTTPMethodPUT,
		Path:                 "/v1/agent-definitions/{agent_definition_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"agent_definition_id"},
		QueryParams:          nil,
		Summary:              "Update an Agent Definition",
	},
	OperationUpdateApplication: {
		ID:                   OperationUpdateApplication,
		Method:               HTTPMethodPATCH,
		Path:                 "/v1/applications/{application_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"application_id"},
		QueryParams:          nil,
		Summary:              "Update an active Application",
	},
	OperationUpdateCurrentUser: {
		ID:                   OperationUpdateCurrentUser,
		Method:               HTTPMethodPATCH,
		Path:                 "/v1/me",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Set or clear the signed-in user's own display name",
	},
	OperationUpdateDevice: {
		ID:                   OperationUpdateDevice,
		Method:               HTTPMethodPATCH,
		Path:                 "/v1/devices/{device_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"device_id"},
		QueryParams:          nil,
		Summary:              "Draft updateDevice",
	},
	OperationUpdateOrganization: {
		ID:                   OperationUpdateOrganization,
		Method:               HTTPMethodPATCH,
		Path:                 "/v1/organizations/{organization_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"organization_id"},
		QueryParams:          nil,
		Summary:              "Draft updateOrganization",
	},
	OperationUpdateProject: {
		ID:                   OperationUpdateProject,
		Method:               HTTPMethodPATCH,
		Path:                 "/v1/projects/{project_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"project_id"},
		QueryParams:          nil,
		Summary:              "Draft updateProject",
	},
	OperationUpdateVoiceWidget: {
		ID:                   OperationUpdateVoiceWidget,
		Method:               HTTPMethodPATCH,
		Path:                 "/v1/voice-widgets/{voice_widget_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"voice_widget_id"},
		QueryParams:          nil,
		Summary:              "Update a Voice Widget",
	},
	OperationUpdateWebhookEndpoint: {
		ID:                   OperationUpdateWebhookEndpoint,
		Method:               HTTPMethodPATCH,
		Path:                 "/v1/webhook-endpoints/{webhook_endpoint_id}",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"webhook_endpoint_id"},
		QueryParams:          nil,
		Summary:              "Update a webhook endpoint",
	},
	OperationUpgradeOrganizationToEnterprise: {
		ID:                   OperationUpgradeOrganizationToEnterprise,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/organizations/{organization_id}/upgrade",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      1,
		AdmitsRegistryDigest: false,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           []string{"organization_id"},
		QueryParams:          nil,
		Summary:              "Upgrade an individual Organization to an enterprise Organization",
	},
	OperationWithdrawAgentCallVisitorContentConsent: {
		ID:                   OperationWithdrawAgentCallVisitorContentConsent,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/agent-calls/{agent_call_link_id}/visitor-consent/withdraw",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"agent_call_link_id"},
		QueryParams:          nil,
		Summary:              "Relay visitor content delivery consent withdrawal for an Agent call",
	},
	OperationWithdrawCallContent: {
		ID:                   OperationWithdrawCallContent,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/rooms/{room_id}/call-content-retention/withdraw",
		Auth:                 AuthModeBearer,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      3,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       false,
		PathParams:           []string{"room_id"},
		QueryParams:          nil,
		Summary:              "Stop keeping call content",
	},
	OperationWithdrawVisitorContentConsent: {
		ID:                   OperationWithdrawVisitorContentConsent,
		Method:               HTTPMethodPOST,
		Path:                 "/v1/agent-calls/visitor-consent/withdraw",
		Auth:                 AuthModeAnonymous,
		Idempotency:          IdempotencyRequired,
		MinimumProtocol:      6,
		AdmitsRegistryDigest: true,
		IsDevicePrincipal:    false,
		HasRequestBody:       true,
		PathParams:           nil,
		QueryParams:          nil,
		Summary:              "Withdraw visitor content delivery consent with seat secrets",
	},
}

var orderedOperationIDs = []OperationID{
	OperationAcceptMerchantOrder,
	OperationAcceptOrganizationInvitation,
	OperationApproveAgentSandboxAction,
	OperationArchiveAgentDefinition,
	OperationArchiveProject,
	OperationAuthorizeIntegrationConnection,
	OperationCancelMerchantOrder,
	OperationCancelTask,
	OperationClaimDevicePairingSession,
	OperationClearAgentDefinitionBrainSecret,
	OperationCloseAppSession,
	OperationCloseRoom,
	OperationCompleteMerchantOrder,
	OperationCreateAgentDefinition,
	OperationCreateAgentExecution,
	OperationCreateAgentSandboxSession,
	OperationCreateAppSession,
	OperationCreateApplication,
	OperationCreateCallSummary,
	OperationCreateCatalog,
	OperationCreateConsentRequest,
	OperationCreateContextSnapshot,
	OperationCreateCredential,
	OperationCreateDelegation,
	OperationCreateDevice,
	OperationCreateDevicePairingSession,
	OperationCreateDeviceProvisioningSession,
	OperationCreateIntegrationConnection,
	OperationCreateMerchantOrder,
	OperationCreateOrganization,
	OperationCreateOrganizationInvitation,
	OperationCreateOrganizationMembership,
	OperationCreateProject,
	OperationCreateRTCConnection,
	OperationCreateRealtimeConnection,
	OperationCreateRoom,
	OperationCreateRoomInvitation,
	OperationCreateRoomInvitationConnection,
	OperationCreateSource,
	OperationCreateStandingDelegation,
	OperationCreateTask,
	OperationCreateVoiceWidget,
	OperationCreateVoiceWidgetCall,
	OperationCreateWebhookEndpoint,
	OperationDecideConsentRequest,
	OperationDeleteWebhookEndpoint,
	OperationDisableInbox,
	OperationDisableWebhookEndpoint,
	OperationEnableInbox,
	OperationEnableWebhookEndpoint,
	OperationEndRTCPublication,
	OperationEvaluateApplicationCompatibility,
	OperationExchangeDeviceAccessToken,
	OperationExchangeDeviceProvisioningCode,
	OperationGetAction,
	OperationGetAgentDefinition,
	OperationGetAgentExecution,
	OperationGetAgentSandboxSession,
	OperationGetAppSession,
	OperationGetAppSessionCapabilities,
	OperationGetApplication,
	OperationGetApplicationRequirements,
	OperationGetArtifact,
	OperationGetBillingBalance,
	OperationGetBillingOrder,
	OperationGetCapability,
	OperationGetCatalog,
	OperationGetConsentRequest,
	OperationGetContextSnapshot,
	OperationGetCredential,
	OperationGetCurrentCredential,
	OperationGetCurrentUser,
	OperationGetDelegation,
	OperationGetDeveloperLogTimeline,
	OperationGetDevice,
	OperationGetDeviceAgentCall,
	OperationGetDeviceConfigurationOptions,
	OperationGetDeviceConfigurationOverrides,
	OperationGetDeviceFlashConfiguration,
	OperationGetEffectiveDeviceConfiguration,
	OperationGetEnvironmentDeviceConfiguration,
	OperationGetIntegrationConnection,
	OperationGetMerchantOrder,
	OperationGetOrganization,
	OperationGetOrganizationDeviceConfiguration,
	OperationGetOwnDeviceConfiguration,
	OperationGetPayOrder,
	OperationGetProject,
	OperationGetProjectDeviceConfiguration,
	OperationGetPublishedCatalog,
	OperationGetRTCConnection,
	OperationGetRTCConnectionPresence,
	OperationGetRTCMediaKeys,
	OperationGetRealtimeCapabilities,
	OperationGetRoom,
	OperationGetSource,
	OperationGetTask,
	OperationGetUsageSummary,
	OperationGetVoiceWidget,
	OperationGetVoiceWidgetPublicConfig,
	OperationGetWebhookEndpoint,
	OperationGrantAgentCallVisitorContentConsent,
	OperationGrantVisitorContentConsent,
	OperationJoinAgentCall,
	OperationListActions,
	OperationListAgentDefinitionVersions,
	OperationListAgentDefinitions,
	OperationListApplications,
	OperationListArtifacts,
	OperationListBillingDocuments,
	OperationListBillingOrders,
	OperationListBillingProducts,
	OperationListCapabilities,
	OperationListCatalogs,
	OperationListCredentials,
	OperationListDelegations,
	OperationListDeveloperLogs,
	OperationListDevices,
	OperationListInboxBindings,
	OperationListIntegrationConnections,
	OperationListMerchantOrders,
	OperationListMyDevices,
	OperationListOrganizationInvitations,
	OperationListOrganizationMemberships,
	OperationListOrganizations,
	OperationListProjectEnvironments,
	OperationListProjects,
	OperationListRoomParticipants,
	OperationListRoomSignals,
	OperationListRooms,
	OperationListSources,
	OperationListStandingDelegations,
	OperationListTasks,
	OperationListUsageEvents,
	OperationListVoiceWidgetUsageEvents,
	OperationListVoiceWidgets,
	OperationListWebhookEndpoints,
	OperationLookupDevicePairingSession,
	OperationMarkMerchantOrderReady,
	OperationOpenPayOrder,
	OperationPollDevicePairingSession,
	OperationPublishCatalog,
	OperationPublishDeviceCapabilities,
	OperationPublishDeviceRPCMethods,
	OperationPublishVoiceWidget,
	OperationQuoteMerchantOrder,
	OperationRegisterAgentCallApplication,
	OperationReplaceApplicationRequirements,
	OperationReplaceCatalogDraft,
	OperationReplaceDeviceConfigurationOverrides,
	OperationReplaceEnvironmentDeviceConfiguration,
	OperationReplaceMerchantOrderLines,
	OperationReplaceOrganizationDeviceConfiguration,
	OperationReplaceProjectDeviceConfiguration,
	OperationRequestMerchantOrderPayment,
	OperationResumeRealtimeConnection,
	OperationRetainCallContent,
	OperationRevokeAgentCallApplication,
	OperationRevokeAppSession,
	OperationRevokeApplication,
	OperationRevokeCredential,
	OperationRevokeDelegation,
	OperationRevokeDevice,
	OperationRevokeIntegrationConnection,
	OperationRevokeOrganizationInvitation,
	OperationRevokeRTCConnection,
	OperationRevokeRoomInvitation,
	OperationRevokeStandingDelegation,
	OperationRevokeVoiceWidget,
	OperationRotateCredential,
	OperationRotateDeviceCredential,
	OperationRotateInboxCredentials,
	OperationRotateWebhookEndpointSecret,
	OperationSayAgentExecution,
	OperationSetAgentDefinitionBrainSecret,
	OperationSetCatalogAvailability,
	OperationStartAgentCall,
	OperationStartDeviceAgentCall,
	OperationStopAgentExecution,
	OperationStopAgentSandboxSession,
	OperationSubmitMerchantOrder,
	OperationUpdateAgentDefinition,
	OperationUpdateApplication,
	OperationUpdateCurrentUser,
	OperationUpdateDevice,
	OperationUpdateOrganization,
	OperationUpdateProject,
	OperationUpdateVoiceWidget,
	OperationUpdateWebhookEndpoint,
	OperationUpgradeOrganizationToEnterprise,
	OperationWithdrawAgentCallVisitorContentConsent,
	OperationWithdrawCallContent,
	OperationWithdrawVisitorContentConsent,
}

func cloneOperationSpec(spec OperationSpec) OperationSpec {
	spec.PathParams = slices.Clone(spec.PathParams)
	spec.QueryParams = slices.Clone(spec.QueryParams)
	return spec
}

// OperationsMap returns a defensive deep-copied map of every canonical OperationSpec.
func OperationsMap() map[OperationID]OperationSpec {
	out := make(map[OperationID]OperationSpec, len(operations))
	for id, spec := range operations {
		out[id] = cloneOperationSpec(spec)
	}
	return out
}

// LookupOperation returns a defensive copy of the OperationSpec for id.
func LookupOperation(id OperationID) (OperationSpec, bool) {
	spec, ok := operations[id]
	if !ok {
		return OperationSpec{}, false
	}
	return cloneOperationSpec(spec), true
}

// LookupOperationByWireID returns a defensive copy of the OperationSpec matching a raw OpenAPI operationId.
func LookupOperationByWireID(wireID string) (OperationSpec, bool) {
	return LookupOperation(OperationID(wireID))
}

// AllOperations returns defensive copies of all canonical OperationSpec descriptors in deterministic ASCII order.
func AllOperations() []OperationSpec {
	out := make([]OperationSpec, 0, len(orderedOperationIDs))
	for _, id := range orderedOperationIDs {
		out = append(out, cloneOperationSpec(operations[id]))
	}
	return out
}

// ProtocolDeclarationOperationIDs returns all operations admitting the OneSay-Registry-Digest header.
func ProtocolDeclarationOperationIDs() []OperationID {
	out := make([]OperationID, 0)
	for _, id := range orderedOperationIDs {
		if operations[id].AdmitsRegistryDigest {
			out = append(out, id)
		}
	}
	return out
}

// DevicePrincipalOperationIDs returns all Device-principal operations that must never send OneSay-Registry-Digest.
func DevicePrincipalOperationIDs() []OperationID {
	out := make([]OperationID, 0)
	for _, id := range orderedOperationIDs {
		if operations[id].IsDevicePrincipal {
			out = append(out, id)
		}
	}
	return out
}
