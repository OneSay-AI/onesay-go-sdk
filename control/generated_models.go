// Code generated from OneSay canonical specs (SHA-256: 420a29b11204e51c46186cd6f814146ba35c8abce5808ab228c44376cb5c8ca9). DO NOT EDIT.

package control

import "encoding/json"

// VisitorContentConsentState mirrors OpenAPI schema VisitorContentConsentResource.properties.state.
type VisitorContentConsentState string

const (
	VisitorContentConsentStateGranted   VisitorContentConsentState = "granted"
	VisitorContentConsentStateDenied    VisitorContentConsentState = "denied"
	VisitorContentConsentStateWithdrawn VisitorContentConsentState = "withdrawn"
)

// OneSayErrorDetail mirrors OpenAPI schema ErrorEnvelope.properties.error.
type OneSayErrorDetail struct {
	Code      string                     `json:"code"`
	Message   string                     `json:"message"`
	Type      string                     `json:"type"`
	RequestID string                     `json:"request_id"`
	Retryable bool                       `json:"retryable"`
	Details   map[string]json.RawMessage `json:"details,omitempty"`
}

// OneSayErrorEnvelope mirrors OpenAPI schema ErrorEnvelope.
type OneSayErrorEnvelope struct {
	Error OneSayErrorDetail `json:"error"`
}

// VisitorContentConsentDecisionInput mirrors OpenAPI schema VisitorContentConsentDecisionInput.
type VisitorContentConsentDecisionInput struct {
	Decision      string  `json:"decision"`
	NoticeVersion *string `json:"notice_version,omitempty"`
}

// AgentCallJoinRequest mirrors OpenAPI schema JoinAgentCallRequest.
type AgentCallJoinRequest struct {
	JoinSecret            string                              `json:"join_secret"`
	DisplayName           string                              `json:"display_name"`
	RejoinSecret          *string                             `json:"rejoin_secret,omitempty"`
	VisitorContentConsent *VisitorContentConsentDecisionInput `json:"visitor_content_consent,omitempty"`
}

// RTCConnectionMaterial mirrors OpenAPI schema RTCConnectionMaterial.
type RTCConnectionMaterial struct {
	Type        string `json:"type"`
	ServerURL   string `json:"server_url"`
	AccessToken string `json:"access_token"`
	ExpiresAt   string `json:"expires_at"`
}

// RTCConnectionCapabilities mirrors OpenAPI schema RTCConnectionCapabilities.
type RTCConnectionCapabilities struct {
	Audio       bool `json:"audio"`
	DataPackets bool `json:"data_packets"`
	DataTracks  bool `json:"data_tracks"`
	E2EE        bool `json:"e2ee"`
}

// RTCPublicationBindingMaterial mirrors OpenAPI schema RTCPublicationBindingMaterial.
type RTCPublicationBindingMaterial struct {
	Type       string `json:"type"`
	BindHandle string `json:"bind_handle"`
	ExpiresAt  string `json:"expires_at"`
}

// RTCMicrophonePublication mirrors OpenAPI schema AgentCallJoinResource.properties.microphone_publication.
type RTCMicrophonePublication struct {
	PublicationID   string                        `json:"publication_id"`
	BindingMaterial RTCPublicationBindingMaterial `json:"binding_material"`
}

// AgentCallJoinResource mirrors OpenAPI schema AgentCallJoinResource.
type AgentCallJoinResource struct {
	AgentCallLinkID       string                      `json:"agent_call_link_id"`
	ConnectionID          string                      `json:"connection_id"`
	RoomID                string                      `json:"room_id"`
	ParticipantID         string                      `json:"participant_id"`
	ServiceKind           string                      `json:"service_kind"`
	ConnectionGeneration  int64                       `json:"connection_generation"`
	State                 string                      `json:"state"`
	ExpiresAt             string                      `json:"expires_at"`
	RevokedAt             *string                     `json:"revoked_at,omitempty"`
	ConnectionMaterial    RTCConnectionMaterial       `json:"connection_material"`
	Capabilities          RTCConnectionCapabilities   `json:"capabilities"`
	MicrophonePublication RTCMicrophonePublication    `json:"microphone_publication"`
	RejoinSecret          *string                     `json:"rejoin_secret,omitempty"`
	ContentConsentState   *VisitorContentConsentState `json:"content_consent_state,omitempty"`
	ContentConsentEpoch   *int64                      `json:"content_consent_epoch,omitempty"`
}

