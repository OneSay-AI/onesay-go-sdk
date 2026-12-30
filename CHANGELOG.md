# Changelog

[English](CHANGELOG.md) | [简体中文](CHANGELOG.zh-CN.md)

## 0.2.2 (preview)

### Changed

- **Generated OpenAPI spec updated for served Contract Protocols 5–11 and `AdmitsRegistryDigest` alignment.** Regenerated `control/generated_spec.go` so `CurrentContractProtocol` is `11` and `ServedContractProtocols()` lists `5` through `11` with their pinned protocol digests. `OperationGetDevice` (`GET /v1/devices/{device_id}`) and `OperationListDevices` (`GET /v1/devices`) change `AdmitsRegistryDigest` from `false` to `true` (allowing callers to send `OneSay-Registry-Digest` to declare Contract Protocol 11 and read `call_setup`/`last_firmware_update`), while device-principal `OperationGetOwnDeviceConfiguration` changes `AdmitsRegistryDigest` to `false`. `SDKContractProtocol` stays `5`, and exported operation (`193`) and error code (`112`) counts are unchanged.
- **`control.DeviceSummary` adds optional `CallSetup` and `LastFirmwareUpdate` fields.** Regenerated `control/generated_models.go` adds `CallSetup` (`call_setup`) and `LastFirmwareUpdate` (`last_firmware_update`) as optional `map[string]json.RawMessage` fields.
- **Quickstart visitor consent example triggers only on the visitor's press.** Updated `docs/QUICKSTART.md` and `docs/QUICKSTART.zh-CN.md` so `GrantVisitorConsent` and `WithdrawVisitorConsent` run only inside press handlers, never retry automatically on failure, and keep consent shown as unconfirmed until the request succeeds.
- **Unchanged:** All hand-written `onesay` and `rtc` Go APIs, `TokenSource`, `ConsentStateMachine`, `MediaKeyController`, and `-tags livekit` bridge are unchanged.

## 0.2.1 (preview)

### Changed

- **E2EE media keys follow LiveKit events; the poller is removed.** `rtc.MediaKeyController` replaces `rtc.E2EEKeyPoller` and its 15 s interval, `Start`/`Stop`, scheduled epoch activation, `Sleep`/`Now` hooks and `DeriveHKDF` option. It reads the media keys once before the LiveKit connect (`Refresh`, which fails the join closed) and again only on a server rotation notice (`OnRotationNotice`, accepted only from the LiveKit server on topic `onesay.e2ee.rotate`; see `rtc.IsServerMediaKeyRotationNotice`), on `OnReconnected`, or for bounded self-healing (`OnEncryptionError`, `OnTrackSubscribed`) with one-shot retries after 1, 2, 4, 8 and 16 s. It never polls and never reads the local clock. With `-tags livekit`, `rtc.LiveKitMediaKeySink` installs the keys into upstream `e2ee.ExternalKeyProvider` key providers (derived with `lksdk.DeriveKeyFromBytes`) and `rtc.WrapMediaKeyRoomCallback` connects `OnDataPacket`, `OnTrackSubscribed`, `OnReconnected` and `OnDisconnected`. `rtc.MediaKeySink` and `rtc.DeriveHKDFSHA256` are unchanged.

### Fixed

- **Generation media keys are installed.** For Contract Protocol 7 and later the service returns `key_model: "generation"` with one `current_key` per participant and no `keys`; the SDK installed nothing from that response and still reported success. `rtc.MediaKeyController` installs each `current_key` (receivers first, then the local sender, then it activates the sender's `key_generation % 16` slot) and fails closed when an entry has no `current_key`, a mismatched `key_index`, an unknown `key_model`, or a duplicate or colliding identity. Contract Protocol 5 and 6 epoch responses keep working.
- **A sender re-key to the same ring slot reaches existing frame encryptors.** Upstream `server-sdk-go` caches a frame encryptor's cipher per key index, so a new sender key at the slot already in use (for example generation 2 and then 18, or sixteen rotations while a track is muted) kept encrypting with the old key, which participants who joined later cannot decrypt. `rtc.LiveKitMediaKeySink` now stores each new sender key at a provider index it has not used before, whose low byte is the ring slot: every `lksdk.NewFrameEncryptor` built on `sink.KeyProvider(...)` encrypts its next frame with the new key, and frames still carry the ring slot as their key id. `KeyProvider(localIdentity).CurrentKeyIndex()` is therefore the ring slot plus a multiple of 256.

## 0.2.0 (preview)

### Changed

- **Device mode defaults to the Agent profile `call`.** `rtc.DefaultDeviceAgentProfile` is now `call`: the Environment's realtime AI Agent and the one Agent profile OneSay offers. The earlier default, `voice.realtime.v1`, is not an Agent profile, so no Agent joined those calls. The service refuses any other profile with 404 `resource_not_found` (`details.resource` is `agent_profile`) before it creates anything.
- **Generated OpenAPI spec and models updated for Contract Protocols 5–8.** Regenerated `control/generated_spec.go` and `control/generated_models.go` with served Contract Protocols `[]int{5, 6, 7, 8}`, `getRTCMediaKeys` protocol declaration support, published Agent Profile error codes and grants, and generation-based `RTCMediaKeysResource` (`KeyModel`, `CurrentKey`, pointer-typed optional `ExpiresAt` and `PublicationID`) DTO updates.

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
