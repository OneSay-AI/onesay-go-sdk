# 安全

## 报告漏洞

请私下发送到`security@onesay.com`，不要提交公开的issue。

请写明SDK版本、Go版本与目标系统、复现步骤和影响。不要发送API密钥、Webhook签名密钥、join secret或访问令牌。OneSay会在3个工作日内确认收到。

## 支持的版本

预览期间，安全修复只提供给最新发布的版本。

| 版本 | 安全修复 |
| --- | --- |
| 最新发布的版本 | 提供 |
| 更早的版本 | 不提供 |

## 本SDK的安全前提

- **服务端密钥仅用于受信任后端。** `osp_*` API密钥只能通过`onesay.ServerClient`在受信任服务端进程中使用。公开客户端、桌面工具或伴侣应用必须使用`onesay.Client`配短期Bearer令牌（会自动拒绝`osp_*`前缀）。
- **权限以服务端为准。** 客户端校验不授予任何权限，所有鉴权、用户同意、委托与额度检查均由OneSay服务端统一执行。
- **挂断时清空通话凭据。** 通话结束时请调用`ts.ClearSecrets()`，并为下一次通话创建新的`rtc.TokenSource`。
- **对原始请求体做Webhook验签。** 务必在解析JSON之前对原始HTTP请求体字节调用`onesay.VerifyWebhookRequest`或`onesay.ParseWebhookEvent`，并按`webhook-id`去重。
- **谨慎对待日志。** 不要记录`osp_*`密钥、Bearer令牌、join secret、rejoin secret、Webhook签名密钥或原始连接材料。

## 依赖

核心包（`onesay`、`control`与默认`rtc`）仅依赖Go标准库。启用`-tags livekit`时，应用模块会解析`THIRD_PARTY_NOTICES.md`中列出的`github.com/livekit/server-sdk-go/v2`。应用自身的`go.sum`记录实际解析依赖的校验和。

## 你的责任

`osp_*` API密钥与`whsec_*` Webhook密钥的安全保管、自定义端点TLS配置、终端用户鉴权与应用数据保留策略由你负责。
