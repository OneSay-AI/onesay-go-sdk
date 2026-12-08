//go:build livekit

// Command livekit-room demonstrates connecting an unmodified upstream LiveKit Go SDK Room
// (github.com/livekit/server-sdk-go/v2) directly to a OneSay AI Agent call via rtc.TokenSource
// and rtc.ConsentObserver, with zero media wrapping and zero outer WebRTC connect timeouts.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	onesay "github.com/OneSay-AI/onesay-go-sdk"
	"github.com/OneSay-AI/onesay-go-sdk/rtc"
	lksdk "github.com/livekit/server-sdk-go/v2"
)

func main() {
	env := onesay.Production()
	if customURL := os.Getenv("ONESAY_BASE_URL"); customURL != "" {
		var err error
		env, err = onesay.Custom(customURL)
		if err != nil {
			log.Fatalf("invalid ONESAY_BASE_URL: %v", err)
		}
	}

	joinSecret := os.Getenv("ONESAY_JOIN_SECRET")
	if joinSecret == "" {
		log.Fatal("set ONESAY_JOIN_SECRET to a 43-character URL-safe Agent Call Link join secret")
	}

	ts, err := rtc.NewGuestTokenSource(rtc.GuestConfig{
		Environment:    env,
		HasEnvironment: true,
		JoinSecret:     joinSecret,
		DisplayName:    "OneSay Go LiveKit Participant",
	})
	if err != nil {
		log.Fatalf("create guest token source: %v", err)
	}
	defer ts.ClearSecrets()

	consentSM := rtc.NewConsentStateMachine()
	unsubscribe := consentSM.Subscribe(true, func(snap rtc.ConsentSnapshot) {
		fmt.Printf("visitor consent updated: state=%s epoch=%d\n", snap.State, snap.Epoch)
	})
	defer unsubscribe()

	observer := rtc.NewConsentObserver(consentSM, ts)
	var liveRoom atomic.Pointer[lksdk.Room]

	baseCallback := &lksdk.RoomCallback{
		OnReconnecting: func() {
			log.Println("LiveKit room reconnecting (keeping all subscriptions and handlers intact)")
		},
		OnDisconnected: func() {
			log.Println("LiveKit room disconnected")
		},
	}
	roomCallback := rtc.WrapConsentRoomCallback(baseCallback, observer, func() *lksdk.Room {
		return liveRoom.Load()
	})

	// Scope the timeout strictly to OneSay Control HTTP pre-join admission.
	// Never race lksdk.ConnectToRoomWithToken against an outer timeout.
	httpCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	mat, err := ts.Fetch(httpCtx)
	cancel()
	if err != nil {
		log.Fatalf("pre-join admission failed: %v", err)
	}
	consentSM.ApplyJWT(mat.ParticipantToken)

	room, err := lksdk.ConnectToRoomWithToken(mat.ServerURL, mat.ParticipantToken, roomCallback)
	if err != nil {
		log.Fatalf("LiveKit connect failed: %v", err)
	}
	liveRoom.Store(room)
	defer room.Disconnect()

	localIdentity := ""
	if room.LocalParticipant != nil {
		observer.OnConnected(room.LocalParticipant.Attributes())
		localIdentity = room.LocalParticipant.Identity()
	}
	fmt.Printf("Connected to LiveKit room %s (local identity=%s)\n", room.Name(), localIdentity)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh
}
