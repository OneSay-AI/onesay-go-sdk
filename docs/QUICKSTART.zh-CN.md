# 快速入门：在Go中接入AI Agent通话、中枢API与Webhook验签

[English](QUICKSTART.md) | [简体中文](QUICKSTART.zh-CN.md)

使用OneSay Go SDK（`github.com/OneSay-AI/onesay-go-sdk`）在Go后端服务或伴侣客户端中调用OneSay中枢API、直连未修改上游LiveKit房间（`github.com/livekit/server-sdk-go/v2`）、跟踪访客内容同意、按需轮询E2EE媒体密钥、完成RFC 8628硬件配对并校验入站Standard Webhooks。

## 准备工作

- **Go 1.24或更高版本。** 核心包仅依赖Go标准库。
- OneSay账号和项目。默认连接`onesay.Production()`（`https://api.onesay.com`）；如需连接其他地域节点，请传入`onesay.Custom(url)`。
- 访客AI Agent通话：43位URL安全的`join_secret`。
- 后端中枢API调用：通过`onesay.ServerClient`传入`osp_*`服务端API密钥（切勿嵌入公开客户端）。
- 客户端/伴侣调用：通过`onesay.Client`传入短期用户或设备Bearer令牌。

## 1. 安装模块

```bash
go get github.com/OneSay-AI/onesay-go-sdk@v0.1.0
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

## 4. 观察访客同意状态并干净结束通话

```go
unsub := consentSM.Subscribe(true, func(snap rtc.ConsentSnapshot) {
	log.Printf("consent=%s epoch=%d", snap.State, snap.Epoch)
})
defer unsub()

_, err = observer.GrantVisitorConsent(ctx, "v1")
_, err = observer.WithdrawVisitorConsent(ctx)
```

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
| `sdk.webhook_timestamp_out_of_range` | 入站`webhook-timestamp`时间偏差超出`Tolerance`——检查服务器NTP校时或拒绝重放请求 |
| `pairing_code_invalid`（400）或`pairing_session_expired`（410） | 6位Crockford Base32配对码格式无效或已过期——请在设备上重新发起配对 |
| 调用`ClearSecrets()`后返回`sdk.request_cancelled` | 正常行为——每次新通话请创建新的`rtc.TokenSource` |

## 下一步

- [零依赖快速示例（英文）](../examples/quickstart/README.md)
- [LiveKit Room示例（英文）](../examples/livekit-room/README.md)
- [OneSay开发者文档与API参考](https://developers.onesay.com/zh-CN/)
- [OneSay Swift SDK](https://github.com/OneSay-AI/onesay-swift-sdk)
- [OneSay Android SDK](https://github.com/OneSay-AI/onesay-android-sdk)
