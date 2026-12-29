English · [简体中文](requirements.zh-CN.md)

# Model Confluence requirements and design

The first design was frozen on 2026-08-11. Later decisions appear under the relevant topics. Requirements and acceptance criteria express intent. The implementation, schema and tests establish current behavior. See [operations](operations.md) for commands, [section 14](#14-deferred-features-and-non-goals) for scope and [section 17](#17-known-gaps-and-compatibility-limits) for gaps. Record changes to design decisions with their rationale. An implementation gap neither changes the contract nor authorizes work outside the requested scope.

## 1. Product

Model Confluence is a private AI protocol gateway for Codex, Claude Code and OpenAI-compatible clients. One Go executable embeds a React console and migrations. A local SQLite file holds configuration and traces. The gateway manages multiple providers through virtual models and key pools, converts between Chat Completions, Responses and Messages, and traces routing, payloads, upstream attempts and latency.

Individual models of a provider can differ. Capabilities belong to a candidate's protocol entry. HTTP and SSE support centers on text, image input and client-executed tool loops. Responses is essential for clients using that protocol. Additional client features, including WebSockets, do not expand the contract.

## 2. Deployment boundary

One administrator operates one private instance. The process speaks HTTP on loopback by default. Terminate remote HTTPS at a reverse proxy such as Caddy or Nginx. Only explicitly trusted proxy CIDRs may supply client addresses through forwarding headers. Otherwise use the TCP peer. Section 17 describes current header support.

The [release workflow](../.github/workflows/release.yml) defines binary and container targets. Runtime needs no Node.js. SQLite, WAL and temporary files can live outside the binary. Never share a database across processes or instances.

## 3. Domain model

### 3.1 Access keys

Gateway-issued keys share permissions. Each key has an administrative switch, optional expiration, last-use information and an archive lifecycle. See the [schema](../internal/store/migrations.go). Generation endpoints accept `Authorization: Bearer <key>` or `x-api-key: <key>` and reject conflicting values. Last use is informational. Per-key allowlists, quotas and rate limits are out of scope.

### 3.2 Providers

A provider groups protocol URLs, authentication and keys. Its type is immutable.

- `generic` uses full endpoint URLs, Bearer, x-api-key or a custom header, static headers, a key pool and exact quota exhaustion codes.
- `codex_oauth` uses a fixed Codex Responses backend and ChatGPT accounts for all three client protocols. Enter model names manually. Endpoints, static authentication, tokens and catalogs are not editable.
- Experimental `antigravity_oauth` uses Google accounts and fixed Cloud Code endpoints. All three clients convert through the restricted model to the internal `antigravity` protocol. There is no public Gemini endpoint. Browser sign-in and JSON imports verify identity and project. Runtime OAuth credentials must match the client bound to the refresh token. See [setup](operations.md#antigravity-oauth).

Priority belongs to candidates and expiration to individual keys. [Provider templates](../web/src/providerTemplates.ts) populate forms without verifying or synchronizing providers.

### 3.3 Upstream keys and OAuth accounts

Keep administrator intent separate from expiration, authentication, quota and rate limits. Resetting runtime status preserves the secret and administrative switch. Rotate eligible keys by least recent use, preserving pool order for ties. Switch keys within a candidate on the explicit conditions in section 9. This distributes calls without guaranteeing fairness.

Optional affinity prefers the previous successful key for an explicit `X-Session-ID`, scoped to access key, candidate revision and protocol. It respects capability filters, candidate priority, key eligibility and tool history. Successful requests renew or replace bindings. Failures leave them unchanged. Up to 10,000 bindings live for one hour in memory. Without that header Codex OAuth considers `session_id` then `conversation_id`. Other candidates rotate normally. Upstream cache hits are never guaranteed.

Codex accepts browser sign-in or a native ChatGPT or codex-deck `auth.json`. Empty pools are valid. Reject duplicate active user/workspace identities across the instance. The management API returns account source, identity, expiry, last refresh and status. JWT decoding supplies metadata without verifying signatures or proving model access. Antigravity import refreshes tokens, checks Google identity and discovers a real project. External file metadata alone cannot establish identity.

Both providers use authorization codes with PKCE S256, single-use state, an administrator-bound session and a temporary loopback listener. [Manual callbacks](operations.md#browser-sign-in) validate the URL and state without visiting the URL. Exchange codes only at the configured provider. Do not echo invalid callback URLs. Expire, cancel or complete each flow once and clear its in-memory secrets.

SQLite stores current credentials. Serialize refresh per account without holding database transactions across network calls. Check credential revision, archive status and administrator settings before writing. Permanent authentication failure requires reauthorization. Reauthorization must preserve identity, ID, name, administrator state and history. Reject stale writes. Deletion clears current credentials and archives the account without revoking the provider session or rewriting historical payloads. Show the last reported limits, source request, model and time. Missing signals remain unknown.

### 3.4 Virtual models and candidates

Clients use an exact virtual model name. Each ordered candidate identifies one provider and real model, its enabled state, default and maximum output tokens and ordered protocol entries. Entries declare streaming, tools, parallel calls and Chat stream usage. See [catalog types](../internal/store/catalog.go). Legacy `effort_levels` no longer restrict ordinary routing.

Codex uses Responses only and stores zero for both hidden output limits. Antigravity uses its own protocol, enforces limits and rejects explicit effort. Catalogs load on demand and do not prove access or create routes.

Filter by capability first. Select the highest priority eligible candidate, then prefer a matching client protocol within it. Otherwise follow that candidate's fallback order. A lower priority candidate cannot win simply by avoiding conversion.

## 4. Public API

| Method and path | Contract |
| --- | --- |
| `POST /v1/chat/completions` | OpenAI Chat Completions, JSON or SSE |
| `POST /v1/responses` | OpenAI Responses, HTTP or SSE |
| `POST /v1/messages` | Anthropic Messages, JSON or SSE |
| `GET /v1/models` | OpenAI-compatible virtual model list |
| `GET /healthz` | Public process and SQLite availability check |

All model routes require authentication. Unknown models fail explicitly without a default. The model list should include enabled virtual models with configured candidates regardless of transient availability. Health checks never probe upstream or disclose configuration.

## 5. Protocol routing matrix

| Inbound / upstream | Chat Completions | Responses | Messages |
| --- | --- | --- | --- |
| Chat Completions | Pass through | Convert both ways | Convert both ways |
| Responses | Convert both ways | Pass through | Convert both ways |
| Messages | Convert both ways | Convert both ways | Pass through |

Pass-through replaces authentication and model names, merges static headers, collects usage and traces the call. Restore the virtual name on responses. Preserve other payload semantics, statuses, unknown fields and stream events wherever possible. Keep client, proxy chain and CDN headers in inbound logs and [filter them upstream](../internal/gateway/handler.go).

## 6. Conversion boundaries

### 6.1 Required capabilities

Support streaming and non-streaming text, multi-turn user and assistant messages, initial instructions, client tools and results, parallel calls, output limits, shared sampling and stop settings, equivalent tool choices, finish reasons, usage and cache metrics. Translate text and tool deltas, termination and errors. Display representable plain reasoning separately from guarantees about reasoning history.

- Fold initial system, developer and instruction messages into the target's highest priority area in order. Reject mid-conversation priority changes.
- Preserve equivalent auto, none, required and named tool choices. Normalize Responses function, custom, shell and apply_patch client tools, restoring their types where required. For Chat or Messages tools converted to Responses, encode omitted `strict` as false and preserve explicit Chat values. See [tests](../internal/protocol/request_test.go).
- Preserve the original effort string across `reasoning_effort`, `reasoning.effort` and `output_config.effort`. Providers decide validity and meaning. Do not map aliases or nearby levels. Record the requested value and inspect the upstream payload for the actual value.
- Generic candidates check positive integer output limits against the configured maximum before forwarding. Fill missing Messages limits from the candidate default, including on pass-through. Codex ignores output limits as described in section 6.3.

### 6.2 Images and exclusions

Preserve the order of text and image URLs, data URLs and base64 images. Cross-protocol conversion excludes private file IDs. Chat and Responses support auto, low and high detail. When targeting Messages, omit absent or auto detail. Reject low and high before forwarding.

Exclude audio, video, files, structured output, JSON Schema response formats, hosted search, computer use, code execution, image generation and remote MCP. No round-trip guarantee applies to proprietary reasoning, encrypted content or thinking signatures. Responses conversion is stateless. Accept `store:false` and reject requests requiring previous response IDs, conversations, background work or stored state. Logs cannot serve as conversation storage. Pass-through does not add WebSocket, compaction, prompt template, Batch or Files endpoints.

### 6.3 Strict conversion and provider exceptions

Reject unsupported or unknown non-null fields before forwarding with HTTP 400 and JSON paths. Treat null as unset. [Field validation](../internal/protocol/validate_request.go) leaves tool schemas and arguments opaque. Conversion to Messages rejects `strict:true` and maps explicit parallel controls inversely to `disable_parallel_tool_use`. Preserve source-only version and beta headers and cache hints on pass-through. In conversion log ignored cache paths and retain original headers for review. Never fabricate protected reasoning.

For Groq Chat Completions on `api.groq.com`, adapt assistant history from `reasoning_content` to `reasoning`, preferring an existing value. Modify the selected upstream copy only. Preserve the original for logging and fallback. See [gateway tests](../internal/gateway/handler_test.go).

Antigravity stores original model parts, call IDs and thoughtSignature in independent tool history. Emit normal tool IDs only after valid completion and durable storage. Recover the complete ordered response on the next turn using the same access key, provider, account and model. Require unchanged response text, tool names, arguments and parallel call order. Missing history must fail before forwarding. Restart and payload removal preserve this history. Never synthesize signatures or accept protected state from the client.

Codex ignores only the [specified parameters](../internal/codex/request.go), including length and sampling controls. Log ignored paths per attempt and retain the original for fallback. Force streaming and disable storage after rejecting active previous response IDs, conversation, background or storage requests. Preserve accepted same-protocol extensions, history and encrypted reasoning. Never inject tools or personas or override tool choice and parallel controls. Honor inbound Chat usage preferences. [Tests](../internal/codex/request_test.go) bound this exception.

## 7. Conversion architecture

Same-protocol traffic bypasses the canonical model. Cross-protocol traffic uses a restricted typed representation and canonical stream events. Never copy arbitrary unvalidated fields across protocols. Match calls and results statelessly within the supplied context using safe IDs. Pass-through preserves upstream object IDs. Conversion should create IDs suitable for the target and log both IDs. Return virtual model names to clients and keep upstream identities in administrative traces. Each request gets a unique response header ID shared by all attempts.

## 8. Streaming and cancellation

Buffer headers and metadata until the first text, reasoning or tool content, or a valid end event. A heartbeat can commit HTTP 200 without preventing failover. After content, never append a second upstream response. Require Chat `[DONE]`, Messages `message_stop` or Responses `response.completed` / `response.incomplete`. Premature EOF and upstream error events fail the stream. On disconnect cancel upstream, retain partial payloads and mark the request cancelled.

Codex always uses SSE. Build non-streaming JSON from terminal responses and actual output_item.done events. Accept response.completed and valid response.incomplete results. Treat response.failed, errors and premature EOF as failures. Buffer initial metadata and send heartbeats after commitment. Once committed, report errors in the client protocol and close.

## 9. Upstream failure and failover

Automatic replay requires a recognized recoverable condition before commitment.

| Condition | State and action |
| --- | --- |
| 401 | Persist invalid authentication and try the next key |
| 403 or ordinary 402 | Keep state and try another key, then candidate |
| 402 or 429 with an exact configured quota code | Persist quota exhaustion and try the next key |
| Other 429 | Honor Retry-After or cool down for 60 seconds, then use another eligible key |
| Connection failure, timeout or 5xx | Keep key eligibility and try another candidate |
| Ordinary parameter 4xx | Return the error in the client protocol |
| Structured model_not_found or model_not_supported | Mark candidate misconfigured until reset and continue |
| Invalid JSON or SSE on 2xx | Fail the candidate before commitment or end the committed stream with an error |

Classify quotas by exact structured codes. Do not infer exhaustion from message text. Restore eligibility when a reliable recovery signal allows it or after administrator intervention. Separate persistent key and candidate failures from temporary in-memory cooldowns. Use one probe and bounded exponential backoff. See [gateway](../internal/gateway/handler.go) and [routing](../internal/store/routing.go). In-flight requests retain their configuration snapshot. Stale outcomes cannot affect later revisions or reactivate disabled entities.

Codex classifies structured SSE failures even on HTTP 200. Allow one pre-content refresh and retry on 401, logging each attempt separately. Persistent 401 invalidates authentication. For usage_limit_reached honor resets_at or resets_in_seconds when available. Ordinary rate limits use Retry-After.

Antigravity classifies HTTP and SSE errors together. Allow one pre-content 401 refresh. Confirmed invalid_grant invalidates credentials. Client configuration issues, network errors and 5xx do not permanently disable accounts. Apply 429 cooldown per account and model using RetryInfo, Retry-After or one minute. Preserve cooldowns across a normal refresh and clear them on administrator reset. Require a known finishReason before EOF.

## 10. Error responses

Gateway and converted errors use the inbound protocol, with a request ID and appropriate pre-commit HTTP status. After commitment emit a supported error event and close. Log raw upstream status, headers and body on the attempt. Never hide failures, invent content or silently route to unconfigured models.

## 11. Request history and logs

### 11.1 Records

A request represents one inbound call and owns one attempt per upstream call. Record the original client request, actual upstream request, original upstream response and final client response. Preserve status, headers, bodies and ordered SSE events. Per-chunk timestamps are optional.

**Private audit exception.** Authorized model traffic retains raw inbound and upstream credentials, cookies and content in unencrypted SQLite. The console initially masks sensitive headers and allows an administrator to reveal them. The management API returns plaintext. Treat databases, snapshots and downloads as copies of credentials, prompts and source code. Compression provides no encryption.

Exclude OAuth refresh requests, token exchange responses and complete auth files from model and process logs. Access tokens used for model generation remain subject to the audit policy. For missing or invalid access keys, store minimal security events containing time, IP, user agent, endpoint and reason. Never retain full unauthorized bodies or credentials. On startup mark abandoned in-progress requests and attempts failed.

### 11.2 Metadata

Preserve the request ID, status, access key, client address, user agent, virtual model, inbound endpoint, protocol, streaming mode and reasoning effort. Each attempt records its position, provider, candidate, key, real model, protocol, endpoint, transport mode, ignored paths, HTTP outcome, errors, usage and timings. Retain names as snapshots. Client stream mode and actual upstream transport can differ. For example, non-streaming Codex records raw upstream SSE on the attempt and final JSON on the request. See [log storage](../internal/store/logs.go).

### 11.3 Token accounting

Attempt diagnostics record known finish reasons and terminal events separately from usage. Usage is reported when final counters arrive, partial when only interim counters arrive, or missing when none arrive. A terminal event alone does not establish final usage. Keep original usage when available and normalize uncached input, cache reads, cache writes, output, reasoning within output and total. Unknown per-call values stay null. Never estimate with local tokenizers. Derive missing totals only from known upstream components. Protocol-required zero values and aggregate zero totals do not prove a provider reported zero. Where supported, request Chat streaming usage for logging and forward additional usage chunks only when requested by the client.

### 11.4 Latency

Measure total time from full receipt to the last successful client write or detected disconnect. First content ends at the first semantic text, reasoning or tool delta sent to the client. Exclude headers, metadata and heartbeats. Each attempt measures its own first response byte and upstream content. [Transport tracing](../internal/gateway/transport.go) records available DNS, TCP, TLS, write and first-byte wait times, connection reuse and the failure stage. Older records retain their original timing semantics. Throughput (TPS) is output tokens divided by the time after first content, measured only for completed streaming requests with reported positive output tokens and total time later than first content. Performance groups TTFT and TPS by virtual model, takes percentiles of per-request values and shows sample counts.

### 11.5 Retention

Full payloads are retained by default. Configured retention removes expired finished bodies, headers and error details, marks them pruned and preserves structured metrics. Expired minimal security events can be deleted. Skip active work as described in the retention target. See section 17 for the automatic cleanup gap. Explicit administrative cleanup can also delete history in a selected range. Keep independent tool history intact. See [runtime settings](operations.md#runtime-settings).

## 12. Management console

Use React, TypeScript, shadcn/ui, React Hook Form and TanStack Query and Table. Use Tailwind and [semantic colors](../web/src/styles.css), neutral surfaces, subtle borders, black and white actions and limited orange accents. Pair status colors with text. Prioritize desktop and tablet workflows. Follow system appearance by default and persist manual light or dark choices.

The console follows the browser language, selecting Simplified Chinese for Chinese locales and English otherwise. Sign-in and the administrator menu expose both choices and the system default. Store preferences in the browser. Preserve protocol names, JSON fields, error codes, user content and upstream text. Translate common session and validation errors using `error_code` and optional `error_params`, retaining the original `error`. New routing snapshots expose `reason_code`, `action_code` and protocol mismatch codes. Display original text for older entries and unknown errors.

### 12.1 Sign-in

OAuth validation, asynchronous login status and individual account import failures use the same error codes and parameters as other administrator operations. The loopback callback page provides a brief message in both languages.

Initialize the administrator from a flag or environment variable on an empty database. Persist a password hash. Use Secure, SameSite Strict cookies with an HttpOnly session cookie and readable CSRF cookie. Validate CSRF on writes. Expire sessions after 24 idle hours or seven days total. Password change or offline reset revokes sessions. Limit failures per trusted client address to five in fifteen minutes, in memory, resetting on success. There is no email or browser recovery.

### 12.2 Navigation

An incomplete setup opens Client setup from the root URL. The checklist tracks active access keys, enabled providers with credentials and enabled routes with candidates. These checks do not test upstream availability. Snippets use an explicitly selected key and virtual model. Only the selected key is fetched for this page. The example URL is editable and does not change the instance used by admin tests.

Provide Performance, Live routing, Requests, Usage, Upstream health, Providers, Model routes and Access keys. The account menu manages language, appearance, password and sign-out.

Performance counts requests by creation time, calculates success over finished requests and uses successful samples with measured latency for percentiles. Rows grouped by virtual model show success rate and TTFT and TPS percentiles. Usage groups reported tokens for successful requests by UTC date and final route. Local date filters can span UTC dates. See [analytics tests](../internal/store/analytics_test.go).

Live routing tracks requests in memory after logging starts, shows the actual upstream after an attempt is recorded and follows failover. Streaming means a semantic text or tool delta was written successfully. Non-streaming requests may receive or aggregate upstream data. Session-protected endpoints return metadata only. Persisted completions appear in the recent list until expiry or deletion. Restart clears this view. See [gateway tests](../internal/gateway/live_routing_test.go) and [API tests](../internal/app/live_routing_test.go).

### 12.3 Requests

Client sessions group new requests by a digest of access key ID, header name and explicit client identifier. Grouping is independent of affinity, survives restart and payload pruning, and adds no state to protocol conversion. Permanent deletion removes the corresponding history. Session queries read request metadata and the last attempt, counting usage once per request. Comparisons span page boundaries but stop at failed, cancelled or pending requests. The optional comparison of retained instructions and tool definitions returns change flags without payload text. See [session diagnostics](operations.md#session-cache-diagnostics) and [API tests](../internal/app/sessions_test.go).

Sort newest first. Keep server pagination and date, ID, key, status, provider, virtual or real model and protocol filters in the URL and query key. Match upstream attributes on one attempt, including failed attempts. Match names exactly. Load metadata first and open details in a wide drawer preserving the list state. Use the timeline to select each payload, compare JSON, inspect SSE, view usage and timings, reveal masked headers and copy or download data. Completed streaming requests show their single-request TPS. Search within a payload only. Replay edits use current configuration and the original key identity with linked records. See [operations](operations.md#console-and-client-requests).

### 12.4 Configuration

Configuration validation, catalog queries, replay and cleanup use structured admin errors. New compatibility failures retain the original message and optional translation metadata in the check history. Existing results without codes retain their original messages.

Use reloadable provider and route editors with unsaved-change confirmation. Reorder candidates on the left and configure the selection on the right. Short forms use dialogs. Reflect saves in the page. Manage key expiry, activity, archival and last use. Support generic provider settings and key pools, OAuth import, sign-in, reauthorization, status and deletion. Do not offer OAuth file editing or export.

Run connectivity and compatibility checks through actual routing and logging. Include text, two rounds of tool calls and parallel calls. Echo test arguments locally without executing external tools. Show recent results, actual upstreams and request IDs. Each result applies to the tested configuration only. Archive referenced configuration and preserve names. Reject removal of providers or endpoints still referenced by routes.

## 13. Configuration, security and runtime

[Configuration code](../internal/config/config.go) defines defaults and validation. Separate connection, response header and read-idle limits. No total generation deadline or application-level response size cap applies. Enforce the request size limit. Serve the console and API on one origin without CORS. Use SQLite WAL and UTC, showing times in the browser time zone. Run embedded migrations transactionally for new and existing databases.

Fail explicitly on configuration and logging failures. Establish request and attempt rows before contacting upstream. Propagate context cancellation on disconnect and shutdown. Process diagnostics go to stdout or stderr through slog. Keep payloads in SQLite and out of normal runtime logs.

## 14. Deferred features and non-goals

Filtered JSONL export with complete attempts and a dedicated security-event viewer remain frozen. Neither is authorized by this design. An eventual export would carry the same sensitive payloads.

Long-term exclusions include multiple users, teams, tenants, RBAC, access-key restrictions, billing, price estimates, time series and alerts, CSV, automatic catalog sync, provider plugins, configuration import or export, automated backup and restore, external databases, horizontal scaling, high availability, cross-origin model calls, live tailing, console cancellation and a full mobile editor.

## 15. Performance targets

Target 50 simultaneous streams and 20 sustained short requests per second on one ordinary personal server, excluding upstream latency. Return lists without payloads and avoid holding an entire stream before forwarding. Audit copies may still grow with response size. These capacity targets have no benchmark guarantee.

## 16. Acceptance targets

Select relevant checks for the change. [Request tests](../internal/protocol/request_test.go), [stream tests](../internal/protocol/stream_test.go), [gateway tests](../internal/gateway/handler_test.go) and store tests establish specific behaviors.

1. Build an embedded executable on Linux and Windows. Initialize an empty directory and restart without reinitializing.
2. Sign in, change credentials, sign out and configure access keys, providers, pools, virtual models and protocol capabilities. New requests should see changes without restart.
3. Exercise JSON and SSE in all nine combinations. Exercise multi-turn tools in all six conversions, including parallel calls. Verify three consecutive client tool rounds for Codex Responses to Chat and Claude Code Messages to Chat or Responses. Cover accepted images, same-protocol extensions and pre-call rejection of unsupported state, modalities, reasoning and unknown fields.
4. Check key switching, nonpermanent 403 handling, candidate failover, commitment boundaries, disconnects and partial records.
5. Inspect request and attempt history, all four payloads, accounting, timings, filters, persistence and the limited security records for unauthorized traffic.

## 17. Known gaps and compatibility limits

These findings describe current implementation boundaries. Keep the design targets above when addressing gaps.

### 17.1 Implementation gaps

| Area | Current behavior and evidence |
| --- | --- |
| Input accounting | [Chat and Responses](../internal/protocol/stream_decode.go) retain input inclusive of cache reads. [Session context](../internal/store/sessions.go) uses that total directly, adds reported reads and writes to Messages input when both are known, and restores deducted Antigravity reads. Older usage summaries still aggregate the stored input field across protocols. |
| Reasoning | [History tests](../internal/protocol/reasoning_test.go) cover assistant text in Chat `reasoning_content`, unsigned Messages `thinking` and plain Responses summaries across all six conversions. Responses also accepts `reasoning_text` content. Providers that require signed or encrypted history may reject these representations. |
| Protected content | Messages response conversion omits signatures, redacted thinking and signature deltas. Responses extracts plain summaries, leaving encrypted content uninterpreted. |
| Special tools and IDs | Responses clients can use text custom tools, local shell and apply_patch with Chat and Messages. [Gateway tests](../internal/gateway/special_tools_test.go) cover JSON, SSE and the next turn. Special arguments are assembled and validated before emitting typed events. Grammar constraints, hosted environments and ambiguous names are rejected. Conversion to Responses shortens call IDs over 64 characters consistently within the request, avoiding collisions. Other IDs can be reused and separate source and target log fields are missing. |
| Recovery | Generic 429 honors Retry-After. Generic exhausted keys require reset or replacement. Codex recognizes structured reset times. Classification supports exact nested error.code or error.type and top-level code or type. |
| Model list | [Listing](../internal/store/routing.go) selects enabled unarchived models without checking candidate existence. |
| Error tracing | Authentication and body read errors can precede request ID creation. Read errors may return plain HTTP text. |
| Finalization | Some post-call writes and status errors remain unchecked. Raw HTTP status lines and independent upstream effort are missing. Ordinary non-streaming calls store raw usage. Ordinary streams and Codex merge metrics. Antigravity retains usageMetadata. Original events remain in unpruned payloads. |
| Automatic cleanup | [Retention](../internal/store/retention.go) checks the parent request only. It can prune an unfinished attempt if the parent has ended. [Manual cleanup](../internal/store/storage.go) checks both. |
| Proxies and shutdown | [IP resolution](../internal/httpx/httpx.go) accepts only trusted X-Forwarded-For. [Shutdown](../cmd/model-confluence/main.go) is bounded but process signals do not immediately cancel every request context. |

### 17.2 Provider validation limits

- [Codex tests](../internal/gateway/codex_test.go) cover local authentication, refresh, three inbound protocols, streaming, aggregation, multi-turn function tools and failure paths using mocks. Dedicated live account acceptance remains outstanding.
- [Antigravity tests](../internal/gateway/antigravity_test.go) and [history tests](../internal/store/antigravity_tools_test.go) cover the adapter and signature storage. A [historical live run](https://github.com/Sanjeever/model-confluence/commit/bfa71f6f409ff8d02497d022abff228c935ae47d) succeeded for one account and gemini-3-flash on Chat Completions, with two signed tool turns and a final answer in each mode. Those six calls establish no broader compatibility.
- [OAuth tests](../internal/gateway/oauth_login_test.go) cover local flows, PKCE, exchange, session isolation, cancellation, timeout and save failure. [Reauthorization](../internal/store/oauth_relogin.go) has store tests but lacks live acceptance. One manually relayed Antigravity callback on sg1 verified login, identity and project discovery only. No device codes or public callback service are provided.
- Treat provider observations as evidence for specific fields. For example, Volcengine Ark Messages cache_creation_input_tokens indicates cache writes. Never infer another protocol's missing metrics or reasoning history from it.
