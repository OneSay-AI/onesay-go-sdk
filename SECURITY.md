# Security

## Reporting a vulnerability

Report it privately to `security@onesay.com`. Please do not open a public issue.

Include the SDK version, your Go version and target OS, the steps to reproduce, and the impact. Do not send API keys, webhook secrets, join secrets, or access tokens. OneSay acknowledges receipt within 3 working days.

## Supported versions

During the preview, security fixes go to the latest published version only.

| Version | Security fixes |
| --- | --- |
| Latest published version | Yes |
| Earlier versions | No |

## What this SDK assumes

- **Server keys belong only on trusted backends.** Use `onesay.ServerClient` exclusively inside trusted server processes for `osp_*` API keys. Public, CLI, or companion binaries must use `onesay.Client` with short-lived bearer tokens (which automatically rejects `osp_*` prefixes).
- **Server-side authority.** Client-side validation grants no privilege; OneSay enforces all authorization, consent, delegation, and quota checks on the server.
- **Zeroize call secrets on hangup.** Call `ts.ClearSecrets()` when a call ends and allocate a fresh `rtc.TokenSource` for the next call.
- **Verify webhooks on raw body bytes.** Always call `onesay.VerifyWebhookRequest` or `onesay.ParseWebhookEvent` over the unmodified raw HTTP request body before JSON decoding, and de-duplicate deliveries by `webhook-id`.
- **Treat logs with care.** Do not log `osp_*` keys, bearer tokens, join secrets, rejoin secrets, webhook signing secrets, or raw connection material.

## Dependencies

Core packages (`onesay`, `control`, and default `rtc`) depend solely on the Go standard library. When opting into `-tags livekit`, your application module resolves `github.com/livekit/server-sdk-go/v2` as listed in `THIRD_PARTY_NOTICES.md`. Your application's `go.sum` records exact checksums for resolved dependencies.

## Your responsibilities

Secret management for `osp_*` API keys and `whsec_*` webhook secrets, TLS configuration for custom endpoints, user authentication, and application data retention are yours.
