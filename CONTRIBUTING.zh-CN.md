# 参与贡献

[English](CONTRIBUTING.md) | [简体中文](CONTRIBUTING.zh-CN.md)

欢迎提交问题（issue）。预览期的规则如下：

- **问题：** 请写明复现步骤、SDK版本、Go版本与目标系统/架构，以及`APIError`错误码和`RequestID`。
- **SDK核心的合并请求（PR）在0.x期间暂不合并。** 请先在issue中说明问题或需求，由OneSay实现并在之后的版本中发布。
- **保持上游LiveKit原样复用。** `rtc`直接组合标准`github.com/livekit/server-sdk-go/v2`，不封装`*lksdk.Room`，也不对外层建连套超时赛跑或在重连时清理订阅。
- **保持核心包零第三方依赖。** 根包`onesay`、`control`与默认`rtc`包仅依赖Go标准库。
- **请签署提交。** 任何贡献都需要带上Developer Certificate of Origin（使用`git commit -s`），表示你有权提交这些内容。贡献内容采用Apache License 2.0。
- **不要在issue或日志中附上凭据或令牌。** 安全问题请按[SECURITY.zh-CN.md](SECURITY.zh-CN.md)私下报告。
