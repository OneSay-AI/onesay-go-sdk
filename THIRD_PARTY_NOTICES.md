# Third-party notices

This SDK's own source is licensed under Apache-2.0; see `LICENSE`. Its core Go module (`github.com/OneSay-AI/onesay-go-sdk`) depends solely on the Go standard library and vendors zero third-party source code.

When opting into the `-tags livekit` Room bridge (`rtc/livekit_sdk_bridge.go`) or running `examples/livekit-room`, Go resolves the upstream package below under its own license. Applications that link or distribute it must retain its notices.

| Package | Version | License | Source |
| --- | --- | --- | --- |
| `github.com/livekit/server-sdk-go/v2` (optional `-tags livekit` bridge & example) | >= 2.0.0 | Apache-2.0 | https://github.com/livekit/server-sdk-go |

`github.com/livekit/server-sdk-go/v2` brings in its own transitive dependencies resolved according to its upstream `go.mod`. Read the upstream repository's `LICENSE` and `NOTICE` files for full transitive license terms.
