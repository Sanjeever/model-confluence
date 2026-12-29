[English](README.md) · 简体中文

<p align="center">
  <img src="web/public/model-confluence.svg" alt="模汇项目标识" width="120" height="120">
</p>

# 模汇（model-confluence）

模汇是一款面向个人私有部署的 AI 协议网关，为 Codex、Claude Code 和 OpenAI 兼容客户端提供统一入口，在 OpenAI Chat Completions、OpenAI Responses 与 Anthropic Messages 之间转换协议，并记录请求、上游尝试、Token 用量和延迟。

项目使用 Go、React 和 TypeScript，SQLite 持久化配置与日志。正式构建内嵌管理后台，运行只需要一个可执行文件和一个数据目录。

## 核心能力

- 在实时路由页查看当前请求流向、尝试与切换过程，按节点筛选并打开完整记录。
- [追踪 Agent 会话](docs/operations.zh-CN.md#会话缓存诊断)，结合上游账号、上下文长度、指令和工具定义的变化排查缓存读取下降。
- 提供 `/v1/chat/completions`、`/v1/responses`、`/v1/messages` 和 `/v1/models`。
- 同协议治理式透传，跨协议支持非流式文本、SSE、图片输入、客户端工具调用和[明文推理历史](docs/requirements.zh-CN.md#171-实现缺口)。
- 虚拟模型、有序候选和供应商密钥池统一管理路由，针对可切换的上游错误重试、退避和冷却。
- 保存请求与上游尝试的载荷、用量和耗时，提供使用记录、性能监控、用量统计和上游健康界面。
- 支持通过浏览器登录或凭据文件导入 Codex OAuth、Antigravity OAuth 账号，账号池按需刷新令牌；[登录与远程部署](docs/operations.zh-CN.md#浏览器登录)、[Antigravity 实验性接入边界](docs/operations.zh-CN.md#antigravity-oauth)见运行说明。
- 管理访问密钥、供应商和模型路由，提供供应商模板、真实模型名拉取、虚拟模型连通性测试与密钥运行状态重置。
- 路由预演与历史决策追踪、指定候选的流式及工具兼容性验证、日志筛选与转换差异、调试重放、OAuth 原位重新登录、上游额度信号和日志存储管理；可选会话粘性按明确客户端会话头复用密钥。操作见 [运行与开发](docs/operations.zh-CN.md#管理后台与客户端调用)。

转换覆盖可明确对应的公共能力；完整能力边界、设计契约及当前差距见 [需求与设计](docs/requirements.zh-CN.md)。不支持多实例共享数据库或多用户管理。

## 下载与运行

从 [GitHub Releases](https://github.com/Sanjeever/model-confluence/releases/latest) 下载对应平台的版本并解压。首次初始化空数据库需要提供管理员密码。

macOS / Linux：

```bash
chmod +x model-confluence
MODEL_CONFLUENCE_ADMIN_PASSWORD="请替换为管理员密码" ./model-confluence --listen 127.0.0.1:8080 --data-dir ./data
```

Windows PowerShell：

```powershell
$env:MODEL_CONFLUENCE_ADMIN_PASSWORD = "请替换为管理员密码"
./model-confluence.exe --listen 127.0.0.1:8080 --data-dir ./data
```

访问 <http://localhost:8080>，在登录页或管理员菜单可选择英文和简体中文。登录后按「客户端接入」引导创建访问密钥、供应商和虚拟模型，再选择客户端生成配置、验证路由。初始化环境变量不会修改已有管理员密码。

数据库及管理后台包含完整密钥和请求载荷。请保护数据目录；远程访问管理后台需要 HTTPS 反向代理。Docker、Compose、API 示例、运行参数、升级及密码重置见 [运行与开发](docs/operations.zh-CN.md)。

## 本地开发

Go 版本要求见 [go.mod](go.mod)，Node.js 与 pnpm 可参考 [发布工作流](.github/workflows/release.yml) 中使用的版本。

按上文设置初始管理员密码，在仓库根目录安装依赖并启动完整服务。

```sh
pnpm --dir web install --frozen-lockfile
pnpm dev
```

需要热更新时，在两个终端分别执行 `pnpm dev:api` 和 `pnpm dev:web`，访问 <http://localhost:5173>。使用 `pnpm build` 构建内嵌后台的单文件程序，使用 `pnpm verify` 运行检查。详见[开发与构建](docs/operations.zh-CN.md#开发与构建)。

## 项目结构与文档入口

| 位置 | 职责 |
| --- | --- |
| `cmd/model-confluence`、`internal/app` | 程序生命周期、HTTP 装配与安全头 |
| `internal/config`、`internal/httpx` | 启动配置、JSON 工具与可信客户端 IP |
| `internal/admin` | 管理 API、管理员会话、CSRF 与登录限速 |
| `internal/gateway` | 入站鉴权、路由执行、上游代理与日志收尾 |
| `internal/protocol` | 三协议请求、响应、usage 与 SSE 转换 |
| `internal/codex`、`internal/antigravity`、`internal/oauthlogin` | 订阅后端适配、OAuth 凭据与浏览器登录会话 |
| `internal/store` | SQLite schema、迁移、配置、路由与日志查询 |
| `web/src`、`internal/webui` | 管理后台源码与静态资源托管 |

- [需求与设计](docs/requirements.zh-CN.md)：产品边界、领域概念、架构约束、安全取舍与已知实现差距。
- [运行与开发](docs/operations.zh-CN.md)：部署、配置、调用示例、开发、构建与发布。
- [更新日志](CHANGELOG.zh-CN.md)：按版本记录用户可见变化与升级说明；较早版本见 [GitHub Releases](https://github.com/Sanjeever/model-confluence/releases)。
- [AGENTS.md](AGENTS.md)：Coding Agent 的事实来源、范围、增量文档影响判断与完成标准。

当前实现、API 行为和配置值以相关代码、schema 和测试为依据；设计意图和长期约束以需求与设计文档为依据。文档中的验收目标不代表全部已实现。

## 界面预览

截图使用隔离的临时数据库和本地模拟上游。

### 使用记录

![使用记录](docs/screenshots/usage-records.zh-CN.png)

### 请求详情

![请求详情](docs/screenshots/request-detail.zh-CN.png)

### 供应商管理

![供应商管理](docs/screenshots/providers.zh-CN.png)

### 模型路由

![模型路由](docs/screenshots/model-routes.zh-CN.png)

## 致谢

模汇在开发过程中参考了以下项目。感谢各位作者和贡献者的无私分享。

| 项目 | 简介 |
| --- | --- |
| [songquanpeng/one-api](https://github.com/songquanpeng/one-api) | 通过统一 API 接入多家模型供应商，支持集中管理和分发访问密钥。 |
| [QuantumNous/new-api](https://github.com/QuantumNous/new-api) | 可自托管的 AI 网关，支持模型路由、访问控制、用量统计和成本核算。 |
| [Wei-Shaw/sub2api](https://github.com/Wei-Shaw/sub2api) | 统一接入 Claude、OpenAI、Gemini 和 Grok 等订阅，支持多人共享。 |
| [router-for-me/CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) | 将 Codex、Claude Code 等工具封装为兼容 OpenAI、Gemini 和 Claude 的 API 服务。 |
| [alexazhou/gt_ai_gateway](https://github.com/alexazhou/gt_ai_gateway) | 轻量级 AI 网关，支持协议转换、请求可视化和缓存优化。 |
| [zexadev/gemini-web2api-go](https://github.com/zexadev/gemini-web2api-go) | 用 Go 编写的自托管服务，将 Gemini 网页版封装为 OpenAI 兼容接口和 Gemini 原生接口。 |
| [aghub-app/akproxy](https://github.com/aghub-app/akproxy) | 让仅支持 OpenAI 接口的编程工具也能使用已有的 AI 订阅。 |
| [Calcium-Ion/AstrLink](https://github.com/Calcium-Ion/AstrLink) | 面向 AI 智能体的本地网关，在订阅和 API 供应商之间路由请求，并在本机提供隐私保护。 |

## 许可证

本项目使用 [MIT License](LICENSE)。
