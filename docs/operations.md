English · [简体中文](operations.zh-CN.md)

# Operations and development

See the [README](../README.md) for a quick start and [requirements and design](requirements.md) for protocol and security decisions. The [configuration parser](../internal/config/config.go), [Dockerfile](../Dockerfile), [frontend scripts](../web/package.json) and [release workflow](../.github/workflows/release.yml) define the runtime and build behavior.

## Binaries and first start

[Download and run](../README.md#download-and-run) the archive for your platform. Replace VERSION with the tag without its leading v. Each release includes checksums.txt.

| Platform | Archive |
| --- | --- |
| macOS Apple Silicon | `model-confluence_VERSION_darwin_arm64.tar.gz` |
| Windows x64 | `model-confluence_VERSION_windows_amd64.zip` |
| Linux x64 | `model-confluence_VERSION_linux_amd64.tar.gz` |

The macOS build is unsigned and has no Apple notarization. First launch may require approval in system settings. The initial administrator password is hashed only when creating the administrator. Changing the environment variable later leaves it unchanged. Access keys and upstream keys remain readable in the database.

## Docker and Compose

The image supports Linux amd64 and arm64. It runs as a non-root user on 0.0.0.0:8080 with data in /data. Publish locally and keep SQLite in a named volume.

```bash
docker run -d --name model-confluence -p 127.0.0.1:8080:8080 -v model-confluence-data:/data -e MODEL_CONFLUENCE_ADMIN_PASSWORD="replace-with-your-password" ghcr.io/sanjeever/model-confluence:latest
```

For Compose, create `compose.yaml`.

```yaml
services:
  model-confluence:
    image: ghcr.io/sanjeever/model-confluence:latest
    restart: unless-stopped
    ports:
      - "127.0.0.1:8080:8080"
    environment:
      MODEL_CONFLUENCE_ADMIN_PASSWORD: "${MODEL_CONFLUENCE_ADMIN_PASSWORD:-}"
    volumes:
      - model-confluence-data:/data

volumes:
  model-confluence-data:
```

Set the password in the current shell before first start.

```bash
export MODEL_CONFLUENCE_ADMIN_PASSWORD="replace-with-your-password"
docker compose up -d
```

In Windows PowerShell use the following commands.

```powershell
$env:MODEL_CONFLUENCE_ADMIN_PASSWORD = "replace-with-your-password"
docker compose up -d
```

Upgrade without removing the volume.

```bash
docker compose pull
docker compose up -d
```

For binary upgrades, stop the previous process, replace the executable and reuse the directory. Startup migrates the database. Never run two instances against the same database. Bind mounts must be writable by the container user.

## Runtime settings

Flags override environment variables. Durations use Go syntax such as 10s and 5m.

| Flag | Environment variable | Default | Purpose |
| --- | --- | --- | --- |
| `--listen` | `MODEL_CONFLUENCE_LISTEN` | `127.0.0.1:8080` | HTTP address, overridden by the container command |
| `--data-dir` | `MODEL_CONFLUENCE_DATA_DIR` | `data` | Relative to the working directory |
| `--admin-password` | `MODEL_CONFLUENCE_ADMIN_PASSWORD` | Empty | Initial or replacement password |
| `--trusted-proxies` | `MODEL_CONFLUENCE_TRUSTED_PROXIES` | Empty | Comma-separated trusted proxy CIDRs |
| `--connect-timeout` | — | `10s` | Upstream connection timeout |
| `--response-header-timeout` | — | `5m` | Wait for upstream headers |
| `--stream-idle-timeout` | — | `5m` | Upstream read-idle timeout for both response modes |
| `--stream-heartbeat-interval` | — | `0` | SSE heartbeat interval, zero disables |
| `--max-request-bytes` | — | `67108864` | Positive request body limit in bytes, 64 MiB by default |
| `--log-retention-days` | `MODEL_CONFLUENCE_LOG_RETENTION_DAYS` | `0` | Nonnegative retention days, zero keeps payloads indefinitely |
| `--session-affinity` | — | `false` | Prefer a session's last successful key within a candidate |
| — | `MODEL_CONFLUENCE_ANTIGRAVITY_OAUTH_CLIENT_ID` | Empty | Client that issued the refresh token |
| — | `MODEL_CONFLUENCE_ANTIGRAVITY_OAUTH_CLIENT_SECRET` | Empty | Corresponding secret, injected at runtime |

Generation has no total deadline. Heartbeats maintain the downstream connection without resetting the upstream read timeout. They can commit HTTP 200 before content, leaving only SSE to report later errors.

With a retention period, startup and periodic cleanup use request creation time to identify expired records and remove finished bodies, headers and error details, mark payloads pruned, retain metadata and usage and delete expired minimal security events. Configured secrets remain. In Requests, choose Storage to inspect space, preview a date range, clear payloads or permanently delete records. Active requests and attempts are skipped. Completed batches remain committed on failure. SQLite reuses space without necessarily shrinking. Tool signature history is independent.

With affinity enabled, send the same `X-Session-ID` (up to 512 bytes). Bindings are scoped to access key, candidate configuration revision and protocol. A success renews affinity for one hour. At most 10,000 entries survive until expiry or restart. Candidate priority, tool history constraints and failover still apply. Without it, Codex OAuth uses the first non-empty `session_id` or `conversation_id` header. Native identifiers over 512 bytes and other providers use normal rotation. Check real upstream usage for cache effects.

Public `GET /healthz` checks SQLite availability without contacting providers. See [HTTP setup](../internal/app/app.go).

## Console and client requests

**Live routing** refreshes while visible. Enable **Show idle nodes** to include enabled configurations with no active requests. Select a node to filter and a request ID to inspect its stages, attempts and failover or open its full record. Recently finished shows up to ten requests from the last five minutes in this process.

For OpenCode Go, distinguish conversations with `x-opencode-session` or `X-Session-ID`. Without a session header the gateway derives an identifier from the access key and initial user input. Identical openings can share it. If input cannot be extracted, the gateway uses the request ID.

The login page and administrator menu let you follow the system language or select English or Simplified Chinese. The administrator menu also controls system, light and dark appearance. Browser storage retains these choices across reloads, independently of server backups.

Sign in and create an access key. Configure full endpoint URLs and keys for generic providers or add OAuth accounts as described below. Create a virtual model and order its candidates. Use the virtual name as the client's `model`. Provider and route editors support direct URLs and reloads. Choose **Create and add account** for new OAuth providers. Reorder candidates on the left and edit the selection on the right.

Expand a route to preview protocol, streaming, tools and parallel tool eligibility without making calls. Ordinary effort values pass to the provider for validation. Upstream health separates historical failures from current cooldowns and probes. Request details preserve decisions and selection events as they happened. Older requests can lack snapshots.

**Compatibility checks** in the model test dialog make real calls. Select a candidate, upstream and inbound protocols and SSE. Text uses one request. Tool checks make two rounds of calls and a final request, echoing arguments without executing external commands. Results include time, actual upstream and request IDs. Timeout is two minutes. A pass applies to that scenario and configuration.

Use **More filters** in Requests to match status, exact provider, virtual model, upstream model and protocols. Upstream conditions match one attempt, including failures before failover. Select a request and timeline entry to inspect payloads. **Copy diagnostic summary** copies the version, request ID, protocols, statuses and timings for each attempt. It omits configured names, endpoints, headers, payloads and raw errors. **Conversion diff** compares JSON paths. **Replay** edits the original body and issues a new request under the original key identity with current configuration. It links the two records and preserves Anthropic version and beta and OpenAI beta headers. Never reuse recorded authentication, cookies or proxy origin headers. Replay requires a finished request, retained payload and active key. It has a two-minute timeout and executes no external tools.

For quick setup, enter a base URL or generation URL, fill in endpoints, review them and enter a key. **Probe catalogs** sends credentials to the configured directories without saving or generating text. Each distinct directory is queried once per eligible key until success or a non-authentication error. Results list models, not verified capabilities.

In **Model routes → Create from catalog**, choose a provider and one configured upstream protocol, fetch the directory, then select models. Review names and the optional prefix. Each selection creates one independent route using the editor defaults. Successful rows remain saved if another fails. Correct failed names and retry. Test actual capabilities after creation.

In **Client setup**, choose an enabled model and access key. Check the public gateway URL, including any reverse proxy prefix. Run the environment export in a POSIX shell before using snippets that reference it. Merge file snippets with existing configuration. The Claude Code settings and dotenv examples contain the access key when copied. Keep secrets out of shared files and shell history. Route previews and compatibility checks run on this instance, independently of the example URL and access key.

Expand a provider key or OAuth account to see quota observations by upstream model. Bars show consumption computed from reported percentages or limit and remaining counts. Check the observation time, source request and raw headers. A past reset marks historical data. No private quota endpoint is polled.

### Session cache diagnostics

Open **Requests → Sessions**. Filter by date and access key, then select a session to see all its retained requests in start order, including requests outside the selected dates. Select a timestamp to open request details. **View session** in request details takes you back to the conversation.

Send a distinct `X-Session-ID` per conversation and reuse it across turns. The gateway uses the first nonempty header in this order: `X-Session-ID`, `session_id`, `conversation_id`, `X-OpenCode-Session`, `X-Claude-Code-Session-Id`. Identifiers over 512 bytes, missing identifiers and pre-upgrade records stay outside sessions. The same value under a different header or access key starts a separate group. Session grouping works with key affinity off. Reusing an identifier across tasks merges their history.

Cache read coverage counts requests with a reported value, including zero. A dash indicates missing data. When reads fall between adjacent successful requests, check the account, model, protocol and context size. **Compare instructions and tools** checks the actual upstream requests on demand if both payloads remain and the protocols match. A change can help explain a drop but cannot prove cache eviction or a particular provider policy.

### Model API examples

Replace the sample access key and virtual model with your own. On macOS or Linux run the following commands.

```bash
curl http://127.0.0.1:8080/v1/models \
  -H "Authorization: Bearer mc_your_access_key"

curl http://127.0.0.1:8080/v1/chat/completions \
  -H "Authorization: Bearer mc_your_access_key" \
  -H "Content-Type: application/json" \
  -d '{"model":"your-virtual-model","messages":[{"role":"user","content":"Hello"}],"stream":false}'
```

List enabled models with PowerShell.

```powershell
curl.exe http://127.0.0.1:8080/v1/models `
  -H "Authorization: Bearer mc_your_access_key"
```

Call Chat Completions in PowerShell 7.3+ with [default native argument handling](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.core/about/about_parsing#passing-arguments-that-contain-quote-characters).

```powershell
curl.exe http://127.0.0.1:8080/v1/chat/completions `
  -H "Authorization: Bearer mc_your_access_key" `
  -H "Content-Type: application/json" `
  -d '{"model":"your-virtual-model","messages":[{"role":"user","content":"Hello"}],"stream":false}'
```

[Model endpoints](../internal/gateway/handler.go) accept Bearer or x-api-key and reject conflicting values. A listed model may have no currently available route. Enter real names manually or select **Fetch models** for generic and Antigravity providers. Generic catalog URLs derive from generation endpoints. Antigravity uses its metadata endpoint and account. Codex has no catalog. A listing neither grants access nor creates routes. A connectivity test exercises actual routing, conversion, key selection and logging for the selected route.

### Browser sign-in

Select **Add account via login**, open the authorization page and sign in at OpenAI or Google. Success closes the dialog and refreshes accounts. The gateway never receives the provider password. Browser login returns status and account ID. File imports do receive tokens.

For remote and Docker deployments leave the dialog open. If the browser cannot reach loopback after authorization, copy the entire address bar URL, paste it into **Full callback URL** and choose **Submit callback**. The backend validates and parses the URL without visiting it. Expired, cancelled, reused or unrelated callbacks fail.

| Provider | Temporary callback |
| --- | --- |
| Codex OAuth | `http://127.0.0.1:1455/auth/callback` |
| Antigravity OAuth | `http://127.0.0.1:51121/oauth-callback` |

Authorization uses PKCE S256 and single-use state. Each admin session allows one pending login for five minutes. Cancellation, timeout, completion and failure release the listener and temporary secrets. Signing out, changing passwords or closing the login component cancels pending login. Restarting loses in-memory flows. Port conflicts fail explicitly. Codex CLI may occupy 1455.

Automatic callbacks work when the browser shares the server's network namespace. For remote login, keep this tunnel open before starting authorization.

```bash
ssh -N -L 1455:127.0.0.1:1455 -L 51121:127.0.0.1:51121 user@server
```

The listener binds to loopback inside the process namespace. Docker port publishing alone cannot reach container loopback. Use manual submission on bridge networks or tunnel inside the appropriate namespace. Linux host networking allows the example above. Public callbacks and device codes are unsupported.

Antigravity requires an OAuth client permitting its callback and the openid, userinfo.email and cloud-platform scopes with offline access. Verify Google identity and project after exchange. Missing refresh tokens or projects fail. Client configuration alone does not establish subscription access.

New logins reject duplicates. **Sign in again** replaces credentials for the same Codex user and workspace or Antigravity identity and project, preserving account ID, name, enabled state and history. Concurrent configuration changes prevent saving. Sign-in never enables disabled accounts or providers. Manual submissions require an administrator session and CSRF validation. The page clears the input after processing. Callback URLs, codes, PKCE verifiers and exchange responses stay out of model and runtime logs.

Expanded accounts show the last reported quota and rate-limit headers, model, time and source request. Missing signals remain unknown. No local quota estimates or private quota polling are used.

### Antigravity OAuth

Experimental. See [validation limits](requirements.md#17-known-gaps-and-compatibility-limits). The project's 2026-11-04 review of [Google's terms, section 6](https://antigravity.google/terms) records restrictions on third-party access and possible Antigravity or Gemini CLI suspension or termination. Check applicable terms, including enterprise conditions, before use. Technical connectivity confers no permission.

1. Inject the issuing OAuth client ID and secret at runtime. The project bundles no third-party credentials and never tries alternate clients. A newly registered client may lack access.
2. Create an Antigravity OAuth provider and import Antigravity-Manager JSON. Accept an account, a file containing token.refresh_token or `{"accounts":[{"email":"user@example.com","refresh_token":"replace-me"}]}`. An optional client_id checks binding. Limit each file to 1 MiB and 100 accounts. Batch results distinguish successes from individual failures.
3. Import refreshes tokens, verifies identity and discovers a project via loadCodeAssist. Initialize the account first. File identity, project and oauth_client_key cannot establish authorization. Without client_id use the configured client.
4. Create an Antigravity candidate with a real model and output limits. Fetch the catalog if desired. Clients keep using the three existing endpoints.

Supports text, SSE, aggregated JSON, function tools and history, base64 and data URL images. Preserve response text, all ordered parallel calls in one assistant message and results in the original protocol. After durable storage the gateway sends call_ag_ IDs and restores signatures on the next turn. History binds the access key, provider, account and real model. Restart or payload pruning preserves it. Missing records, changed keys, text or calls and incomplete parallel groups fail. See [provider exceptions](requirements.md#63-strict-conversion-and-provider-exceptions).

Remote image URLs, explicit reasoning, protected thinking history, custom, shell and apply_patch tools, strict mode and disabling parallel calls are unsupported. See [request](../internal/protocol/antigravity_request.go) and [response](../internal/protocol/antigravity_response.go) adapters. Upstream always uses SSE. Before first content, 401 allows one refresh and retry. On 429 use per-account model cooldown from RetryInfo, Retry-After or a minute. Reset via Upstream health. A definitive invalid_grant or repeated 401 requires sign-in again.

Deletion clears current credentials and archives the account. Historical model Authorization headers, payloads and signed tool history remain sensitive. Refresh bodies, refresh tokens and complete import files stay out of model and process logs. IDE account switching is outside scope.

### Codex OAuth accounts

1. Use browser sign-in or obtain auth.json through Codex CLI [file-based authentication](https://learn.chatgpt.com/docs/auth) or compatible codex-deck export. Use a separate session to avoid refresh token contention.
2. Create a Codex OAuth provider and upload files individually or in sequence. Each request is limited to 1 MiB. Format, identity and duplicate errors are reported. Successful import proves readability only.
3. Create a Responses candidate, enter the real model manually and test the virtual model. Catalog fetching and output token limits are unavailable. Clients can use all three endpoints.

SQLite stores credentials and refreshes them on demand without modifying local files. Expiration alone is recoverable. Sign in again to repair invalid authorization. Resetting runtime status cannot repair a revoked refresh token. Manual token editing, copying and export are unsupported.

Disable or delete accounts including the last one. Duplicate user and workspace combinations are rejected. Upload cannot overwrite tokens. Deletion clears current credentials and retains historical links without revoking the OpenAI session. Previous access tokens may remain in model logs.

Codex ignores [specified length and sampling fields](requirements.md#63-strict-conversion-and-provider-exceptions). Details show ignored paths, actual upstream SSE and final client output. Non-streaming clients receive aggregated JSON. Server-side conversation state remains restricted.

## Data and remote access

Protect model-confluence.db, WAL files, downloads and screenshots. They can contain prompts, source code and credentials. Compression offers no encryption. Restrict filesystem access and keep data out of Git.

Use same-origin HTTPS for the console and /api behind a reverse proxy. Remote plain HTTP cannot maintain Secure, SameSite Strict session cookies. Use localhost for development. [Client IP resolution](../internal/httpx/httpx.go) reads X-Forwarded-For only from explicitly trusted peers. Configure the proxy to handle it correctly. Forwarded is currently unsupported.

To reset a forgotten password, stop the service and target the original data directory. This revokes existing administrator sessions.

```powershell
$env:MODEL_CONFLUENCE_ADMIN_PASSWORD = "replace-with-new-password"
./model-confluence.exe admin reset-password --data-dir ./data
```

```bash
MODEL_CONFLUENCE_ADMIN_PASSWORD="replace-with-new-password" ./model-confluence admin reset-password --data-dir ./data
```

## Development and builds

Use the versions in [go.mod](../go.mod), [web/package.json](../web/package.json), the pnpm lockfile and the [release workflow](../.github/workflows/release.yml). Set the initial administrator password as shown in the [README](../README.md#local-development). Install dependencies from the root, then run the appropriate command.

```sh
pnpm --dir web install --frozen-lockfile
pnpm dev
pnpm build
pnpm verify
```

Root dev builds and runs the embedded console. Build writes the binary under build/. For hot reload run `pnpm dev:api` and `pnpm dev:web` in separate terminals. [Vite](../web/vite.config.ts) proxies /api and /healthz. Call model endpoints directly on the backend. Frontend builds write internal/webui/dist. Never edit it manually. Plain Go builds use a placeholder. Use the embedded_ui tag after building the frontend for full distribution. Runtime requires no Node.js.

Local and CI verification run lint, formatting checks, frontend and version tests, a frontend build, Go tests and vet. Use `go test ./internal/<package>` or `pnpm --dir web build` for focused checks. Test affected conversion directions, streams, responses and multi-turn history. Check documentation-only changes through facts, links, commands and diffs.

## Release

[web/package.json](../web/package.json) supplies the version. The compatibility boundary includes published model and management APIs, CLI, environment variables and upgrades of existing data directories. Preserve third-party names, existing hyphenated flags and uppercase environment variables. Apply SemVer to all changes since the last release. Breaking changes require a major increase, compatible additions and deprecations a minor increase, compatible fixes a patch increase. Use the highest applicable level. See [experimental limitations](requirements.md#17-known-gaps-and-compatibility-limits).

Keep both [changelogs](../CHANGELOG.md) current under Unreleased. At release archive entries under the actual date, retain Unreleased and update comparison links. Write matching English and Chinese notes in docs/releases/VERSION.md and docs/releases/VERSION.zh-CN.md, including reciprocal links, user impact, upgrade steps and limitations. From the root run the following with the intended version.

```sh
next_version='<new-version>'
pnpm --dir web bump "$next_version"
pnpm --dir web check:version "v$next_version"
pnpm --dir web test:version
```

The [version tool](../scripts/version.mjs) checks formal versions, nonempty notes and matching release dates. It rejects downgrades and checks tag consistency. Commit the release files together, verify and push to main. Only after explicit release authorization, tag that pushed commit.

```sh
git tag -a "v$next_version" -m "Release v$next_version"
git push origin "v$next_version"
```

Version tags trigger verification of ancestry, release state, notes and version. The workflow builds fresh frontend assets, tests the code, builds embedded archives and multi-platform images and generates checksums. `node scripts/version.mjs notes "$GITHUB_REF_NAME"` joins English and Chinese with a horizontal rule. Attachments upload to a draft before publication as Latest. Retries can resume an unpublished draft. Published releases cannot be replaced. Image publication precedes GitHub publication and is not atomic with it.

The archive starts with 1.9.4. See [GitHub Releases](https://github.com/Sanjeever/model-confluence/releases) for earlier versions. Preserve historical meaning and ship corrections in a new version. Inject credentials only at runtime.
