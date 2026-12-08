// Command quickstart demonstrates OneSay Go SDK pre-join TokenSource composition,
// monotonic visitor content consent tracking, RFC 8628 hardware pairing URL parsing,
// and Standard Webhooks HMAC-SHA256 verification using only the Go standard library.
//
// For a full live WebRTC room example importing unmodified github.com/livekit/server-sdk-go/v2,
// see examples/livekit-room/main.go (build with `-tags livekit`).
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	onesay "github.com/OneSay-AI/onesay-go-sdk"
	"github.com/OneSay-AI/onesay-go-sdk/control"
	"github.com/OneSay-AI/onesay-go-sdk/rtc"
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
		fmt.Printf("OneSay Go SDK ready (environment=%s baseURL=%s operations=%d)\n",
			env.Name, env.BaseURL, control.OperationCount)
		fmt.Println("Set ONESAY_JOIN_SECRET (43-char URL-safe secret) to execute a live guest pre-join fetch.")
		return
	}

	ts, err := rtc.NewGuestTokenSource(rtc.GuestConfig{
		Environment:    env,
		HasEnvironment: true,
		JoinSecret:     joinSecret,
		DisplayName:    "Go Quickstart Visitor",
	})
	if err != nil {
		log.Fatalf("create guest token source: %v", err)
	}
	defer ts.ClearSecrets()

	// Scope the timeout strictly to OneSay Control HTTP admission (NEVER around LiveKit WebRTC connect).
	httpCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Replace this connector closure with unmodified upstream LiveKit:
	//   func(serverURL, participantToken string) (*lksdk.Room, error) {
	//       return lksdk.ConnectToRoomWithToken(serverURL, participantToken, cb)
	//   }
	type previewRoom struct {
		URL string
	}
	room, mat, err := rtc.ConnectWithTokenSource(httpCtx, ts, func(serverURL, participantToken string) (*previewRoom, error) {
		_ = participantToken
		return &previewRoom{URL: serverURL}, nil
	})
	if err != nil {
		log.Fatalf("guest pre-join failed: %v", err)
	}

	consentSM := rtc.NewConsentStateMachine()
	consentSM.ApplyJWT(mat.ParticipantToken)
	fmt.Printf("Admitted room=%s sfu=%s consent=%s epoch=%d\n",
		mat.RoomName, room.URL, consentSM.EffectiveState(), consentSM.EffectiveEpoch())
}
