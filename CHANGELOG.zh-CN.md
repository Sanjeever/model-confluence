[English](CHANGELOG.md) · 简体中文

# 更新日志

采用 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/) 和[语义化版本](https://semver.org/lang/zh-CN/)。早于 1.9.4 的记录见 [GitHub Releases](https://github.com/Sanjeever/model-confluence/releases)。

## [Unreleased]

## [1.11.4] - 2026-12-29

[发布说明](docs/releases/1.11.4.zh-CN.md)

### 新增

- 按客户端显式会话标识和访问密钥归组新请求，追踪会话中的模型、供应商和上游密钥变化。
- 查看每轮上下文长度、缓存读写、上报覆盖情况和首内容延迟，缓存读取下降时可按需对比上游指令和工具定义。

## [1.11.3] - 2026-12-28

[发布说明](docs/releases/1.11.3.zh-CN.md)

### 新增

- Responses 文本自定义工具、本地 shell 和补丁工具经 Chat 或 Messages 上游后，在 JSON 和 SSE 中还原原生调用类型，支持下一轮回传调用与结果。
- 跨协议保留多轮明文推理，下一轮可回传已完成的 Responses 消息和函数调用。
- OAuth 账号和 API 密钥可查看上游报告的额度消耗、剩余量和重置时间。
- 首次打开后台时按配置进度引导创建访问密钥、供应商凭据和模型路由。
- 客户端接入页可按虚拟模型和访问密钥生成 Codex、Claude Code、OpenCode、Pi、SDK、cURL 和环境变量示例。
- 可从供应商目录勾选多个模型，修改名称后批量创建虚拟模型。
- 添加供应商时可从地址填入协议端点，并在保存前探测模型目录。
- 拉取模型时分别查询不同协议目录，显示各目录结果及失败原因。

## [1.11.2] - 2026-12-18

[发布说明](docs/releases/1.11.2.zh-CN.md)

### 新增

- 开启会话粘性后，未提供 `X-Session-ID` 时 Codex OAuth 可按原生会话头复用账号。
- 上游尝试详情展示网络分段耗时、连接复用和失败阶段。首字节与首内容耗时按各次尝试独立计算。
- 上游尝试详情区分最终用量、部分用量和未上报，并展示已知结束原因与终止事件。
- 请求详情可复制诊断摘要，排除凭据、载荷、配置名称和原始错误。

### 修复

- 普通 SSE 路由按实际内容计时，首内容前允许故障切换，识别提前断流，并按客户端要求返回 Chat 用量块。
- 跨协议请求拒绝无法表达的字段并标出 JSON 路径，保留 Messages 并行工具控制。
- 普通候选调用前校验输出 Token 上限，同协议 Messages 缺少上限时也会填入候选默认值。

## [1.11.1] - 2026-12-17

[发布说明](docs/releases/1.11.1.zh-CN.md)

### 新增

- 性能监控按虚拟模型展示首内容延迟（TTFT）与输出速度（TPS），请求详情为完成的流式请求显示单条 TPS。

## [1.11.0] - 2026-12-17

[发布说明](docs/releases/1.11.0.zh-CN.md)

### 新增

- 管理后台支持英文与简体中文，默认跟随系统，可在登录页或管理员菜单切换，浏览器保存选择。
- 管理接口为常见校验和会话错误提供错误码及参数。新请求的路由决策和事件支持双语展示，旧记录保留原文。

### 变更

- 控制台等宽字体改用随程序分发的 Geist Mono。
- README、使用指南和发布说明提供英文和简体中文版本。

## [1.10.1] - 2026-12-02

[发布说明](docs/releases/1.10.1.zh-CN.md)

### 新增

- 增加 OpenCode Go 模板，支持三种协议和会话标识转发。

## [1.10.0] - 2026-11-22

[发布说明](docs/releases/1.10.0.zh-CN.md)

### 新增

- 实时路由展示请求流向、阶段和切换记录，可按节点筛选。
- 增加 ModelScope 供应商模板。

## [1.9.10] - 2026-11-17

[发布说明](docs/releases/1.9.10.zh-CN.md)

### 修复

- 优化性能监控与用量统计查询，切换筛选条件时取消旧请求。升级启动时自动补建统计索引。

## [1.9.9] - 2026-11-16

[发布说明](docs/releases/1.9.9.zh-CN.md)

### 修复

- Groq Chat Completions 转发时适配历史消息中的 `reasoning_content`。

## [1.9.8] - 2026-11-11

[发布说明](docs/releases/1.9.8.zh-CN.md)

### 修复

- 普通协议路由将推理强度原值传给上游校验。

## [1.9.7] - 2026-11-05

[发布说明](docs/releases/1.9.7.zh-CN.md)

### 新增

- 新增路由预演、决策追踪、兼容性验证、请求筛选与重放、载荷对比、日志管理、原位重新登录、额度观测及可选会话粘性。

### 修复

- Chat Completions 与 Responses 互转时保留未指定 `parallel_tool_calls` 的语义。

## [1.9.6] - 2026-11-05

[发布说明](docs/releases/1.9.6.zh-CN.md)

### 修复

- 修复上游健康、用量明细和 OAuth 账号列表翻页卡死的问题。

## [1.9.5] - 2026-11-05

[发布说明](docs/releases/1.9.5.zh-CN.md)

### 变更

- 改版管理后台、请求详情和配置编辑页，模型目录改为按需拉取。

## [1.9.4] - 2026-11-04

[发布说明](docs/releases/1.9.4.zh-CN.md)

### 修复

- 转入 Responses 时保留工具 `strict` 未指定的语义。更新腾讯云 Token Plan 地址，已有供应商需重新应用模板。

[Unreleased]: https://github.com/Sanjeever/model-confluence/compare/v1.11.4...HEAD
[1.11.4]: https://github.com/Sanjeever/model-confluence/compare/v1.11.3...v1.11.4
[1.11.3]: https://github.com/Sanjeever/model-confluence/compare/v1.11.2...v1.11.3
[1.11.2]: https://github.com/Sanjeever/model-confluence/compare/v1.11.1...v1.11.2
[1.11.1]: https://github.com/Sanjeever/model-confluence/compare/v1.11.0...v1.11.1
[1.11.0]: https://github.com/Sanjeever/model-confluence/compare/v1.10.1...v1.11.0
[1.10.1]: https://github.com/Sanjeever/model-confluence/compare/v1.10.0...v1.10.1
[1.10.0]: https://github.com/Sanjeever/model-confluence/compare/v1.9.10...v1.10.0
[1.9.10]: https://github.com/Sanjeever/model-confluence/compare/v1.9.9...v1.9.10
[1.9.9]: https://github.com/Sanjeever/model-confluence/compare/v1.9.8...v1.9.9
[1.9.8]: https://github.com/Sanjeever/model-confluence/compare/v1.9.7...v1.9.8
[1.9.7]: https://github.com/Sanjeever/model-confluence/compare/v1.9.6...v1.9.7
[1.9.6]: https://github.com/Sanjeever/model-confluence/compare/v1.9.5...v1.9.6
[1.9.5]: https://github.com/Sanjeever/model-confluence/compare/v1.9.4...v1.9.5
[1.9.4]: https://github.com/Sanjeever/model-confluence/compare/v1.9.3...v1.9.4
