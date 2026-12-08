# Contributing

[English](CONTRIBUTING.md) | [简体中文](CONTRIBUTING.zh-CN.md)

Issues are welcome. During the preview:

- **Issues:** include the steps to reproduce, the SDK version, your Go version and target OS/architecture, and the `APIError` code and `RequestID`.
- **Pull requests to the SDK core are not merged during 0.x.** Describe the problem or need in an issue; OneSay implements it and ships it in a later release.
- **Keep upstream LiveKit unmodified.** `rtc` composes stock `github.com/livekit/server-sdk-go/v2` directly without wrapping `*lksdk.Room` and without outer connect timeouts or reconnect teardown.
- **Keep core packages zero-dependency.** Root `onesay`, `control`, and default `rtc` packages use only the Go standard library.
- **Sign your commits.** Any contribution must carry the Developer Certificate of Origin, with `git commit -s`, stating that you have the right to submit it. Contributions are under the Apache License 2.0.
- **Never attach credentials or tokens** to an issue or a log. Report a security problem privately, as [SECURITY.md](SECURITY.md) says.
