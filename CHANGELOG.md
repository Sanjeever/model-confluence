English · [简体中文](CHANGELOG.zh-CN.md)

# Changelog

This project follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and [Semantic Versioning](https://semver.org/). See [GitHub Releases](https://github.com/Sanjeever/model-confluence/releases) for versions before 1.9.4.

## [Unreleased]

## [1.11.4] - 2026-12-29

[Release notes](docs/releases/1.11.4.md)

### Added

- Group new requests by explicit client session and access key. Follow each session across models, providers and upstream keys.
- Inspect context size, cache reads and writes, reporting coverage and first-content latency. Compare upstream instructions and tools when cache reads fall.

## [1.11.3] - 2026-12-28

[Release notes](docs/releases/1.11.3.md)

### Added

- Restore Responses text custom tools, local shell and patch calls in JSON and SSE after conversion to Chat or Messages. Preserve calls and results in subsequent requests.
- Carry plain assistant reasoning across protocols and accept completed Responses output in subsequent requests.
- View reported usage, remaining limits and reset times on OAuth accounts and API keys.
- New instances open a setup checklist with links to access keys, provider credentials and model routes.
- Client setup generates Codex, Claude Code, OpenCode, Pi, SDK, cURL and environment examples for a selected virtual model and access key.
- Create multiple virtual models from a provider directory with editable names.
- Fill provider endpoints from a URL and probe the catalogs before saving.
- Model lookup checks distinct protocol directories and reports partial failures.

## [1.11.2] - 2026-12-18

[Release notes](docs/releases/1.11.2.md)

### Added

- Optional Codex OAuth affinity recognizes native session and conversation headers when `X-Session-ID` is absent.
- Attempt details show measured network phases, connection reuse and failure stage. First byte and first content timings now use the individual attempt's start.
- Attempt details distinguish final, partial and missing token usage from the finish reason and stream termination.
- Copy a diagnostic summary from request details without credentials, payloads, configuration names or raw errors.

### Fixed

- Generic SSE routes now delay failover commitment until content, detect interrupted streams, measure first content from events and honor Chat usage preferences.
- Cross-protocol requests reject unsupported fields with JSON paths and preserve explicit Messages parallel tool controls.
- Generic candidates enforce output limits before forwarding and supply missing Messages defaults on pass-through.

## [1.11.1] - 2026-12-17

[Release notes](docs/releases/1.11.1.md)

### Added

- Performance shows TTFT and output tokens per second (TPS) by virtual model, and request details show TPS for completed streaming requests.

## [1.11.0] - 2026-12-17

[Release notes](docs/releases/1.11.0.md)

### Added

- The console follows the system language and supports English and Simplified Chinese. Change it at sign-in or in the administrator menu. The browser remembers your choice.
- Common admin validation and session errors include codes and parameters. New routing decisions and events support both languages. Older records retain their original text.

### Changed

- The console now bundles Geist Mono for monospaced text.
- The README, guides and release notes are available in English and Simplified Chinese.

## [1.10.1] - 2026-12-02

[Release notes](docs/releases/1.10.1.md)

### Added

- Added the OpenCode Go template with three protocol endpoints and session identifiers.

## [1.10.0] - 2026-11-22

[Release notes](docs/releases/1.10.0.md)

### Added

- Live routing shows requests, stages and failover with node filtering.
- Added the ModelScope provider template.

## [1.9.10] - 2026-11-17

[Release notes](docs/releases/1.9.10.md)

### Fixed

- Improved performance and usage queries and cancelled stale requests on filter changes. Startup creates missing analytics indexes.

## [1.9.9] - 2026-11-16

[Release notes](docs/releases/1.9.9.md)

### Fixed

- Groq Chat Completions now accepts assistant history with `reasoning_content` through the gateway’s field adaptation.

## [1.9.8] - 2026-11-11

[Release notes](docs/releases/1.9.8.md)

### Fixed

- Ordinary protocol routes now pass reasoning effort values through for upstream validation.

## [1.9.7] - 2026-11-05

[Release notes](docs/releases/1.9.7.md)

### Added

- Preview routing, inspect saved decisions, run compatibility checks, filter and replay requests, compare payloads, manage log storage, reauthorize accounts, inspect limits and enable optional session affinity.

### Fixed

- Preserved omitted `parallel_tool_calls` when converting between Chat Completions and Responses.

## [1.9.6] - 2026-11-05

[Release notes](docs/releases/1.9.6.md)

### Fixed

- Resolved pagination freezes in health, usage details and OAuth accounts.

## [1.9.5] - 2026-11-05

[Release notes](docs/releases/1.9.5.md)

### Changed

- Redesigned the console, request drawer and configuration editors. Model catalogs now load on demand.

## [1.9.4] - 2026-11-04

[Release notes](docs/releases/1.9.4.md)

### Fixed

- Preserved omitted tool `strict` settings when converting to Responses and updated Tencent Cloud Token Plan endpoints. Reapply the template to update existing providers.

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
