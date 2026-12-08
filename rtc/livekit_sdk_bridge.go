//go:build livekit

package rtc

import (
	"context"

	lksdk "github.com/livekit/server-sdk-go/v2"
)

// ConnectToLiveKitRoom fetches pre-join OneSay admission material from ts (using ctx strictly
// for Control HTTP) and connects directly to an unmodified upstream *lksdk.Room via
// lksdk.ConnectToRoomWithToken. The returned *lksdk.Room is never wrapped or hidden.
func ConnectToLiveKitRoom(
	ctx context.Context,
	ts *TokenSource,
	cb *lksdk.RoomCallback,
	participantNameOverride ...string,
) (*lksdk.Room, TokenResponse, error) {
	return ConnectWithTokenSource(
		ctx,
		ts,
		func(serverURL, participantToken string) (*lksdk.Room, error) {
			return lksdk.ConnectToRoomWithToken(serverURL, participantToken, cb)
		},
		participantNameOverride...,
	)
}

// WrapConsentRoomCallback returns an *lksdk.RoomCallback that preserves all caller hooks
// while forwarding local participant attribute updates and reconnect completions to observer.
// OnReconnecting is left completely intact (never tearing down subscriptions or listeners).
func WrapConsentRoomCallback(
	base *lksdk.RoomCallback,
	observer *ConsentObserver,
	roomAccessor func() *lksdk.Room,
) *lksdk.RoomCallback {
	cb := &lksdk.RoomCallback{}
	if base != nil {
		*cb = *base
	}
	if observer == nil {
		return cb
	}

	origAttrChanged := cb.ParticipantCallback.OnAttributesChanged
	cb.ParticipantCallback.OnAttributesChanged = func(changed map[string]string, p lksdk.Participant) {
		if roomAccessor != nil && p != nil {
			if room := roomAccessor(); room != nil && room.LocalParticipant != nil {
				observer.OnParticipantAttributesChanged(
					p.Identity(),
					room.LocalParticipant.Identity(),
					p.Attributes(),
					changed,
				)
			}
		}
		if origAttrChanged != nil {
			origAttrChanged(changed, p)
		}
	}

	origReconnected := cb.OnReconnected
	cb.OnReconnected = func() {
		if roomAccessor != nil {
			if room := roomAccessor(); room != nil && room.LocalParticipant != nil {
				observer.OnReconnected(room.LocalParticipant.Attributes())
			}
		}
		if origReconnected != nil {
			origReconnected()
		}
	}

	return cb
}