// AgentCallJoinResponse mirrors OpenAPI schema AgentCallJoinResponse.
type AgentCallJoinResponse struct {
	Data AgentCallJoinResource `json:"data"`
}

// VisitorConsentRequest mirrors OpenAPI schema SeatSecretGrantVisitorContentConsentRequest.
type VisitorConsentRequest struct {
	JoinSecret    string  `json:"join_secret"`
	RejoinSecret  string  `json:"rejoin_secret"`
	NoticeVersion *string `json:"notice_version,omitempty"`
}

// VisitorConsentWithdrawRequest mirrors OpenAPI schema SeatSecretWithdrawVisitorContentConsentRequest.
type VisitorConsentWithdrawRequest struct {
	JoinSecret   string `json:"join_secret"`
	RejoinSecret string `json:"rejoin_secret"`
}

// VisitorContentConsentResource mirrors OpenAPI schema VisitorContentConsentResource.
type VisitorContentConsentResource struct {
	VisitorContentConsentID string                     `json:"visitor_content_consent_id"`
	RoomID                  string                     `json:"room_id"`
	AgentCallLinkID         *string                    `json:"agent_call_link_id,omitempty"`
	Purpose                 string                     `json:"purpose"`
	State                   VisitorContentConsentState `json:"state"`
	ConsentEpoch            int64                      `json:"consent_epoch"`
	NoticeVersion           *string                    `json:"notice_version,omitempty"`
	GrantedAt               *string                    `json:"granted_at,omitempty"`
	WithdrawnAt             *string                    `json:"withdrawn_at,omitempty"`
	UpdatedAt               string                     `json:"updated_at"`
}

// VisitorConsentResponse mirrors OpenAPI schema VisitorContentConsentResponse.
type VisitorConsentResponse struct {
	Data VisitorContentConsentResource `json:"data"`
}

// RTCConnectionAgentOptions mirrors OpenAPI schema RtcConnectionCreateInput.properties.agent.
type RTCConnectionAgentOptions struct {
	Mode string `json:"mode"`
}

// RTCConnectionCreateRequest mirrors OpenAPI schema RtcConnectionCreateInput.
type RTCConnectionCreateRequest struct {
	RoomID             string                     `json:"room_id"`
	AppSessionID       string                     `json:"app_session_id"`
	MediaEncryption    *string                    `json:"media_encryption,omitempty"`
	MicrophoneSourceID *string                    `json:"microphone_source_id,omitempty"`
	Agent              *RTCConnectionAgentOptions `json:"agent,omitempty"`
}

// RTCConnectionResource mirrors OpenAPI schema RTCConnectionResource.
type RTCConnectionResource struct {
	ConnectionID         string  `json:"connection_id"`
	RoomID               string  `json:"room_id"`
	ParticipantID        string  `json:"participant_id"`
	AppSessionID         string  `json:"app_session_id"`
	ServiceKind          string  `json:"service_kind"`
	ConnectionGeneration int64   `json:"connection_generation"`
	State                string  `json:"state"`
	ExpiresAt            string  `json:"expires_at"`
	RevokedAt            *string `json:"revoked_at,omitempty"`
}

// RTCConnectionResponse mirrors OpenAPI schema RTCConnectionResponse.
type RTCConnectionResponse struct {
	Data RTCConnectionResource `json:"data"`
}

