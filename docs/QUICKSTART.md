# Quickstart: AI Agent calls, Control API, and webhooks in Go

[English](QUICKSTART.md) | [简体中文](QUICKSTART.zh-CN.md)

Use the OneSay Go SDK (`github.com/OneSay-AI/onesay-go-sdk`) to call OneSay Control APIs from Go backends or companion clients, connect unmodified upstream LiveKit rooms (`github.com/livekit/server-sdk-go/v2`), track visitor content consent, poll optional E2EE media keys, pair RFC 8628 hardware devices, and verify inbound Standard Webhooks.

## Prerequisites

- **Go 1.24 or later.** Core packages depend solely on the Go standard library.
- A OneSay account and project. Defaults to `onesay.Production()` (`https://api.onesay.com`); pass `onesay.Custom(url)` to target another regional node.
- For guest AI Agent calls: a 43-character URL-safe `join_secret`.
- For backend Control API calls: an `osp_*` API key via `onesay.ServerClient` (never embedded in public clients).
- For companion/client calls: a short-lived user or device bearer token via `onesay.Client`.

## 1. Install the module

```bash
go get github.com/OneSay-AI/onesay-go-sdk@v0.2.0
```

To connect directly to LiveKit WebRTC rooms, also add the unmodified upstream LiveKit Go SDK:

```bash
go get github.com/livekit/server-sdk-go/v2
```

## 2. Join a guest AI Agent call with LiveKit

```go
ts, err := rtc.NewGuestTokenSource(rtc.GuestConfig{
	Environment:    onesay.Production(),
	HasEnvironment: true,
	JoinSecret:     joinSecret,
	DisplayName:    "Visitor",
})
if err != nil {
	return err
}
defer ts.ClearSecrets()

consentSM := rtc.NewConsentStateMachine()
observer := rtc.NewConsentObserver(consentSM, ts)

// Apply timeout strictly to Control HTTP admission, never around LiveKit WebRTC connect.
httpCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
mat, err := ts.Fetch(httpCtx)
cancel()
if err != nil {
	return err
}
consentSM.ApplyJWT(mat.ParticipantToken)

room, err := lksdk.ConnectToRoomWithToken(mat.ServerURL, mat.ParticipantToken, &lksdk.RoomCallback{})
if err != nil {
	return err
}
defer room.Disconnect()
_ = observer
```

If you build with `-tags livekit`, you can also call `rtc.ConnectToLiveKitRoom` and `rtc.WrapConsentRoomCallback` directly.

## 3. Authenticated Room admission (with HTTP 202 retry)

```go
srvClient, err := onesay.NewServerClient(
	onesay.WithServerEnvironment(onesay.Production()),
	onesay.WithServerAPIKey(os.Getenv("ONESAY_API_KEY")),
)
if err != nil {
	return err
}

ts, err := rtc.NewAuthenticatedTokenSource(rtc.AuthenticatedConfig{
	Control:      srvClient,
	RoomID:       roomID,
	AppSessionID: appSessionID,
})
if err != nil {
	return err
}
defer ts.ClearSecrets()

mat, err := ts.Fetch(ctx)
```

`rtc.TokenSource` automatically polls HTTP `202` room-preparation responses with bounded `:ready-<n>` idempotency keys (clamped to 5 s per wait).

## 4. Observe visitor consent and end calls cleanly

```go
unsub := consentSM.Subscribe(true, func(snap rtc.ConsentSnapshot) {
	log.Printf("consent=%s epoch=%d", snap.State, snap.Epoch)
})
defer unsub()

_, err = observer.GrantVisitorConsent(ctx, "v1")
_, err = observer.WithdrawVisitorConsent(ctx)
```

After `room.Disconnect()`, optionally query OneSay's authoritative termination reason:

```go
diag, err := rtc.FetchCallEndReason(ctx, srvClient, rtc.CallEndDiagnosisRequest{
	ConnectionID: ts.LastAdmission().ConnectionID,
})
log.Printf("state=%s end_reason=%s", diag.State, diag.EndReason)
```

Then invoke `ts.ClearSecrets()` to zeroize in-memory seat secrets and allocate a fresh `rtc.TokenSource` for the next call.

## 5. Verify inbound Standard Webhooks (HMAC-SHA256)

Always verify signatures over the unmodified raw request body bytes using constant-time `hmac.Equal`:

```go
rawBody, err := io.ReadAll(io.LimitReader(r.Body, onesay.ControlMaxResponseBytes))
if err != nil {
	http.Error(w, "bad body", http.StatusBadRequest)
	return
}

evt, err := onesay.ParseWebhookEvent(
	r.Header,
	rawBody,
	os.Getenv("ONESAY_WEBHOOK_SECRET"),
	onesay.WebhookVerifyOptions{Tolerance: 5 * time.Minute},
)
if err != nil {
	http.Error(w, "invalid signature", http.StatusUnauthorized)
	return
}
log.Printf("verified event %s type=%s", evt.EventID, evt.EventType)
```

During 24-hour secret rotation overlap windows, call `onesay.VerifyWebhookSignatureMulti` with both active secrets.

## 6. Hardware companion QR pairing (RFC 8628)

```go
parsed, err := onesay.ParsePairingQRURL(scannedURL)
if err != nil {
	return err
}

client, err := onesay.NewClient(
	onesay.WithTokenProvider(fetchShortLivedUserToken),
)
if err != nil {
	return err
}

_, err = client.LookupDevicePairing(ctx, parsed.UserCode)
_, err = client.ClaimDevicePairing(ctx, control.DevicePairingConfirmRequest{
	UserCode:      parsed.UserCode,
	WorkspaceMode: "personal_default",
})
devices, err := client.ListMyDevices(ctx, false)
```

## Troubleshooting

| Error / symptom | Meaning and action |
| --- | --- |
| `sdk.forbidden_server_credential` | An `osp_*` server key was passed to `onesay.Client` — pass a short-lived user/device token to `Client`, or use `onesay.ServerClient` on trusted backend services |
| `sdk.response_too_large` | Response exceeded the bounded byte cap (`1 MiB` Control / `64 KiB` RTC & Guest) |
| `sdk.webhook_timestamp_out_of_range` | Inbound `webhook-timestamp` skew exceeded `Tolerance` — check host NTP sync or reject replayed deliveries |
| `pairing_code_invalid` (400) or `pairing_session_expired` (410) | The 6-character Crockford Base32 pairing code is malformed or expired — restart pairing on the device |
| `sdk.request_cancelled` after `ClearSecrets()` | Expected — create a fresh `rtc.TokenSource` for each new call |

## Next

- [Zero-dependency quickstart example](../examples/quickstart/README.md)
- [LiveKit Room example](../examples/livekit-room/README.md)
- [OneSay Developer Portal & API Reference](https://developers.onesay.com)
- [OneSay Swift SDK](https://github.com/OneSay-AI/onesay-swift-sdk)
- [OneSay Android SDK](https://github.com/OneSay-AI/onesay-android-sdk)
