# 快速入门：在Go中接入AI Agent通话、中枢API与Webhook验签

[English](QUICKSTART.md) | [简体中文](QUICKSTART.zh-CN.md)

使用OneSay Go SDK（`github.com/OneSay-AI/onesay-go-sdk`）在Go后端服务或伴侣客户端中调用OneSay中枢API、直连未修改上游LiveKit房间（`github.com/livekit/server-sdk-go/v2`）、跟踪访客内容同意、按需安装端到端加密媒体密钥、完成RFC 8628硬件配对并校验入站Standard Webhooks。

## 准备工作

- **Go 1.24或更高版本。** 核心包仅依赖Go标准库。
- OneSay账号和项目。默认连接`onesay.Production()`（`https://api.onesay.com`）；如需连接其他地域节点，请传入`onesay.Custom(url)`。
- 访客AI Agent通话：43位URL安全的`join_secret`。
- 后端中枢API调用：通过`onesay.ServerClient`传入`osp_*`服务端API密钥（切勿嵌入公开客户端）。
- 客户端/伴侣调用：通过`onesay.Client`传入短期用户或设备Bearer令牌。

## 1. 安装模块

```bash
go get github.com/OneSay-AI/onesay-go-sdk@v0.2.2
```

如需直连LiveKit WebRTC房间，请同时引入未修改上游LiveKit Go SDK：

```bash
go get github.com/livekit/server-sdk-go/v2
```

## 2. 使用LiveKit加入访客AI Agent通话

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

// 超时仅作用于中枢HTTP加入前准入，绝不包裹LiveKit WebRTC建连。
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

启用`-tags livekit`构建时，也可直接调用`rtc.ConnectToLiveKitRoom`与`rtc.WrapConsentRoomCallback`。

## 3. 已认证房间准入（内置HTTP 202轮询）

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

`rtc.TokenSource`会自动以有界`:ready-<n>`幂等键轮询HTTP `202`房间准备态响应（单次等待上限5秒）。

### 端到端加密媒体（可选）

在`rtc.AuthenticatedConfig`中设置`MediaEncryption: "e2ee"`完成准入，然后在连接LiveKit之前读取本连接的媒体密钥。使用`-tags livekit`时，`rtc.LiveKitMediaKeySink`为每个参与者身份维护一个上游`e2ee.ExternalKeyProvider`（下例中`livekit`指`github.com/livekit/protocol/livekit`，`webrtc`指`github.com/pion/webrtc/v4`）：

```go
sink := rtc.NewLiveKitMediaKeySink()
admission := ts.LastAdmission()
keys, err := rtc.NewMediaKeyController(rtc.MediaKeyControllerConfig{
	ConnectionID:         admission.ConnectionID,
	RoomID:               admission.RoomID,
	ConnectionGeneration: admission.ConnectionGeneration,
	Control:              srvClient,
	Sink:                 sink,
	Failed: func(err *onesay.APIError) {
		log.Printf("media key refresh failed: %v", err)
	},
})
if err != nil {
	return err
}
defer keys.Dispose()

// 媒体密钥读取或安装失败时，直接放弃加入。
if err := keys.Refresh(ctx); err != nil {
	return err
}

room, err := lksdk.ConnectToRoomWithToken(mat.ServerURL, mat.ParticipantToken,
	rtc.WrapMediaKeyRoomCallback(&lksdk.RoomCallback{}, keys))
if err != nil {
	return err
}
defer room.Disconnect()

// 本地轨道用当前发送方密钥加密；订阅的轨道按发布者分别解密。
encryptor, err := lksdk.NewFrameEncryptor(sink.KeyProvider(room.LocalParticipant.Identity()), lksdk.CodecOpus)
if err != nil {
	return err
}
track, err := lksdk.NewLocalSampleTrack(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus}, lksdk.WithFrameEncryptor(encryptor))
if err != nil {
	return err
}
_, err = room.LocalParticipant.PublishTrack(track, &lksdk.TrackPublicationOptions{
	Source:     livekit.TrackSource_MICROPHONE,
	Encryption: livekit.Encryption_GCM,
})
// 订阅到参与者rp的轨道时：
// lksdk.NewFrameDecryptor(sink.KeyProvider(rp.Identity()), lksdk.CodecOpus, room.SifTrailer())
```

