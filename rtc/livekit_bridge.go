package rtc

import (
	"context"

	onesay "github.com/OneSay-AI/onesay-go-sdk"
)

// LiveKitRoomConnector connects to an unmodified upstream LiveKit Room using the
// pre-join serverURL and participantToken fetched by TokenSource.
//
// With github.com/livekit/server-sdk-go/v2, callers pass:
//
//	func(serverURL, participantToken string) (*lksdk.Room, error) {
//	    return lksdk.ConnectToRoomWithToken(serverURL, participantToken, roomCallback)
//	}
type LiveKitRoomConnector[R any] func(serverURL, participantToken string) (R, error)

// ConnectWithTokenSource fetches fresh pre-join admission credentials from ts using ctx
// (strictly scoping ctx to the OneSay Control HTTP request) and then invokes connect directly
// without wrapping the returned LiveKit Room or racing connect with an outer timeout.
func ConnectWithTokenSource[R any](
	ctx context.Context,
	ts *TokenSource,
	connect LiveKitRoomConnector[R],
	participantNameOverride ...string,
) (R, TokenResponse, error) {
	var zero R
	if ts == nil {
		return zero, TokenResponse{}, onesay.NewInvalidInputError("token source must not be nil")
	}
	if connect == nil {
		return zero, TokenResponse{}, onesay.NewInvalidInputError("LiveKit room connector must not be nil")
	}

	mat, err := ts.Fetch(ctx, participantNameOverride...)
	if err != nil {
		return zero, TokenResponse{}, err
	}

	room, err := connect(mat.ServerURL, mat.ParticipantToken)
	if err != nil {
		return zero, mat, err
	}
	return room, mat, nil
}
