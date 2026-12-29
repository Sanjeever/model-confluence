English · [简体中文](README.zh-CN.md)

<p align="center">
  <img src="web/public/model-confluence.svg" alt="Model Confluence" width="120" height="120">
</p>

# Model Confluence

A single-administrator AI gateway for private deployments. Route Codex, Claude Code and OpenAI-compatible clients through virtual models, ordered candidates and provider key pools. One Go executable embeds a React and TypeScript console. SQLite stores configuration and request history locally.

- Serve `/v1/chat/completions`, `/v1/responses`, `/v1/messages` and `/v1/models`.
- Preserve same-protocol extensions and convert supported text, SSE, image inputs, client tool calls and [plain reasoning history](docs/requirements.md#17-known-gaps-and-compatibility-limits).
- Manage providers, access keys and routes. Use [browser sign-in](docs/operations.md#browser-sign-in) or import credentials for Codex and [experimental Antigravity](docs/operations.md#antigravity-oauth).
- Follow live routing by node and inspect attempts and failover. Compare payloads, review usage, latency and health, preview routes and test compatibility. [Replay and storage controls](docs/operations.md#console-and-client-requests) help investigate requests and manage retention.
- [Trace an agent session](docs/operations.md#session-cache-diagnostics) across requests. Investigate falling cache reads alongside changes in upstream accounts, context size, instructions and tools.

## Download and run

Download and extract the appropriate [release](https://github.com/Sanjeever/model-confluence/releases/latest). Supply an administrator password on first start.

On macOS or Linux run the following commands.

```bash
chmod +x model-confluence
MODEL_CONFLUENCE_ADMIN_PASSWORD="replace-with-your-password" ./model-confluence --listen 127.0.0.1:8080 --data-dir ./data
```

On Windows use PowerShell.

```powershell
$env:MODEL_CONFLUENCE_ADMIN_PASSWORD = "replace-with-your-password"
./model-confluence.exe --listen 127.0.0.1:8080 --data-dir ./data
```

Open <http://localhost:8080> and follow **Client setup** to create an access key, provider and virtual model. Choose a client to generate configuration and test the route. Choose English or Simplified Chinese at sign-in or in the administrator menu. The initial password setting does not overwrite an existing password.

**Protect the data directory.** Authorized model traffic can include plaintext credentials and full payloads. Never share one database across instances. Use an HTTPS reverse proxy for remote administration. See [operations](docs/operations.md) for Docker, flags, API examples, upgrades and password recovery.

## Local development

Install Go as specified in [go.mod](go.mod) and Node.js and pnpm as in the [workflow](.github/workflows/verify.yml). Set the administrator password as above, then run from the repository root.

```sh
pnpm --dir web install --frozen-lockfile
pnpm dev
```

For hot reload, run `pnpm dev:api` and `pnpm dev:web` in separate terminals and open <http://localhost:5173>. Use `pnpm build` for an embedded executable and `pnpm verify` for checks. See [build and release instructions](docs/operations.md#development-and-builds).

## Repository guide

| Path | Responsibility |
| --- | --- |
| `cmd/model-confluence`, `internal/app` | Lifecycle and HTTP setup |
| `internal/config`, `internal/httpx`, `internal/admin` | Configuration, HTTP helpers, sessions and management API |
| `internal/gateway`, `internal/protocol` | Authentication, routing, proxying, conversion and logging |
| `internal/codex`, `internal/antigravity`, `internal/oauthlogin` | Subscription adapters and OAuth |
| `internal/store` | SQLite schema, migrations, configuration and history |
| `web/src`, `internal/webui` | Console and embedded assets |

See [requirements and design](docs/requirements.md), [changelog](CHANGELOG.md) and [agent instructions](AGENTS.md). The code, schema and tests establish current behavior. Design targets can exceed implemented coverage.

## Console preview

These screenshots use an isolated database and a local simulated upstream.

![Requests](docs/screenshots/usage-records.png)

![Request details](docs/screenshots/request-detail.png)

![Providers](docs/screenshots/providers.png)

![Model routes](docs/screenshots/model-routes.png)

## Acknowledgments

We drew on the following projects while developing Model Confluence. We thank their authors and contributors for sharing their work.

| Project | Description |
| --- | --- |
| [songquanpeng/one-api](https://github.com/songquanpeng/one-api) | Unifies multiple model providers behind one API and lets administrators manage and distribute access keys. |
| [QuantumNous/new-api](https://github.com/QuantumNous/new-api) | A self-hosted AI gateway for model routing, access control, usage tracking and cost accounting. |
| [Wei-Shaw/sub2api](https://github.com/Wei-Shaw/sub2api) | Lets users share access to Claude, OpenAI, Gemini and Grok subscriptions through a single service. |
| [router-for-me/CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) | Exposes tools such as Codex and Claude Code through APIs compatible with OpenAI, Gemini and Claude. |
| [alexazhou/gt_ai_gateway](https://github.com/alexazhou/gt_ai_gateway) | A lightweight AI gateway that translates between protocols, visualizes requests and optimizes caching. |
| [zexadev/gemini-web2api-go](https://github.com/zexadev/gemini-web2api-go) | A self-hosted Go service that makes the Gemini web app available through OpenAI-compatible and native Gemini APIs. |
| [aghub-app/akproxy](https://github.com/aghub-app/akproxy) | Connects existing AI subscriptions to coding tools that support only the OpenAI API. |
| [Calcium-Ion/AstrLink](https://github.com/Calcium-Ion/AstrLink) | A local gateway that routes AI agent requests across subscriptions and API providers with on-device privacy protection. |

## License

[MIT](LICENSE)