- **加入时读取，之后只按事件读取。** 密钥在连接前读取一次。之后只在三种情况下重新读取：LiveKit服务端在保留数据主题`onesay.e2ee.rotate`上发来轮换通知（参与者自己发布的数据包一律忽略）、房间重连，或有限次自愈。不轮询，也不读本机时钟。
- **自愈。** 订阅到尚未装好密钥的发布者的轨道时会自动自愈。`FrameDecryptor.DecryptFrame`或`e2ee.TrackDecryptor.ReadSample`返回解密错误时，调用`keys.OnEncryptionError(rp.Identity())`。自愈会立即读取一次；没有拿到新密钥时，之后的尝试依次等待1、2、4、8秒，连续五次读取都没有新密钥后停止。
- **失败不会结束通话。** 后台读取失败时只调用一次`Failed`，已装的密钥保持不变，也不会断开房间。
- **不使用`-tags livekit`时。** 基于自己的LiveKit密钥提供器实现`rtc.MediaKeySink`，并在房间事件中调用`OnRotationNotice`（只传入通过`rtc.IsServerMediaKeyRotationNotice`的数据包）、`OnTrackSubscribed`、`OnEncryptionError`、`OnReconnected`和`Dispose`。

## 4. 观察访客同意状态并干净结束通话

```go
unsub := consentSM.Subscribe(true, func(snap rtc.ConsentSnapshot) {
	log.Printf("consent=%s epoch=%d", snap.State, snap.Epoch)
})
defer unsub()

// 由访客自己按下，按一次只发一次请求；失败时告诉访客，代码不重发。
allowButton.OnPress(func() {
	if _, err := observer.GrantVisitorConsent(ctx, "v1"); err != nil {
		showMessage("We couldn't confirm your choice. Please press again.")
	}
})
withdrawButton.OnPress(func() {
	if _, err := observer.WithdrawVisitorConsent(ctx); err != nil {
		showMessage("We couldn't confirm the withdrawal. Please press again.")
	}
})
```

**只有访客自己按下，才能给出或撤回用户同意。** 授予和撤回方法只能在访客按下按钮的处理函数里调用，不能在加入、重连、定时器或后台调用。按一次只发一次请求。请求失败或没有收到答复时，告诉访客尚未确认，由访客再按一次；即使错误标记为可重试，也不要用代码自动重发。收到确认之前，状态应显示为“未确认”，不要显示为“未同意”，因为请求可能已经生效。只有撤回请求成功后，才能显示已撤回。

在`room.Disconnect()`之后，可按需查询OneSay权威结束原因：

```go
diag, err := rtc.FetchCallEndReason(ctx, srvClient, rtc.CallEndDiagnosisRequest{
	ConnectionID: ts.LastAdmission().ConnectionID,
})
log.Printf("state=%s end_reason=%s", diag.State, diag.EndReason)
```

随后调用`ts.ClearSecrets()`清零内存席位凭据，并为下一次通话创建新的`rtc.TokenSource`。

## 5. 校验入站Standard Webhooks（HMAC-SHA256）

务必在JSON反序列化前，基于原始HTTP请求体字节通过恒定时间`hmac.Equal`校验签名：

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

在24小时双密钥轮换重叠期内，可调用`onesay.VerifyWebhookSignatureMulti`同时传入新旧密钥。

## 6. 硬件伴侣二维码配对（RFC 8628）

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

## 常见问题排查

| 错误或现象 | 含义与处理方式 |
| --- | --- |
| `sdk.forbidden_server_credential` | 向`onesay.Client`传入了`osp_*`服务端密钥——公开客户端应传短期用户/设备令牌，受信任后端请改用`onesay.ServerClient` |
| `sdk.response_too_large` | 响应体超过有界字节上限（中枢`1 MiB` / RTC与访客`64 KiB`） |
| `sdk.rtc_encryption`（`resource_state_invalid`） | 媒体密钥响应与当前连接不符、没有可用的密钥，或密钥无法安装。此时不会加入房间；请确认该连接以`e2ee`方式准入 |
| `sdk.webhook_timestamp_out_of_range` | 入站`webhook-timestamp`时间偏差超出`Tolerance`——检查服务器NTP校时或拒绝重放请求 |
| `pairing_code_invalid`（400）或`pairing_session_expired`（410） | 6位Crockford Base32配对码格式无效或已过期——请在设备上重新发起配对 |
| 调用`ClearSecrets()`后返回`sdk.request_cancelled` | 正常行为——每次新通话请创建新的`rtc.TokenSource` |

## 下一步

- [零依赖快速示例（英文）](../examples/quickstart/README.md)
- [LiveKit Room示例（英文）](../examples/livekit-room/README.md)
- [OneSay开发者文档与API参考](https://developers.onesay.com/zh-CN/)
- [OneSay Swift SDK](https://github.com/OneSay-AI/onesay-swift-sdk)
- [OneSay Android SDK](https://github.com/OneSay-AI/onesay-android-sdk)