// RTCConnectionAdmissionResource mirrors OpenAPI schema RTCConnectionAdmissionResource.
type RTCConnectionAdmissionResource struct {
	ConnectionID          string                    `json:"connection_id"`
	RoomID                string                    `json:"room_id"`
	ParticipantID         string                    `json:"participant_id"`
	AppSessionID          string                    `json:"app_session_id"`
	ServiceKind           string                    `json:"service_kind"`
	ConnectionGeneration  int64                     `json:"connection_generation"`
	State                 string                    `json:"state"`
	ExpiresAt             string                    `json:"expires_at"`
	RevokedAt             *string                   `json:"revoked_at,omitempty"`
	ConnectionMaterial    RTCConnectionMaterial     `json:"connection_material"`
	Capabilities          RTCConnectionCapabilities `json:"capabilities"`
	MicrophonePublication *RTCMicrophonePublication `json:"microphone_publication,omitempty"`
	AgentExecutionID      *string                   `json:"agent_execution_id,omitempty"`
}

// RTCConnectionCreateResponse mirrors OpenAPI schema RTCConnectionAdmissionResponse.
type RTCConnectionCreateResponse struct {
	Data RTCConnectionAdmissionResource `json:"data"`
}

// RTCRoomPreparationAcceptedResource mirrors OpenAPI schema RTCRoomPreparationAcceptedResource.
type RTCRoomPreparationAcceptedResource struct {
	RoomID       string `json:"room_id"`
	State        string `json:"state"`
	RetryAfterMs int    `json:"retry_after_ms"`
}

// RTCRoomPreparationAcceptedResponse mirrors OpenAPI schema RTCRoomPreparationAcceptedResponse.
type RTCRoomPreparationAcceptedResponse struct {
	Data RTCRoomPreparationAcceptedResource `json:"data"`
}

// RTCPublicationAdmissionResource mirrors OpenAPI schema RTCPublicationAdmissionResource.
type RTCPublicationAdmissionResource struct {
	PublicationID         string                        `json:"publication_id"`
	SignalID              string                        `json:"signal_id"`
	RoomID                string                        `json:"room_id"`
	ParticipantID         string                        `json:"participant_id"`
	SourceID              string                        `json:"source_id"`
	ConnectionID          string                        `json:"connection_id"`
	ConnectionGeneration  int64                         `json:"connection_generation"`
	PublicationGeneration int64                         `json:"publication_generation"`
	Profile               string                        `json:"profile"`
	MediaDirection        string                        `json:"media_direction"`
	DesiredState          string                        `json:"desired_state"`
	State                 string                        `json:"state"`
	AuthorityExpiresAt    string                        `json:"authority_expires_at"`
	RequestedEndAt        *string                       `json:"requested_end_at,omitempty"`
	StartedAt             *string                       `json:"started_at,omitempty"`
	EndedAt               *string                       `json:"ended_at,omitempty"`
	BindingMaterial       RTCPublicationBindingMaterial `json:"binding_material"`
}

// RTCMediaKeyEntry mirrors OpenAPI schema RTCMediaKeyEpoch.
type RTCMediaKeyEntry struct {
	Epoch    int64  `json:"epoch"`
	KeyIndex int    `json:"key_index"`
	StartsAt string `json:"starts_at"`
	EndsAt   string `json:"ends_at"`
	Key      string `json:"key"`
}

// RTCMediaKeyGeneration mirrors OpenAPI schema RTCMediaKeyGeneration.
type RTCMediaKeyGeneration struct {
	KeyGeneration int64  `json:"key_generation"`
	KeyIndex      int    `json:"key_index"`
	Key           string `json:"key"`
}

// RTCMediaKeySender mirrors OpenAPI schema RTCMediaKeySender.
type RTCMediaKeySender struct {
	PublisherIdentity string                 `json:"publisher_identity"`
	Keys              []RTCMediaKeyEntry     `json:"keys,omitempty"`
	CurrentKey        *RTCMediaKeyGeneration `json:"current_key,omitempty"`
}

