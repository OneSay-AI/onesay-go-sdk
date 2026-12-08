package rtc

import (
	"context"

	onesay "github.com/OneSay-AI/onesay-go-sdk"
)

// CallEndDiagnosis holds OneSay business termination diagnostics fetched AFTER
// an upstream LiveKit Room disconnects (for example, budget_exceeded, consent_revoked,
// or delegation_revoked).
type CallEndDiagnosis struct {
	ConnectionID string
	RoomID       string
	State        string
	EndReason    string
	RevokedAt    string
}

// CallEndDiagnosisRequest specifies which ended connection or device call to inspect.
type CallEndDiagnosisRequest struct {
	ConnectionID string
	DeviceID     string
	RoomID       string
}

// FetchCallEndReason queries OneSay Control API AFTER stock LiveKit Room disconnects
// to retrieve OneSay's authoritative business termination reason.
// Call this only after Disconnect — never poll it while the room is active.
func FetchCallEndReason(ctx context.Context, api ControlAPI, req CallEndDiagnosisRequest) (CallEndDiagnosis, error) {
	if api == nil {
		return CallEndDiagnosis{}, onesay.NewInvalidInputError("control API client must not be nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	if req.DeviceID != "" {
		resp, err := api.GetDeviceAgentCall(ctx, req.DeviceID)
		if err != nil {
			return CallEndDiagnosis{}, err
		}
		if len(resp.Data) == 0 {
			return CallEndDiagnosis{RoomID: req.RoomID}, nil
		}
		chosen := resp.Data[0]
		if req.RoomID != "" {
			matched := false
			for _, item := range resp.Data {
				if item.RoomID == req.RoomID {
					chosen = item
					matched = true
					break
				}
			}
			if !matched {
				return CallEndDiagnosis{RoomID: req.RoomID}, nil
			}
		}
		diag := CallEndDiagnosis{
			RoomID: chosen.RoomID,
			State:  chosen.State,
		}
		if chosen.EndReason != nil {
			diag.EndReason = *chosen.EndReason
		}
		return diag, nil
	}

	if req.ConnectionID != "" {
		resp, err := api.GetRTCConnection(ctx, req.ConnectionID)
		if err != nil {
			return CallEndDiagnosis{}, err
		}
		res := resp.Data
		diag := CallEndDiagnosis{
			ConnectionID: res.ConnectionID,
			RoomID:       res.RoomID,
			State:        res.State,
		}
		if res.RevokedAt != nil {
			diag.RevokedAt = *res.RevokedAt
			diag.EndReason = "revoked"
		}
		return diag, nil
	}

	return CallEndDiagnosis{}, onesay.NewInvalidInputError("either DeviceID or ConnectionID must be provided to FetchCallEndReason")
}
