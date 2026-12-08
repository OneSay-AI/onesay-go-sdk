# Changelog

[English](CHANGELOG.md) | [简体中文](CHANGELOG.zh-CN.md)

## 0.1.0 (preview)

The initial preview release of OneSay Go SDK (`github.com/OneSay-AI/onesay-go-sdk`). APIs may change during 0.x.

### Added

- **`control` (`github.com/OneSay-AI/onesay-go-sdk/control`):** Deterministic OpenAPI-generated operation descriptors, `Environment` (`Production`, `Custom`, `MustCustom`), served contract protocol registry digests, canonical error codes, and typed JSON models with defensive copy accessors.
- **`onesay` (`github.com/OneSay-AI/onesay-go-sdk`):** Concurrency-safe `Client` (rejecting `osp_*` keys at construction and on every `TokenProvider` call) and backend `ServerClient`, bounded HTTP transport (`1 MiB` Control / `64 KiB` RTC & Guest, redirect refusal), structured `*APIError`, deterministic canonical JSON and Consent SHA-256 digest helpers, RFC 8628 hardware companion QR pairing helpers, and Standard Webhooks HMAC-SHA256 verification with dual-secret rotation and configurable replay tolerance.
- **`rtc` (`github.com/OneSay-AI/onesay-go-sdk/rtc`):** Concurrency-safe `TokenSource` (Guest with in-memory `rejoin_secret` rotation and `ClearSecrets`, Authenticated with HTTP 202 `:ready-<n>` retry, and Device with zero `OneSay-Registry-Digest`), monotonic `(state, epoch)` `ConsentStateMachine` and `ConsentObserver`, opt-in 15 s `E2EEKeyPoller` with built-in RFC 5869 `DeriveHKDFSHA256`, `FetchCallEndReason`, `ConnectWithTokenSource`, and optional `-tags livekit` direct `github.com/livekit/server-sdk-go/v2` bridge (`ConnectToLiveKitRoom`, `WrapConsentRoomCallback`).
- **Examples:** Runnable zero-dependency `examples/quickstart` and `-tags livekit` `examples/livekit-room` demonstrating direct composition with unmodified `lksdk.ConnectToRoomWithToken`.

### Known limits

- The optional `-tags livekit` bridge (`rtc/livekit_sdk_bridge.go`) and `examples/livekit-room` require adding `github.com/livekit/server-sdk-go/v2` to the consuming application's `go.mod`.
- Legacy non-LiveKit Task WebSocket binary dictation is intentionally excluded from this module.
