# LiveKit Room example (`github.com/livekit/server-sdk-go/v2`)

Demonstrates direct Model-2 composition between OneSay pre-join admission (`rtc.TokenSource`) and an unmodified upstream LiveKit Room (`lksdk.ConnectToRoomWithToken`) plus non-intrusive monotonic visitor consent observation (`rtc.ConsentObserver` + `rtc.WrapConsentRoomCallback`).

## Build and run

In an application module that requires `github.com/livekit/server-sdk-go/v2` alongside `github.com/OneSay-AI/onesay-go-sdk`:

```bash
go get github.com/OneSay-AI/onesay-go-sdk
go get github.com/livekit/server-sdk-go/v2

export ONESAY_JOIN_SECRET="<43-char-join-secret>"
go run -tags livekit ./examples/livekit-room
```

Key architectural invariants preserved in this example:

- **Zero room wrapping:** `room` is the genuine `*lksdk.Room` returned directly by `lksdk.ConnectToRoomWithToken`.
- **Zero outer WebRTC timeouts:** `context.WithTimeout` applies strictly to `ts.Fetch(httpCtx)` and is cancelled before `lksdk.ConnectToRoomWithToken`.
- **Zero reconnect teardown:** `OnReconnecting` logs state transitions without tearing down subscriptions or listeners.
- **Zero post-join renewal:** After `room` connects, no Control API renewal or expiry timer runs; `ts.ClearSecrets()` zeroizes in-memory seat secrets on exit.