// RTCMediaKeyReceiver mirrors OpenAPI schema RTCMediaKeyReceiver.
type RTCMediaKeyReceiver struct {
	PublicationID     *string                `json:"publication_id,omitempty"`
	PublisherIdentity string                 `json:"publisher_identity"`
	Keys              []RTCMediaKeyEntry     `json:"keys,omitempty"`
	CurrentKey        *RTCMediaKeyGeneration `json:"current_key,omitempty"`
}

// RTCMediaKeysResource mirrors OpenAPI schema RTCMediaKeysResource.
type RTCMediaKeysResource struct {
	ConnectionID         string                `json:"connection_id"`
	ConnectionGeneration int64                 `json:"connection_generation"`
	MediaEncryption      string                `json:"media_encryption"`
	KeyModel             *string               `json:"key_model,omitempty"`
	RootVersion          string                `json:"root_version"`
	IssuedAt             string                `json:"issued_at"`
	ExpiresAt            *string               `json:"expires_at,omitempty"`
	Sender               *RTCMediaKeySender    `json:"sender,omitempty"`
	Receivers            []RTCMediaKeyReceiver `json:"receivers"`
}

// RTCMediaKeysResponse mirrors OpenAPI schema RTCMediaKeysResponse.
type RTCMediaKeysResponse struct {
	Data RTCMediaKeysResource `json:"data"`
}

// DeviceAgentCallStartRequest mirrors OpenAPI schema StartDeviceAgentCallRequest.
type DeviceAgentCallStartRequest struct {
	AgentProfile string  `json:"agent_profile"`
	SourceID     *string `json:"source_id,omitempty"`
}

// DeviceAgentCallResource mirrors OpenAPI schema DeviceAgentCallResponse.properties.data.
type DeviceAgentCallResource struct {
	RoomID       string                          `json:"room_id"`
	AppSessionID string                          `json:"app_session_id"`
	Connection   RTCConnectionAdmissionResource  `json:"connection"`
	Publication  RTCPublicationAdmissionResource `json:"publication"`
}

// DeviceAgentCallResponse mirrors OpenAPI schema DeviceAgentCallResponse.
type DeviceAgentCallResponse struct {
	Data DeviceAgentCallResource `json:"data"`
}

// DeviceAgentCallState mirrors OpenAPI schema DeviceAgentCallState.
type DeviceAgentCallState struct {
	ID        string  `json:"id"`
	State     string  `json:"state"`
	RoomID    string  `json:"room_id"`
	EndReason *string `json:"end_reason,omitempty"`
}

// DeviceAgentCallListResponse mirrors OpenAPI schema DeviceAgentCallListResponse.
type DeviceAgentCallListResponse struct {
	Data []DeviceAgentCallState `json:"data"`
}

// DeviceSummary mirrors OpenAPI schema DeviceResource.
type DeviceSummary struct {
	ID                 string                     `json:"id"`
	ProjectID          string                     `json:"project_id"`
	EnvironmentID      string                     `json:"environment_id"`
	ApplicationID      string                     `json:"application_id"`
	Name               string                     `json:"name"`
	Model              string                     `json:"model"`
	Status             string                     `json:"status"`
	FirmwareVersion    string                     `json:"firmware_version"`
	SDKVersion         string                     `json:"sdk_version"`
	Metadata           map[string]string          `json:"metadata"`
	CreatedAt          string                     `json:"created_at"`
	UpdatedAt          string                     `json:"updated_at"`
	LastSeenAt         *string                    `json:"last_seen_at,omitempty"`
	RevokedAt          *string                    `json:"revoked_at,omitempty"`
	CallSetup          map[string]json.RawMessage `json:"call_setup,omitempty"`
	LastFirmwareUpdate map[string]json.RawMessage `json:"last_firmware_update,omitempty"`
}

// DeviceListResponse mirrors OpenAPI schema DevicePageEnvelope.
type DeviceListResponse struct {
	Data       []DeviceSummary `json:"data"`
	NextCursor *string         `json:"next_cursor,omitempty"`
	HasMore    bool            `json:"has_more"`
}

