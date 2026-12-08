# Quickstart example

Minimal runnable Go program demonstrating pre-join `rtc.TokenSource` composition, `rtc.ConnectWithTokenSource`, and `rtc.ConsentStateMachine` with zero third-party dependencies.

## Run

```bash
go run ./examples/quickstart
```

To execute a live pre-join guest admission against OneSay Production (`https://api.onesay.com`) or a custom regional endpoint:

```bash
export ONESAY_JOIN_SECRET="<43-char-join-secret>"
# Optional: target a custom regional Control API endpoint
# export ONESAY_BASE_URL="https://api.onesay.com"
go run ./examples/quickstart
```

For connecting directly to a live WebRTC Room with unmodified [`github.com/livekit/server-sdk-go/v2`](https://github.com/livekit/server-sdk-go), see [`../livekit-room`](../livekit-room/README.md).
