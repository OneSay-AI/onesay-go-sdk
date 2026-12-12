# 更新日志

[English](CHANGELOG.md) | [简体中文](CHANGELOG.zh-CN.md)

## 0.2.0（预览版）

### 变更

- **设备模式默认使用Agent预设`call`**。`rtc.DefaultDeviceAgentProfile`现为`call`，即所在环境的实时AI Agent，也是OneSay提供的唯一Agent预设。之前的默认值`voice.realtime.v1`不是Agent预设，所以这类通话不会有Agent加入。对于其他预设，服务会在创建任何内容之前拒绝，返回404 `resource_not_found`（`details.resource`为`agent_profile`）。
- **生成的OpenAPI契约与模型更新至接口协议5–8**。重新生成`control/generated_spec.go`与`control/generated_models.go`，包含已提供服务的接口协议`[]int{5, 6, 7, 8}`、`getRTCMediaKeys`协议声明支持、已发布的Agent预设错误码与授权，以及基于代次的`RTCMediaKeysResource`（`KeyModel`、`CurrentKey`及指针型可选字段`ExpiresAt`、`PublicationID`）DTO更新。

## 0.1.0（预览版）

OneSay Go SDK（`github.com/OneSay-AI/onesay-go-sdk`）首个预览版本。0.x期间API可能变化。

### 新增

- **`control`（`github.com/OneSay-AI/onesay-go-sdk/control`）：** 确定性OpenAPI生成的操作描述、`Environment`（`Production`、`Custom`、`MustCustom`）、协议注册摘要、标准错误码与强类型JSON结构体，全部提供防御性拷贝访问器。
- **`onesay`（`github.com/OneSay-AI/onesay-go-sdk`）：** 并发安全的`Client`（构造与每次`TokenProvider`调用强制拒绝`osp_*`密钥）与后端`ServerClient`、有界HTTP传输（中枢`1 MiB` / RTC与访客`64 KiB`，拒绝重定向）、结构化`*APIError`、规范JSON与同意SHA-256摘要工具、RFC 8628硬件伴侣二维码配对工具，以及支持双密钥轮换与时间窗口防重放的Standard Webhooks HMAC-SHA256验签。
- **`rtc`（`github.com/OneSay-AI/onesay-go-sdk/rtc`）：** 并发安全`TokenSource`（支持访客内存`rejoin_secret`轮换与`ClearSecrets`清零、已认证HTTP 202 `:ready-<n>`轮询以及设备零`OneSay-Registry-Digest`模式）、单调`(state, epoch)`状态机`ConsentStateMachine`与`ConsentObserver`、内置RFC 5869 `DeriveHKDFSHA256`的可选15秒`E2EEKeyPoller`、`FetchCallEndReason`、`ConnectWithTokenSource`，以及可选`-tags livekit`下的未修改上游`github.com/livekit/server-sdk-go/v2`薄桥接（`ConnectToLiveKitRoom`、`WrapConsentRoomCallback`）。
- **示例：** 零依赖可运行示例`examples/quickstart`与`-tags livekit`示例`examples/livekit-room`，演示直接组合未修改上游`lksdk.ConnectToRoomWithToken`。

### 已知限制

- 可选`-tags livekit`桥接文件（`rtc/livekit_sdk_bridge.go`）与`examples/livekit-room`需要消费方应用在自身`go.mod`中引入`github.com/livekit/server-sdk-go/v2`。
- 本模块不包含旧版非LiveKit的Task WebSocket二进制听写通道。
