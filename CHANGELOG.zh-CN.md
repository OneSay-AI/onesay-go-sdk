# 更新日志

[English](CHANGELOG.md) | [简体中文](CHANGELOG.zh-CN.md)

## 0.2.2（预览版）

### 变更

- **生成的OpenAPI接口约定更新至已提供服务的接口约定协议5–11并校准`AdmitsRegistryDigest`**。重新生成`control/generated_spec.go`，`CurrentContractProtocol`更新为`11`，`ServedContractProtocols()`列出接口约定协议`5`至`11`及其固定摘要；`OperationGetDevice`（`GET /v1/devices/{device_id}`）与`OperationListDevices`（`GET /v1/devices`）的`AdmitsRegistryDigest`由`false`变为`true`（允许携带`OneSay-Registry-Digest`请求头以声明接口约定协议11获取`call_setup`/`last_firmware_update`），设备主身份操作`OperationGetOwnDeviceConfiguration`的`AdmitsRegistryDigest`修正为`false`。`SDKContractProtocol`仍为`5`，对外导出的操作数（`193`）与错误码数（`112`）保持不变。
- **`control.DeviceSummary`新增可选字段`CallSetup`与`LastFirmwareUpdate`**。重新生成`control/generated_models.go`，补充可选的`map[string]json.RawMessage`类型字段`CallSetup`（`call_setup`）与`LastFirmwareUpdate`（`last_firmware_update`）。
- **快速入门中的访客内容同意示例改为仅在访客按下时触发**。更新`docs/QUICKSTART.md`与`docs/QUICKSTART.zh-CN.md`，`GrantVisitorConsent`与`WithdrawVisitorConsent`仅在按键回调内发起单次请求，失败时不自动重试，并在请求成功前始终展示为未确认状态。
- **没有变化**：所有手写`onesay`与`rtc` Go API、`TokenSource`、`ConsentStateMachine`、`MediaKeyController`及`-tags livekit`桥接均保持不变。

## 0.2.1（预览版）

### 变更

- **E2EE媒体密钥改为按LiveKit事件读取，移除轮询器**。`rtc.MediaKeyController`取代`rtc.E2EEKeyPoller`及其15秒间隔、`Start`/`Stop`、按时间激活纪元、`Sleep`/`Now`钩子与`DeriveHKDF`选项。它在连接LiveKit前读取一次媒体密钥（`Refresh`，失败则不加入），之后只在服务端轮换通知（`OnRotationNotice`，只接受LiveKit服务端在主题`onesay.e2ee.rotate`上发送的数据，见`rtc.IsServerMediaKeyRotationNotice`）、`OnReconnected`或有限次自愈（`OnEncryptionError`、`OnTrackSubscribed`）时重新读取，重试分别在1、2、4、8、16秒后单次触发。不轮询，也不读本机时钟。使用`-tags livekit`时，`rtc.LiveKitMediaKeySink`把密钥装入上游`e2ee.ExternalKeyProvider`密钥提供器（用`lksdk.DeriveKeyFromBytes`派生），`rtc.WrapMediaKeyRoomCallback`接入`OnDataPacket`、`OnTrackSubscribed`、`OnReconnected`与`OnDisconnected`。`rtc.MediaKeySink`与`rtc.DeriveHKDFSHA256`保持不变。

### 修复

- **按轮次下发的媒体密钥现在会被安装**。接口协议7及以上时，服务为每个参与者返回`key_model: "generation"`和一个`current_key`，不带`keys`；SDK之前从这类响应中什么都没安装，却仍报告成功。`rtc.MediaKeyController`会安装每个`current_key`（先装接收方，再装本地发送方，最后激活发送方的`key_generation % 16`槽位）；条目缺少`current_key`、`key_index`不匹配、`key_model`未知或身份重复、冲突时一律拒绝加入。接口协议5、6的纪元响应照常可用。
- **发送端在同一环形槽位换钥后，已有的帧加密器也会改用新密钥**。上游`server-sdk-go`按密钥索引缓存帧加密器的密码器，所以新的发送端密钥落在正在使用的槽位上时（例如从轮次2换到18，或轨道静音期间连续轮换16次），加密器仍用旧密钥加密，之后加入的参与者无法解密。现在`rtc.LiveKitMediaKeySink`把每个新的发送端密钥存到一个从未用过、低字节等于环形槽位的提供器索引：凡是在`sink.KeyProvider(...)`上用`lksdk.NewFrameEncryptor`创建的加密器，下一帧就用新密钥加密，而帧携带的密钥ID仍是环形槽位。因此`KeyProvider(localIdentity).CurrentKeyIndex()`等于环形槽位加256的整数倍。

## 0.2.0（预览版）

### 变更

- **设备模式默认使用Agent预设`call`**。`rtc.DefaultDeviceAgentProfile`现为`call`，即所在环境的实时AI Agent，也是OneSay提供的唯一Agent预设。之前的默认值`voice.realtime.v1`不是Agent预设，所以这类通话不会有Agent加入。对于其他预设，服务会在创建任何内容之前拒绝，返回404 `resource_not_found`（`details.resource`为`agent_profile`）。
- **生成的OpenAPI契约与模型更新至接口协议5–8**。重新生成`control/generated_spec.go`与`control/generated_models.go`，包含已提供服务的接口协议`[]int{5, 6, 7, 8}`、`getRTCMediaKeys`协议声明支持、已发布的Agent预设错误码与授权，以及基于轮次的`RTCMediaKeysResource`（`KeyModel`、`CurrentKey`及指针型可选字段`ExpiresAt`、`PublicationID`）DTO更新。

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
