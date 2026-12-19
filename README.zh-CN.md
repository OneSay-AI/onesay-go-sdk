<picture><source media="(prefers-color-scheme: dark) and (max-width: 600px)" srcset="assets/banner-dark-640.png"><source media="(prefers-color-scheme: light) and (max-width: 600px)" srcset="assets/banner-light-640.png"><source media="(prefers-color-scheme: dark)" srcset="assets/banner-dark-1280.png"><img alt="OneSay Go SDK：面向Go服务的实时语音与中枢API" src="assets/banner-light-1280.png" width="100%"></picture>

# OneSay Go SDK

为Go服务与后台任务接入OneSay实时语音、AI Agent通话、中枢API管理、RFC 8628硬件伴侣配对与Standard Webhooks HMAC-SHA256验签：基于OpenAPI确定性生成契约模型、零第三方依赖核心模块，并直接与未修改上游[`github.com/livekit/server-sdk-go/v2`](https://github.com/livekit/server-sdk-go)组合使用。

**预览版** · Go 1.24+ · 核心模块零第三方依赖 · [English](README.md) | [简体中文](README.zh-CN.md)

> 预览期间API可能变化。

## 功能

| 能力 | 说明 |
| --- | --- |
| 零第三方依赖核心 | 根包`onesay`、`control`与`rtc`核心包仅依赖Go标准库（`net/http`、`crypto/hmac`、`crypto/sha256`、`encoding/json`） |
| 严格的客户端/服务端凭据隔离 | `onesay.Client`在构造时与每次`TokenProvider`调用时均强制拒绝`osp_*`服务端密钥；`onesay.ServerClient`专用于受信任后端携带`osp_*`密钥调用 |
| LiveKit `TokenSource`组合 | `rtc.TokenSource`与`rtc.ConnectWithTokenSource`（及可选`-tags livekit`下的`rtc.ConnectToLiveKitRoom`）将加入前凭据直接传入未修改上游`lksdk.ConnectToRoomWithToken`，不封装也不隐藏`*lksdk.Room` |
| 三种加入前准入模式 | 支持访客通话链接（`POST /v1/agent-calls/join`，内置内存态`rejoin_secret`轮换与`ClearSecrets`清零）、已认证房间准入（`POST /v1/rtc/connections`，内置HTTP 202 `:ready-<n>`重试）以及设备发起通话（`POST /v1/devices/{device_id}/agent-calls`） |
| 访客内容同意 | 并发安全的单调`(state, epoch)`状态机`rtc.ConsentStateMachine`、非侵入式`rtc.ConsentObserver`以及访客授予/撤回接口 |
| 端到端加密媒体（可选） | `rtc.MediaKeyController`在连接LiveKit房间前读取一次媒体密钥（读取失败则不加入），之后只在LiveKit服务端发来轮换通知、房间重连或有限次自愈时重新读取，从不轮询。使用`-tags livekit`时，`rtc.LiveKitMediaKeySink`把密钥装入上游`e2ee.ExternalKeyProvider`密钥提供器，`rtc.WrapMediaKeyRoomCallback`负责接入房间事件 |
| Standard Webhooks验签 | 基于恒定时间`hmac.Equal`的HMAC-SHA256验签（`onesay.VerifyWebhookSignature`、`onesay.ParseWebhookEvent`），支持双密钥轮换重叠与可配置时间防重放窗口 |
| 硬件伴侣配对 | 提供RFC 8628二维码URL解析与Crockford Base32规范化（`onesay.ParsePairingQRURL`），支持`LookupDevicePairing`、`ClaimDevicePairing`与`ListMyDevices` |

## 包结构

| 导入路径 | 职责 |
| --- | --- |
| `github.com/OneSay-AI/onesay-go-sdk`（`package onesay`） | `Client`、`ServerClient`、有界HTTP传输（中枢`1 MiB` / RTC与访客`64 KiB`）、`APIError`、规范JSON与同意SHA-256工具、`Idempotency-Key`校验、RFC 8628配对工具及Standard Webhooks验签 |
| `github.com/OneSay-AI/onesay-go-sdk/control`（`package control`） | 确定性OpenAPI生成的操作描述、`Environment`（`Production`、`Custom`）、协议摘要常量、标准错误码与强类型请求/响应结构体 |
| `github.com/OneSay-AI/onesay-go-sdk/rtc`（`package rtc`） | `TokenSource`、`ConsentStateMachine`、`ConsentObserver`、`MediaKeyController`、`FetchCallEndReason`、`ConnectWithTokenSource`，以及可选`-tags livekit`下的`ConnectToLiveKitRoom`、`LiveKitMediaKeySink`与`WrapMediaKeyRoomCallback` |

## 环境要求

- **Go 1.24或更高版本。** 核心包仅使用标准库即可编译并通过`go test -race ./...`。
- **上游LiveKit Go SDK（可选）：** 当通过`-tags livekit`或`rtc.ConnectWithTokenSource`接入实时WebRTC房间时，在应用模块中引入未修改的[`github.com/livekit/server-sdk-go/v2`](https://github.com/livekit/server-sdk-go)。
- **OneSay账号和项目。** 默认连接`onesay.Production()`（`https://api.onesay.com`）。如需连接其他地域节点，请传入`onesay.Custom(url)`；实时SFU地址由加入前准入响应动态下发。

## 安装

```bash
go get github.com/OneSay-AI/onesay-go-sdk@v0.2.1
```

如需直接接入LiveKit WebRTC房间，请在你的应用模块中同时安装未修改的上游LiveKit Go SDK：

```bash
go get github.com/livekit/server-sdk-go/v2
```

## 快速入门

### 使用未修改上游LiveKit `lksdk.ConnectToRoomWithToken`加入访客AI Agent通话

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

	// 超时仅作用于OneSay中枢HTTP加入前准入请求，绝不包裹WebRTC连接。
	httpCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	mat, err := ts.Fetch(httpCtx)
	cancel()
	if err != nil {
		return nil, err
	}

	// 直接调用未修改上游LiveKit（不封装*lksdk.Room，不对外层建连套超时赛跑）。
	room, err := lksdk.ConnectToRoomWithToken(mat.ServerURL, mat.ParticipantToken, &lksdk.RoomCallback{})
	if err != nil {
		log.Printf("LiveKit connect failed: %v", err)
		return nil, err
	}
	return room, nil
}
```

### 校验入站Standard Webhooks（HMAC-SHA256）

```go
evt, err := onesay.ParseWebhookEvent(r.Header, rawBody, webhookSigningSecret)
if err != nil {
	http.Error(w, "invalid webhook signature", http.StatusUnauthorized)
	return
}
log.Printf("received event %s (%s)", evt.EventID, evt.EventType)
```

### 硬件伴侣二维码配对（RFC 8628）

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

关键说明：

- **默认环境：** 省略`WithEnvironment`默认连接`https://api.onesay.com`。连接其他地域节点时传入`onesay.Custom(url)`。
- **凭据隔离：** 公开客户端或伴侣应用使用`onesay.Client`配短期Bearer令牌（自动拒绝`osp_*`密钥）；受信任后端服务使用`onesay.ServerClient`配`osp_*` API密钥。
- **服务端权威校验JWT过期：** SDK不在本地拿本机时钟校验RTC JWT `exp`，避免时钟偏差误拒。
- **入房后零续期：** 加入LiveKit房间后不发起中枢续期调用，也不设本地过期定时器。

包含后端`ServerClient`、已认证房间准入、端到端加密媒体密钥、访客内容同意与断线诊断的完整步骤请阅读[快速入门](docs/QUICKSTART.zh-CN.md)。

## 示例

| 示例 | 说明 |
| --- | --- |
| [`examples/quickstart`](examples/quickstart/README.md) | 零第三方依赖的可运行示例，演示`rtc.NewGuestTokenSource`、`rtc.ConnectWithTokenSource`与`rtc.ConsentStateMachine` |
| [`examples/livekit-room`](examples/livekit-room/README.md) | 完整的`-tags livekit`示例，演示`rtc.TokenSource`与`rtc.WrapConsentRoomCallback`直接组合未修改上游`lksdk.ConnectToRoomWithToken` |

## 文档

- [快速入门：在Go中接入AI Agent通话、中枢API与Webhook验签](docs/QUICKSTART.zh-CN.md)
- [零依赖快速示例（英文）](examples/quickstart/README.md)
- [LiveKit Room示例（英文）](examples/livekit-room/README.md)
- [OneSay开发者文档与API参考](https://developers.onesay.com/zh-CN/)
- [更新日志](CHANGELOG.zh-CN.md)

## 安全

请假定客户端代码、协议及不受信任宿主上处理的连接材料均可被观察和复现。客户端内的检查不授予任何权限，所有鉴权、用户同意、委托与额度检查均由OneSay服务端统一执行。

切勿在公开客户端嵌入`osp_*`服务端API密钥，也不要在日志中输出真实凭据或Webhook签名密钥。

报告安全漏洞请见[SECURITY.zh-CN.md](SECURITY.zh-CN.md)。

## 参与贡献

请见[CONTRIBUTING.zh-CN.md](CONTRIBUTING.zh-CN.md)。

## 联系方式

- SDK咨询：`sdk@onesay.com`
- 安全报告：`security@onesay.com`（见[SECURITY.zh-CN.md](SECURITY.zh-CN.md)）

## 许可证

OneSay自身源代码采用Apache License 2.0，详见[LICENSE](LICENSE)与[NOTICE](NOTICE)。

可选第三方软件包保留各自许可证（包括`github.com/livekit/server-sdk-go/v2`），列于[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