// MyDeviceSummary mirrors OpenAPI schema MyDeviceSummary.
type MyDeviceSummary struct {
	Device                   DeviceSummary `json:"device"`
	OrganizationID           string        `json:"organization_id"`
	OrganizationName         string        `json:"organization_name"`
	ProjectName              string        `json:"project_name"`
	EnvironmentKind          string        `json:"environment_kind"`
	IsPersonalWorkspace      bool          `json:"is_personal_workspace"`
	HardwareBoardFamily      *string       `json:"hardware_board_family,omitempty"`
	HardwareShortID          *string       `json:"hardware_short_id,omitempty"`
	PairedByUserID           *string       `json:"paired_by_user_id,omitempty"`
	StandingDelegationActive *bool         `json:"standing_delegation_active,omitempty"`
}

// MyDeviceListResponse mirrors OpenAPI schema MyDeviceListEnvelope.
type MyDeviceListResponse struct {
	Data []MyDeviceSummary `json:"data"`
}

// DeviceProvisioningExchangeRequest mirrors OpenAPI schema ExchangeDeviceProvisioningRequest.
type DeviceProvisioningExchangeRequest struct {
	ProvisioningCode string `json:"provisioning_code"`
}

// DeviceCredentialMetadata mirrors OpenAPI schema DeviceCredentialMetadata.
type DeviceCredentialMetadata struct {
	ID        string   `json:"id"`
	Prefix    string   `json:"prefix"`
	Status    string   `json:"status"`
	Scopes    []string `json:"scopes"`
	CreatedAt string   `json:"created_at"`
}

// DeviceCredentialResource mirrors OpenAPI schema DeviceCredentialResource.
type DeviceCredentialResource struct {
	Device       DeviceSummary            `json:"device"`
	Credential   DeviceCredentialMetadata `json:"credential"`
	DeviceSecret string                   `json:"device_secret"`
}

// DeviceProvisioningExchangeResponse mirrors OpenAPI schema DeviceCredentialEnvelope.
type DeviceProvisioningExchangeResponse struct {
	Data DeviceCredentialResource `json:"data"`
}

// DeviceAccessTokenResource mirrors OpenAPI schema DeviceAccessTokenEnvelope.properties.data.
type DeviceAccessTokenResource struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresAt   string `json:"expires_at"`
}

// DeviceAccessTokenResponse mirrors OpenAPI schema DeviceAccessTokenEnvelope.
type DeviceAccessTokenResponse struct {
	Data DeviceAccessTokenResource `json:"data"`
}

// DevicePairingStartRequest mirrors OpenAPI schema CreateDevicePairingSessionRequest.
type DevicePairingStartRequest struct {
	HardwareID      string  `json:"hardware_id"`
	BoardFamily     string  `json:"board_family"`
	Model           string  `json:"model"`
	GatewayHost     *string `json:"gateway_host,omitempty"`
	FirmwareVersion *string `json:"firmware_version,omitempty"`
	HardwareVariant *string `json:"hardware_variant,omitempty"`
	ApplicationType *string `json:"application_type,omitempty"`
}

