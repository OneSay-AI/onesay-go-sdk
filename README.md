<picture><source media="(prefers-color-scheme: dark) and (max-width: 600px)" srcset="assets/banner-dark-640.png"><source media="(prefers-color-scheme: light) and (max-width: 600px)" srcset="assets/banner-light-640.png"><source media="(prefers-color-scheme: dark)" srcset="assets/banner-dark-1280.png"><img alt="OneSay Go SDK: realtime voice and Control API for Go services" src="assets/banner-light-1280.png" width="100%"></picture>

# OneSay Go SDK

Add OneSay realtime voice, AI Agent calls, Control API management, RFC 8628 hardware companion pairing, and Standard Webhooks HMAC-SHA256 verification to Go services and workers: deterministic OpenAPI-generated contracts, zero-third-party-dependency core packages, and direct pre-join `TokenSource` composition with unmodified upstream [`github.com/livekit/server-sdk-go/v2`](https://github.com/livekit/server-sdk-go).

**Preview** · Go 1.24+ · Zero third-party core dependencies · [English](README.md) | [简体中文](README.zh-CN.md)

> APIs may change while this SDK is in preview.

## Features

| Capability | Summary |
| --- | --- |
| Zero-dependency core | Root `onesay`, `control`, and `rtc` packages use only the Go standard library (`net/http`, `crypto/hmac`, `crypto/sha256`, `encoding/json`) |
| Strict Client / Server separation | `onesay.Client` strictly rejects `osp_*` server API keys at construction and on every `TokenProvider` call; `onesay.ServerClient` explicitly supports backend `osp_*` credentials |
| LiveKit `TokenSource` composition | `rtc.TokenSource` and `rtc.ConnectWithTokenSource` (plus optional `-tags livekit` `rtc.ConnectToLiveKitRoom`) hand pre-join credentials straight to unmodified `lksdk.ConnectToRoomWithToken` without wrapping or hiding `*lksdk.Room` |
| Pre-join admission modes | Guest call links (`POST /v1/agent-calls/join` with in-memory `rejoin_secret` rotation and `ClearSecrets`), authenticated Room admission (`POST /v1/rtc/connections` with HTTP 202 `:ready-<n>` retry), and device-initiated calls (`POST /v1/devices/{device_id}/agent-calls`) |
| Visitor content consent | Concurrency-safe monotonic `(state, epoch)` `rtc.ConsentStateMachine` and non-intrusive `rtc.ConsentObserver` plus guest grant and withdraw helpers |
| End-to-end encrypted media (optional) | `rtc.MediaKeyController` reads the media keys once before the LiveKit connect (a failure fails the join) and again only on a LiveKit server rotation notice, a Room reconnect, or bounded self-healing; it never polls. With `-tags livekit`, `rtc.LiveKitMediaKeySink` installs the keys into upstream `e2ee.ExternalKeyProvider` key providers and `rtc.WrapMediaKeyRoomCallback` connects the Room events |
| Standard Webhooks verification | Constant-time `hmac.Equal` HMAC-SHA256 verification (`onesay.VerifyWebhookSignature`, `onesay.ParseWebhookEvent`) with dual-secret rotation and configurable replay tolerance |
| Hardware companion pairing | RFC 8628 QR URL parser with Crockford Base32 normalization (`onesay.ParsePairingQRURL`), `LookupDevicePairing`, `ClaimDevicePairing`, and `ListMyDevices` |

## Packages

| Import path | Purpose |
| --- | --- |
| `github.com/OneSay-AI/onesay-go-sdk` (`package onesay`) | `Client`, `ServerClient`, bounded HTTP transport (`1 MiB` Control / `64 KiB` RTC & Guest), `APIError`, canonical JSON & Consent SHA-256 helpers, `Idempotency-Key` validation, RFC 8628 pairing helpers, and Standard Webhooks HMAC-SHA256 verification |
| `github.com/OneSay-AI/onesay-go-sdk/control` (`package control`) | Deterministic OpenAPI-generated operation descriptors, `Environment` (`Production`, `Custom`), served contract protocol digests, canonical error codes, and typed request/response models |
| `github.com/OneSay-AI/onesay-go-sdk/rtc` (`package rtc`) | `TokenSource`, `ConsentStateMachine`, `ConsentObserver`, `MediaKeyController`, `FetchCallEndReason`, `ConnectWithTokenSource`, and optional `-tags livekit` `ConnectToLiveKitRoom`, `LiveKitMediaKeySink` and `WrapMediaKeyRoomCallback` |

## Requirements

- **Go 1.24 or later.** Core packages build and pass `go test -race ./...` using only the Go standard library.
- **Upstream LiveKit Go SDK (optional):** Add [`github.com/livekit/server-sdk-go/v2`](https://github.com/livekit/server-sdk-go) in your application module when connecting to live WebRTC rooms with `-tags livekit` or `rtc.ConnectWithTokenSource`.
- **OneSay account and project.** Defaults to `onesay.Production()` (`https://api.onesay.com`). Pass `onesay.Custom(url)` to target another regional node; realtime SFU endpoints come dynamically from pre-join admission.

## Installation

```bash
go get github.com/OneSay-AI/onesay-go-sdk@v0.2.1
```

When connecting directly to LiveKit WebRTC rooms, also add the unmodified upstream LiveKit Go SDK to your application module:

```bash
go get github.com/livekit/server-sdk-go/v2
```

## Quick start

### Guest AI Agent call with unmodified LiveKit `lksdk.ConnectToRoomWithToken`

```go
package main

import (
	"context"
	"log"
	"time"

	onesay "github.com/OneSay-AI/onesay-go-sdk"
	"github.com/OneSay-AI/onesay-go-sdk/rtc"
	lksdk "github.com/livekit/server-sdk-go/v2"
)

func joinCall(joinSecret string) (*lksdk.Room, error) {
	ts, err := rtc.NewGuestTokenSource(rtc.GuestConfig{
		Environment:    onesay.Production(),
		HasEnvironment: true,
		JoinSecret:     joinSecret,
		DisplayName:    "Visitor",
	})
	if err != nil {
		return nil, err
	}
	defer ts.ClearSecrets()

	// Scope the timeout strictly to OneSay Control HTTP pre-join admission.
	httpCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	mat, err := ts.Fetch(httpCtx)
	cancel()
	if err != nil {
		return nil, err
	}

	// Connect directly with unmodified upstream LiveKit (never wrapped, zero outer timeout race).
	room, err := lksdk.ConnectToRoomWithToken(mat.ServerURL, mat.ParticipantToken, &lksdk.RoomCallback{})
	if err != nil {
		log.Printf("LiveKit connect failed: %v", err)
		return nil, err
	}
	return room, nil
}
```

### Verify inbound Standard Webhooks (HMAC-SHA256)

```go
evt, err := onesay.ParseWebhookEvent(r.Header, rawBody, webhookSigningSecret)
if err != nil {
	http.Error(w, "invalid webhook signature", http.StatusUnauthorized)
	return
}
log.Printf("received event %s (%s)", evt.EventID, evt.EventType)
```

### Hardware companion QR pairing (RFC 8628)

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
if err != nil {
	return err
}
_, err = client.ClaimDevicePairing(ctx, control.DevicePairingConfirmRequest{
	UserCode:      parsed.UserCode,
	WorkspaceMode: "personal_default",
})
```

Key notes:

- **Default environment:** Omitting `WithEnvironment` defaults to `https://api.onesay.com`. Use `onesay.Custom(url)` for another regional node.
- **Credential separation:** Use `onesay.Client` with short-lived bearer tokens in public/companion apps (it rejects `osp_*` keys automatically); use `onesay.ServerClient` exclusively on trusted backend servers with `osp_*` API keys.
- **Server-authoritative JWT expiry:** The SDK never compares RTC JWT `exp` claims against the local wall clock, avoiding false failures under clock skew.
- **Zero post-join renewal:** After connecting to LiveKit, no Control API renewal or local expiry timer runs.

For a complete walkthrough covering backend `ServerClient`, authenticated Room admission, end-to-end encrypted media keys, visitor content consent, and post-disconnect diagnostics, see the [Quickstart](docs/QUICKSTART.md).

## Examples

| Example | Shows |
| --- | --- |
| [`examples/quickstart`](examples/quickstart/README.md) | Zero-dependency runnable quickstart showing `rtc.NewGuestTokenSource`, `rtc.ConnectWithTokenSource`, and `rtc.ConsentStateMachine` |
| [`examples/livekit-room`](examples/livekit-room/README.md) | Full `-tags livekit` program combining `rtc.TokenSource` and `rtc.WrapConsentRoomCallback` directly with unmodified `lksdk.ConnectToRoomWithToken` |

## Documentation

- [Quickstart: AI Agent calls, Control API, and webhooks in Go](docs/QUICKSTART.md)
- [Quickstart example](examples/quickstart/README.md)
- [LiveKit Room example](examples/livekit-room/README.md)
- [OneSay Developer Portal & API Reference](https://developers.onesay.com)
- [Changelog](CHANGELOG.md)

## Security

Assume client code, protocols, and any connection material handled on untrusted hosts can be inspected and reproduced. Client-side checks grant no authority; OneSay enforces all authorization, consent, delegation, and quota checks on the server.

Never embed `osp_*` server API keys in public clients, and never log real credentials or raw webhook secrets.

To report a vulnerability, see [SECURITY.md](SECURITY.md).

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## Contact

- SDK questions: `sdk@onesay.com`
- Security reports: `security@onesay.com` (see [SECURITY.md](SECURITY.md))

## License

OneSay's own source code is licensed under the Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).

Optional third-party packages retain their own licenses (including `github.com/livekit/server-sdk-go/v2`) and are listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