// DevicePairingSessionResource mirrors OpenAPI schema DevicePairingSessionResource.
type DevicePairingSessionResource struct {
	ID                      string `json:"id"`
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	HardwareShortID         string `json:"hardware_short_id"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
	ExpiresAt               string `json:"expires_at"`
}

// DevicePairingStartResponse mirrors OpenAPI schema DevicePairingSessionEnvelope.
type DevicePairingStartResponse struct {
	Data DevicePairingSessionResource `json:"data"`
}

// DevicePairingPollRequest mirrors OpenAPI schema PollDevicePairingSessionRequest.
type DevicePairingPollRequest struct {
	DeviceCode string `json:"device_code"`
}

// DevicePairingPollResource mirrors OpenAPI schema DevicePairingPollResource.
type DevicePairingPollResource struct {
	Status        string  `json:"status"`
	Interval      int     `json:"interval"`
	ExpiresAt     string  `json:"expires_at"`
	DeviceID      *string `json:"device_id,omitempty"`
	DeviceSecret  *string `json:"device_secret,omitempty"`
	ControlAPIURL *string `json:"control_api_url,omitempty"`
	GatewayHost   *string `json:"gateway_host,omitempty"`
	EnvironmentID *string `json:"environment_id,omitempty"`
	ProjectID     *string `json:"project_id,omitempty"`
}

// DevicePairingPollResponse mirrors OpenAPI schema DevicePairingPollEnvelope.
type DevicePairingPollResponse struct {
	Data DevicePairingPollResource `json:"data"`
}

// DevicePairingWorkspaceSummary mirrors OpenAPI schema DevicePairingWorkspaceSummary.
type DevicePairingWorkspaceSummary struct {
	OrganizationID   string `json:"organization_id"`
	OrganizationName string `json:"organization_name"`
	IsPersonal       bool   `json:"is_personal"`
	ProjectID        string `json:"project_id"`
	ProjectName      string `json:"project_name"`
	EnvironmentID    string `json:"environment_id"`
	EnvironmentKind  string `json:"environment_kind"`
}

// DevicePairingLookupResource mirrors OpenAPI schema DevicePairingLookupResource.
type DevicePairingLookupResource struct {
	SessionID             string                          `json:"session_id"`
	Status                string                          `json:"status"`
	ApplicationType       *string                         `json:"application_type,omitempty"`
	BoardFamily           string                          `json:"board_family"`
	HardwareShortID       string                          `json:"hardware_short_id"`
	Model                 string                          `json:"model"`
	FirmwareVersion       *string                         `json:"firmware_version,omitempty"`
	HardwareVariant       *string                         `json:"hardware_variant,omitempty"`
	OwnershipState        string                          `json:"ownership_state"`
	ExistingDeviceID      *string                         `json:"existing_device_id,omitempty"`
	ExistingProjectID     *string                         `json:"existing_project_id,omitempty"`
	ExistingEnvironmentID *string                         `json:"existing_environment_id,omitempty"`
	ExpiresAt             string                          `json:"expires_at"`
	Workspaces            []DevicePairingWorkspaceSummary `json:"workspaces"`
}

// DevicePairingLookupResponse mirrors OpenAPI schema DevicePairingLookupEnvelope.
type DevicePairingLookupResponse struct {
	Data DevicePairingLookupResource `json:"data"`
}

// DevicePairingConfirmRequest mirrors OpenAPI schema ClaimDevicePairingSessionRequest.
type DevicePairingConfirmRequest struct {
	UserCode          string  `json:"user_code"`
	WorkspaceMode     string  `json:"workspace_mode"`
	ProjectID         *string `json:"project_id,omitempty"`
	EnvironmentID     *string `json:"environment_id,omitempty"`
	DeviceName        *string `json:"device_name,omitempty"`
	TransferConfirmed *bool   `json:"transfer_confirmed,omitempty"`
	CopyConfiguration *bool   `json:"copy_configuration,omitempty"`
}

// DevicePairingClaimResource mirrors OpenAPI schema DevicePairingClaimResource.
type DevicePairingClaimResource struct {
	SessionID               string        `json:"session_id"`
	Status                  string        `json:"status"`
	Device                  DeviceSummary `json:"device"`
	OrganizationID          string        `json:"organization_id"`
	ProjectID               string        `json:"project_id"`
	EnvironmentID           string        `json:"environment_id"`
	ApplicationID           string        `json:"application_id"`
	SourceID                *string       `json:"source_id,omitempty"`
	ReusedExistingDevice    bool          `json:"reused_existing_device"`
	StandingConsentRequired bool          `json:"standing_consent_required"`
}

// DevicePairingConfirmResponse mirrors OpenAPI schema DevicePairingClaimEnvelope.
type DevicePairingConfirmResponse struct {
	Data DevicePairingClaimResource `json:"data"`
}
