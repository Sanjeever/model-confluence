[English](requirements.md) · 简体中文

# 模汇（model-confluence）产品需求与设计

本文档维护产品边界、领域契约、架构约束和已接受的安全取舍，作为后续设计与开发的依据。首版于 2026-08-11 冻结；后续明确采用的能力和决策在对应章节维护，不与发布版本号逐次绑定。

正文的「必须」「禁止」及验收条目表达设计要求，不代表实现已经全部满足。冻结的规划能力集中在第 14 节；已确认的实现差距集中在第 17 节。当前实现行为以代码、schema 和相关测试为依据，运行步骤与配置默认值见 [运行与开发](operations.zh-CN.md)。

发生冲突时，区分过时的实现描述与仍有效的设计约束；实现缺口不能自动成为新契约，设计要求也不授权 Agent 顺手补齐功能。重大决策变化应在相关章节保留原因与适用边界，不必为局部实现另建 ADR 或维护一份重复的字段表。

## 1. 产品定义

模汇是一款面向个人私有部署的 AI 协议网关。它以单个 Go 可执行文件发布，内嵌 React 管理后台，使用外部 SQLite 文件持久化配置与日志，为 Codex、Claude Code 和 OpenAI Chat Completions 兼容工具提供统一入口。

首版只解决三件事：

- 用虚拟模型和上游密钥池统一管理多个 AI 供应商；
- 在 OpenAI Chat Completions、OpenAI Responses、Anthropic Messages 三种协议之间进行双向转换；
- 完整记录请求路由、转换、上游尝试、响应与延迟，提供单请求追踪界面。

协议能力必须配置到「真实模型候选的协议入口」一级：同一供应商的不同模型可能提供不同的协议或能力，仅在供应商一级配置会让路由错误地假设所有模型都能接收同一种请求。

客户端兼容范围是 HTTP 与 SSE 的文本、图片输入和工具核心循环，因此必须保留 Responses 入口；WebSocket 不在支持范围。客户端产品的额外能力不自动扩大网关契约。

## 2. 用户与部署边界

- 仅面向单管理员、个人私有实例，不实现用户、团队、租户和角色体系。
- 远程访问经 HTTPS 反向代理，TLS 由 Caddy、Nginx 等反向代理终止；应用自身只提供 HTTP，本机可直接使用 localhost。
- 本机部署默认仅绑定回环地址；远程访问通过反向代理，实际监听配置见运行与开发文档。
- 只有显式配置的可信代理 CIDR 才能提供可信的 `Forwarded` 或 `X-Forwarded-For` 信息；其他请求使用 TCP 对端地址。
- 二进制与容器发布目标由发布工作流维护，用户选择对应平台产物；运行不依赖 Node.js。
- 发布物只有一个可执行文件。运行时允许产生 SQLite、WAL 和必要的临时文件；前端资源和数据库迁移必须嵌入可执行文件。
- 不支持多个进程或多个实例共享同一个 SQLite 数据库，也不做横向扩容。

## 3. 名词与数据关系

### 3.1 访问密钥

网关签发给 Codex、Claude Code 和其他客户端使用的入站密钥。所有访问密钥权限相同，不配置模型白名单、供应商白名单、配额或速率限制。

访问密钥具有独立启停、可选过期时间和归档生命周期。最后使用信息用于管理观察，不构成权限或配额限制；字段与持久化定义见 [schema](../internal/store/migrations.go)。

三个生成端点均接受 `Authorization: Bearer <key>` 和 `x-api-key: <key>`。两种头同时存在且值不一致时拒绝请求。

### 3.2 供应商

供应商表示一组共享鉴权方式、上游密钥池和协议端点的 HTTP 服务。

供应商类型创建后不可转换。普通供应商（`generic`）配置鉴权方式（Bearer、`x-api-key` 或自定义头）、静态头、各协议完整请求 URL、密钥池和额度耗尽错误码精确列表。

Codex OAuth（`codex_oauth`）使用固定 Codex Responses 后端和 ChatGPT OAuth 账号池，不开放协议端点、静态鉴权和令牌编辑。三个客户端入口均可路由到该 Responses 上游。真实模型名手工填写，不拉取模型列表。

Antigravity OAuth（`antigravity_oauth`）是实验性原生供应商，使用 Google OAuth 账号池及固定 Cloud Code 内部接口。三个客户端入口均经受限规范模型转换到内部 `antigravity` 上游协议，不增加公开 Gemini API，不作为 Messages 或 Responses 透传。账号通过浏览器登录或 JSON 导入建立，验证身份及查询项目；OAuth 客户端凭据只在运行时注入，且必须与 refresh token 绑定一致。使用条件和操作见[运行说明](operations.zh-CN.md#antigravity-oauth)，已验证范围见第 17 节。

优先级属于虚拟模型的候选顺序，过期时间属于每一把上游密钥，不设供应商全局优先级、模型映射或过期时间。管理后台提供配置模板以减少手工录入，具体模板与端点以 [模板定义](../web/src/providerTemplates.ts) 为准；模板不代表实时验证或自动同步。

### 3.3 上游密钥

每把上游密钥有独立的管理员启停、过期时间和运行状态。鉴权失效、额度耗尽与限流状态不能覆盖管理员意图；管理员可以重置运行状态，但不会改变密钥原文或启停状态。

密钥池按最久未使用轮询，时间相同保持池内顺序；明确的鉴权、限流或额度错误才在同候选内切换下一把。此规则用于分散调用，而非配额保证或并发公平性承诺；使用时间的维护以 [路由实现](../internal/store/routing.go) 为准。

可选会话粘性通过 `X-Session-ID` 在同一候选及协议入口内优先使用该会话上次成功的密钥，不改变候选优先级、能力校验或 Antigravity 历史绑定。绑定按访问密钥与候选配置版本隔离，成功请求续期一小时，最多一万条；无标识时沿用轮询。不可用密钥仍被过滤，安全切换成功后重绑，失败请求不更新绑定；重启清空。开启方式见运行说明，不承诺供应商缓存命中。

Codex OAuth 账号通过浏览器登录，或管理员上传原生 ChatGPT `auth.json`、codex-deck 导出文件建立。允许空账号池和删除最后一个账号；同用户、工作区的未删除账号在实例内拒绝重复添加。管理 API 返回来源、身份、令牌到期、刷新时间及运行状态，不返回原始文件或令牌。JWT 解码用于元数据，不验证签名，也不代表模型调用权限已验证。

两个 OAuth 供应商的浏览器登录统一使用授权码、PKCE S256 和临时回环回调。登录会话绑定发起的管理员会话及供应商，`state` 随机且只能消费一次。令牌交换不阻塞取消；取消、到期或管理员会话失效后不得保存账号，保存时须确认供应商仍存在且类型一致。临时秘密只保存在内存，结束后清除并释放端口，不修改用户本地凭据。端口、时限及部署方式见[浏览器登录](operations.zh-CN.md#浏览器登录)。

管理员可在原登录弹窗中提交完整回调 URL，供远程及 Docker 部署使用；管理 API 要求管理员会话和 CSRF，校验登录归属及 URL 的 scheme、host、port、path、单一 `state`、授权码和提供的 issuer。后端只解析 URL，不访问输入地址；仍向固定供应商端点发送授权码与原 PKCE verifier。手动提交与自动回调共享一次性校验和状态锁，不能重复交换或重复保存。无效 URL 的错误不回显原文；完整地址及授权码不进入日志或持久化会话。

当前凭据保存在 SQLite。请求前按需提前刷新，每个账号串行执行，进入锁后重读当前凭据；刷新网络请求不持有事务，写回按凭据版本及活动、启用状态检查。刷新不改变管理员启停。确定性刷新失效持久标记 `auth_invalid`；网络故障、取消和 5xx 不永久淘汰账号。已过期 access token 仍可通过刷新使用。刷新与旧模型调用的状态回写均不能覆盖新配置或已删除账号。

删除清空当前 OAuth 凭据并归档账号，保留身份和日志引用。删除不撤销上游会话、不删除用户本地源文件；既有历史载荷仍按保留策略存储，可能包含旧 access token。鉴权失效可原位重新登录，校验相同 Codex 用户/工作区或 Antigravity 用户/项目后按凭据版本替换，保留账号 ID、名称、管理员启停与历史关联；登录期间配置变化则拒绝保存。状态重置不能修复失效凭据。

账号展开区展示最近上游响应中的额度/限流头及观测时间、真实模型、来源请求。字段按上游原文展示，没有信号时显示未知，不从本地 Token 推算剩余额度，也不主动轮询供应商私有额度接口。历史观测不表示当前保证可用。

### 3.4 虚拟模型与候选

客户端只请求虚拟模型名。每个虚拟模型包含一个有序候选列表，每个候选指向一个供应商和真实模型名。

候选配置管理员启停、输出 Token 默认值与上限，以及有序的协议入口。每个入口声明流式、工具、并行工具和 Chat 流式 usage 能力，使路由可以在调用前匹配请求。推理强度原值交由上游校验，已有 `effort_levels` 配置不再参与普通协议路由筛选。字段定义见 [Candidate 与 CandidateProtocol](../internal/store/catalog.go)。

Codex 候选仅允许 Responses 上游协议。两个输出 Token 字段保存为 0，不表示输出长度控制或 Token 上限，管理界面隐藏这些配置。普通候选继续使用原配置规则。

Antigravity 候选仅使用内部 Antigravity 入口，执行候选默认输出 Token 与上限，不声明显式推理强度。模型目录由管理员主动拉取，不自动同步路由，也不构成账号权限证明。

路由先按当前请求需要的能力过滤不合格候选，再按候选顺序选择。候选优先级高于“避免转换”：先选择最高优先级的合格候选，再在该候选内部优先使用与客户端相同的协议；没有同协议入口时，使用候选配置的协议后备顺序。

## 4. 对外 API

所有模型 API 都需要访问密钥鉴权。

| 方法 | 路径 | 客户端协议 | 支持范围 |
| --- | --- | --- | --- |
| POST | `/v1/chat/completions` | OpenAI Chat Completions | 流式与非流式 |
| POST | `/v1/responses` | OpenAI Responses | HTTP 与 SSE，不支持 WebSocket |
| POST | `/v1/messages` | Anthropic Messages | 流式与非流式 |
| GET | `/v1/models` | OpenAI 兼容模型列表 | 返回已启用虚拟模型 |
| GET | `/healthz` | 最小健康检查 | 无需鉴权 |

`/healthz` 只检查进程已经启动且 SQLite 可访问，不探测上游，也不返回供应商配置。

模型列表用于展示管理员启用且有已配置候选的虚拟模型，不以实时健康筛选，避免临时限流或故障冷却导致列表闪烁。当前列表查询与候选存在性要求的差距见第 17 节。

请求中的模型名必须精确匹配虚拟模型，不存在时明确报错，不使用默认模型或原样透传兜底。

## 5. 协议路由矩阵

| 客户端端点 | 客户端协议 | 上游协议 | 行为 |
| --- | --- | --- | --- |
| `/v1/chat/completions` | Chat Completions | Chat Completions | 治理式透传 |
| `/v1/chat/completions` | Chat Completions | Responses | 双向转换 |
| `/v1/chat/completions` | Chat Completions | Messages | 双向转换 |
| `/v1/responses` | Responses | Responses | 治理式透传 |
| `/v1/responses` | Responses | Chat Completions | 双向转换 |
| `/v1/responses` | Responses | Messages | 双向转换 |
| `/v1/messages` | Messages | Messages | 治理式透传 |
| `/v1/messages` | Messages | Chat Completions | 双向转换 |
| `/v1/messages` | Messages | Responses | 双向转换 |

治理式透传仍会替换上游鉴权、将虚拟模型名改为真实模型名、合并供应商静态头、采集 usage、记录日志，并在客户端响应中把模型名改回虚拟模型名。除此之外，请求体、响应状态、响应体和流式事件尽量保持上游原样。

入站客户端来源、代理链与 CDN 请求头保存在入站日志，转发上游时过滤，避免混入与网关出口无关的访问上下文。各供应商共用此规则，具体过滤范围见 [请求头转发](../internal/gateway/handler.go)。

## 6. 转换能力边界

### 6.1 必须支持

- 流式与非流式文本；
- 多轮 user/assistant 消息；
- 对话开头的 system/developer/instructions；
- 客户端执行型工具定义、工具调用与工具结果；
- 并行工具调用；
- Responses 的 `function`、`custom`、`shell` 和 `apply_patch` 客户端执行型工具；
- 最大输出 Token；
- `temperature`、`top_p`、停止序列等三协议有明确公共语义的参数；
- `auto`、`none`、`required` 和指定工具等可等价表达的工具选择；
- 停止原因；
- usage 与缓存 Token；
- 可表达的明文 reasoning/thinking 输出，区分输出展示与历史往返；
- 推理强度字符串原值传递；
- 文本增量、工具调用增量、结束和错误事件的 SSE 转换。

Responses 的 `custom`、`shell` 和 `apply_patch` 在目标协议中规范化为具名客户端工具，响应时还原为客户端需要的类型。

Chat Completions / Messages 的工具定义转换到 Responses 时，未声明 `strict` 的工具显式设置 `strict:false`，避免目标端按默认严格模式校验原 schema；Chat Completions 显式提供的 `strict` 值继续保留。依据见 [转换测试](../internal/protocol/request_test.go)。

各厂商对推理强度的取值和语义定义不同，网关不维护档位白名单，不做就近映射或别名转换。同协议保留原字段；Chat Completions、Responses 和 Messages 跨协议时，在 `reasoning_effort`、`reasoning.effort` 与 `output_config.effort` 之间转换字段位置并保留字符串原值，由上游判断是否支持，不承诺相同字符串在不同厂商间语义等价。此规则不扩展 Antigravity 专属适配器的能力。使用记录保存客户端请求值，实际发送值可从上游请求载荷查看。

OpenAI 的 system/developer 与 Anthropic 顶层 system 不完全等价。首版只允许对话开头的高优先级指令，按原顺序折叠到目标协议的最高优先级指令区；对话中途出现 system/developer 指令时拒绝。

当客户端没有提供最大输出 Token，而目标 Messages 入口要求该值时，使用候选配置的默认值。客户端值超过候选上限时，应在调用上游前拒绝；当前执行范围见第 17 节。

### 6.2 图片输入与明确不支持跨协议转换

跨协议请求支持图片输入，三种协议中的图片 URL、data URL 和 base64 图片在规范模型中统一表示，并保留图片与文本的顺序。跨协议不支持供应商私有的 `file_id` 图片引用。

Chat Completions 与 Responses 的 `detail` 支持 `auto`、`low`、`high`；Messages 没有等价字段。转换到 Messages 时，未设置或显式设置为 `auto` 的 detail 可以省略，`low` 和 `high` 必须在上游调用前明确拒绝，不能静默丢弃。

以下能力明确不支持跨协议转换：

- 音频、视频和文件输入；
- 结构化输出和 JSON Schema 响应格式；
- provider-hosted web search、file search、computer use、code interpreter、image generation 和远程 MCP；
- Anthropic thinking/signature、Responses reasoning/encrypted content 和供应商私有 reasoning_content 的跨协议往返；
- `previous_response_id`、conversation、background 和其他服务端会话状态；
- Responses WebSocket；
- 服务端 compaction、prompt template、Batch、Files 等非生成端点。

上述协议字段限制针对跨协议转换；同协议生成请求尽量保留未知字段。网关只注册已列出的 HTTP 入口，同协议透传不意味着提供 WebSocket、Batch、Files 等额外端点。

Responses 转换保持无状态，避免让供应商会话标识变成网关隐式状态。`store: false` 可以接受；`previous_response_id`、conversation、background 或要求网关保存会话的请求必须明确拒绝。日志不能充当 Responses 会话存储。

### 6.3 严格转换与供应商例外

跨协议只接受明确支持的字段。任何非空未知字段或不支持字段都在调用上游前返回 `400`，错误中列出 JSON 路径；值为 `null` 视为未设置。同协议透传未知字段。

普通供应商只有以下两类非语义信息允许在跨协议时丢弃，并且必须在需求和日志中可见：

- 源协议专用版本/Beta 请求头。同协议透传，跨协议记录但不转发；不能仅因存在 `anthropic-beta` 等头就拒绝请求。
- 缓存性能提示，例如 Anthropic `cache_control` 与 OpenAI `prompt_cache_key`。同协议透传，跨协议记录但不尝试近似映射，最终以真实上游 usage 为准。

思考内容不属于可丢弃例外。明文推理输出可以用于展示，但不证明历史回传等价；客户端显式要求目标协议无法提供的 thinking/reasoning 内容时必须在调用上游前拒绝。signature、redacted_thinking 和 encrypted content 不得伪造为其他协议字段。当前兼容行为与设计差距见第 17 节。

Groq Chat Completions 按上游端点主机 `api.groq.com` 识别，在发送前将 assistant 历史消息中的 `reasoning_content` 改名为 `reasoning`。已有 `reasoning` 时保留原值并移除 `reasoning_content`。适配作用于当前候选的上游请求副本，入站日志与后备候选保留原文，上游尝试日志保存实际发送载荷；此规则不扩大跨协议思考历史的支持范围。依据见 [网关实现](../internal/gateway/handler.go) 与 [回归测试](../internal/gateway/handler_test.go)。

Antigravity 工具调用的 `thoughtSignature` 作为该供应商的原始状态保存在独立工具历史中，不映射为其他协议的思考签名。网关在正常结束及持久化成功后输出普通工具调用 ID，下一轮按 ID 恢复完整 model 内容、Part 顺序、原始调用 ID 与签名。历史与访问密钥、供应商、账号及真实模型绑定，不依赖日志载荷，不跨账号或模型恢复；重启和日志清理保留历史。客户端须保留原响应文本、工具名称、参数及同一响应内的调用顺序；无法完整恢复时在上游调用前拒绝。此例外用于保留可验证的上游历史，不提供通用会话存储，也不接受客户端自行提交受保护思考状态；禁止用签名占位、提示词注入或静默删减绕过限制。

Codex OAuth 使用固定订阅后端，为兼容该后端忽略输出长度、采样等指定参数，不提供输出长度控制。允许忽略的字段集合集中维护在 [Codex 请求适配的 ignoredFields](../internal/codex/request.go)，边界由 [适配测试](../internal/codex/request_test.go) 约束，不允许任意扩展。同协议绕过规范模型，保留可接受的未知字段、工具历史及 reasoning/encrypted_content；跨协议仍受公共转换器限制，差距见第 17 节。

忽略规则作用于当前候选的入站副本，路径保存到 attempt，入站日志和后备普通候选保留原文。适配强制上游 `stream=true`、`store=false`，在覆盖前拒绝有效 `previous_response_id`、conversation、`background=true` 或 `store=true`。Codex 专属适配不得覆盖工具选择或并行控制，不注入默认工具或人设。Chat 客户端 usage chunk 按入站 `include_usage` 选择。该例外不扩大跨协议能力边界。

## 7. 转换架构约束

受限中间模型让跨协议映射具有可审查的公共语义，避免把未知字段当作可等价能力。治理式透传用于保留同协议的供应商扩展；二者不能混用来绕过能力校验。

- 同协议请求绕过中间模型，执行治理式透传。
- 跨协议请求解析为一个受限的规范中间模型，再编码到目标协议。
- 流式响应解析为规范事件，再编码为客户端事件。
- 转换器不得用 `map[string]any` 静默搬运未知字段；未知字段检查必须发生在上游调用前。
- 工具调用 ID 使用网关生成的跨协议安全 ID，保证同一完整上下文内的工具调用和结果能无状态对应。
- 客户端响应中的 `model` 始终是虚拟模型名；真实模型仅出现在管理日志。
- 网关为每个入站请求生成独立 `request_id`，通过响应头返回并贯穿全部 attempts。
- 同协议保留上游对象 ID；跨协议生成符合目标形状的对象 ID，同时在日志保存源 ID 和目标 ID。

## 8. 流式提交与取消

流式提交是重放安全边界：客户端一旦看到有效内容，再接入第二个响应会破坏文本与工具调用的一致性。以下为设计要求；当前 HTTP 提交、元事件与心跳的差异见第 17 节。

- 为保留首内容前的故障切换能力，网关缓冲响应头和 created/start 等无内容事件。
- 收到首个可验证的文本或工具调用增量时，一次性写出已缓冲事件；该时刻称为流式提交点。
- 流式提交后禁止切换密钥、候选或拼接第二个上游响应。
- 客户端断开后立即取消上游，不再故障切换，保存已获得的部分载荷并将请求标记为 `cancelled`。
- 后台不提供取消按钮，也不实时尾随响应正文。进行中记录通过轮询显示状态、当前候选和已知延迟；完整载荷在 attempt 结束后展示。

Codex 上游始终使用 SSE。非流式客户端通过终止 response 和真实 `output_item.done` 聚合 JSON，不以展示摘要重建响应。`response.completed` 及合法的 `response.incomplete` 部分结果可结束请求；`response.failed`、error 或没有终止事件的 EOF 作为失败。Codex 的 created 等元事件缓冲到首内容，心跳在提交后发送；提交前可切换，提交后失败发送客户端协议错误并结束。

## 9. 上游失败、密钥池与故障切换

自动重放只允许发生在流式提交点之前，并且只针对明确可切换的错误。

| 情况 | 当前密钥状态 | 当前请求行为 |
| --- | --- | --- |
| `401` | 持久标记鉴权失效 | 尝试下一密钥 |
| `403` | 不改变长期状态 | 尝试下一密钥，无可用密钥时进入下一候选 |
| `402` 且结构化错误码命中供应商额度耗尽列表 | 标记额度耗尽 | 尝试下一密钥 |
| 其他 `402` | 不改变长期状态 | 尝试下一密钥 |
| `429` 且结构化错误码命中供应商额度耗尽列表 | 标记额度耗尽 | 尝试下一密钥 |
| 其他 `429` | 按 `Retry-After`，缺失时冷却 60 秒 | 尝试下一密钥 |
| 连接失败、响应头超时、流空闲超时、`5xx` | 不淘汰密钥 | 尝试下一候选 |
| 普通请求参数 `4xx` | 不改变 | 按客户端协议直接返回 |
| 结构化 `model_not_found` / `model_not_supported` | 候选标记配置错误 | 尝试下一候选，直到管理员重置 |
| `2xx` 但 JSON/SSE 不符合声明协议 | 候选故障 | 提交前切下一候选；提交后发流错误并结束 |

额度耗尽以结构化错误码的精确值判定，不使用错误文案、子串或正则，避免误禁用密钥。设计要求有可靠恢复信号时可自动恢复；没有信号时保持耗尽，直到管理员重置。当前额度恢复能力与错误码读取范围见第 17 节。

Codex HTTP 200 内的结构化 SSE 错误也参与状态分类。401 在尚未刷新时允许一次刷新后重发，每次模型 HTTP 调用建立独立 attempt；刚刷新仍持续 401 则标记鉴权失效。`usage_limit_reached` 视为额度耗尽，读取结构化 `resets_at` / `resets_in_seconds` 恢复信号；有信号时到时可再调用，无信号时等待管理员处理。普通 429 仍按 Retry-After 或默认冷却处理，不把所有 429 当永久额度耗尽。

Antigravity 的 HTTP 与 SSE 结构化错误统一分类；首内容前 401 最多刷新重发一次。Google OAuth 的 `invalid_grant` 确认凭据失效；客户端配置错误、网络错误与 5xx 不永久淘汰账号。429 保存在账号与真实模型的独立冷却状态中，不推断为整个订阅额度耗尽；读取 `RetryInfo` 或 `Retry-After`，无信号时冷却一分钟。模型冷却按凭据版本保护，正常刷新保留同一配置的冷却，管理员重置清除该账号的模型冷却。流式终止依赖已知 `finishReason`，在终止前 EOF 作为失败；首内容发出后禁止切换。

候选的瞬时连接故障、超时和服务端故障通过内存冷却与单次探测隔离，进程重启后清空；重试使用有上限的指数退避，避免立即反复冲击上游。阈值与退避时长以 [网关实现](../internal/gateway/handler.go) 和 [相关测试](../internal/gateway/handler_test.go) 为准。

鉴权失效、额度耗尽、密钥过期时间和候选配置错误需要持久化，防止重启绕过长期不可用状态。管理员状态与运行状态必须分离，自动恢复不能开启管理员手工停用的实体。

配置保存后对新请求生效；进行中请求使用开始时的配置快照，不被编辑或停用打断。旧请求的运行结果不得覆盖新配置的状态，尤其是编辑候选后的旧配置失败回报。

## 10. 错误响应

以下是统一错误契约；鉴权或请求体读取阶段的实现例外见第 17 节。

- 网关自身错误和经过转换的上游错误始终使用客户端入站协议的标准错误结构。
- 错误必须包含网关 `request_id`。
- 流式提交前保留合适的 HTTP 状态码；提交后只能发送客户端协议允许的错误事件并关闭连接。
- 上游原始状态、响应头和正文保存在 attempt 中，不直接把错误协议返回给客户端。
- 禁止吞错、返回默认假响应或静默切换到未配置模型。

## 11. 使用记录与日志

### 11.1 记录模型

一个使用记录代表一个入站请求；每一次上游密钥/候选尝试保存为其子 attempt。

发生协议转换时必须保存四阶段载荷：

1. 客户端原始请求；
2. 转换后的上游请求；
3. 上游原始响应；
4. 转换后的客户端响应。

为重建调用过程，四阶段记录要求保存状态行、完整请求/响应头和正文。SSE 保存原始事件序列，但不要求保存每个 chunk 的独立时间戳；当前保存形式见第 17 节。

用户明确要求：已授权 AI 请求中的入站密钥、上游密钥、Cookie 和其他凭据也按原文写入日志，SQLite 全部明文，不做字段加密或 SQLCipher。管理网页默认遮罩敏感头，点击后可以查看。遮罩只影响界面展示，不改变存储或管理员 API 的明文契约。

这是为私有实例排查和审计接受的风险：SQLite、快照或载荷下载泄露等同于其中的提示词、源代码和凭据泄露。压缩不构成加密；不要擅自将明文查看能力改成脱敏 API。

OAuth 刷新请求、token 响应和完整 auth.json 不进入模型载荷日志或普通运行日志。模型调用的 Authorization access token 按既有明文日志契约保存。request.stream 表示客户端方式，attempt.upstream_stream 表示实际传输；非流式客户端的 Codex attempt 保存原始 SSE，request 保存最终 JSON。attempt 的忽略参数路径贯通持久化、管理 JSON 和详情展示。

无效或缺失访问密钥的请求不保存完整正文和凭据，只记录精简安全事件：时间、IP、User-Agent、端点和失败原因，防止未授权访问者灌满数据库。

进程崩溃或被终止时遗留的 `in_progress` 请求与 attempt 在下次启动时统一标记为 `failed`，不会永久停留在进行中状态。

### 11.2 元数据

- 请求 ID 和状态；
- 访问密钥；
- 虚拟模型和真实模型；
- 供应商和上游密钥；
- 入站端点、入站协议、上游端点、上游协议；
- 客户端推理强度和实际推理强度；
- request attempt 数量与最终命中项；
- 请求时间；
- User-Agent；
- 客户端 IP；
- 客户端断开、网关错误和上游错误原因。

### 11.3 Token 口径

保存上游原始 usage JSON，并尽可能标准化为：

- 非缓存输入 Token；
- 缓存读取 Token；
- 缓存写入 Token；
- 输出 Token；
- 其中推理输出 Token；
- 总 Token。

单条 request / attempt 中，上游没有返回的 Token 指标保存为空值，不补 0，也不使用本地 tokenizer 估算；缺少总量时可以从真实回包的已知分量求和。客户端协议编码按目标规范补 0，与日志口径区分；统计汇总只累计已有指标，显示合计 0 不表示每条请求都报告了 0。原始流式 usage 的保存形式见第 17 节。

Chat 流式入口声明支持 usage 时，网关可对上游强制启用 `stream_options.include_usage`。客户端没有请求 usage 时，额外 usage 块只写日志、不转发。

### 11.4 延迟口径

- 总耗时：从网关完整收到入站请求到最后一个响应字节成功写出；客户端断开时记到检测到断开。
- 首内容延迟：从完整收到入站请求到首次向客户端写出有语义的文本或工具调用增量。响应头、心跳和 created/start 元事件不计入。
- attempt 另保存连接、首响应字节、首内容和完成时间，便于区分网络、上游排队和生成延迟。

### 11.5 载荷生命周期

默认保留完整载荷；管理员配置保留期后，过期已结束请求清空正文、头部和错误详情，保留结构化请求与 attempt 元数据和 usage，且明确标记载荷已清理。过期精简安全事件可以删除，进行中的请求不能被清理。参数与运行方式见 [运行与开发](operations.zh-CN.md#运行参数)。

进程中断遗留记录在启动时收尾，使其可以进入保留期清理和统计。使用记录页的存储管理可查看数据库、WAL、可复用空间、保留期和最近清理结果；按明确时间范围预览并清空载荷或删除记录及 attempts。清理分批事务执行，跳过进行中 request/attempt，保留 Antigravity 工具历史；中途失败保留已完成批次并报告数量。删除数据后的空闲页供 SQLite 复用，不保证立即缩小文件。JSONL 导出属于第 14 节冻结能力。

## 12. 管理后台

技术栈：React、TypeScript、Vite、shadcn/ui、React Hook Form、TanStack Query / Table、Tailwind CSS。

- shadcn/ui 提供项目内维护的交互组件；React Hook Form 管理表单与校验，TanStack Table 负责表格行列，TanStack Query 负责服务端数据与缓存。
- Tailwind 负责布局与组件样式，颜色和深浅主题统一使用语义变量；变量定义见 [全局样式](../web/src/styles.css)。
- 管理后台提供英文和简体中文，默认跟随浏览器语言，中文使用简体中文，其他语言回退英文。登录页和管理员菜单可切换语言，浏览器本地保存选择。协议名、JSON 字段、错误码、用户输入及上游原文保持不变。
- 管理 API 的登录、会话及输入校验错误保留原有 `error`，通过 `error_code` 和按需返回的 `error_params` 在展示时翻译。没有已知错误码时展示服务端原文。
- 路由预演和新请求的路由快照使用 `reason_code`、`action_code` 及协议不匹配原因码展示双语诊断。保留原始原因与事件说明，旧快照直接展示历史原文。
- 桌面优先，提供基础平板响应式；不把复杂编辑流程适配到手机。
- 支持浅色、深色跟随系统和手动切换。
- 视觉采用中性灰、黑白主操作和少量橙色品牌点缀，通过排版、间距与细边框突出协议流向、状态和时间；状态同时提供文字，不使用背景网格、噪点或装饰性渐变。

### 12.1 登录

OAuth 校验、异步登录状态和账号批量导入的单项失败沿用管理 API 的错误码与参数。回环回调页同时提供中英文结果提示。

- 单管理员密码登录。
- 会话 Cookie 使用 HttpOnly，CSRF Cookie 供前端读取；两者均使用 Secure、SameSite Strict，并对管理写操作校验 CSRF。
- 会话 24 小时无操作失效，最长 7 天。
- 修改或重置密码后撤销全部现有会话。
- 按可信客户端 IP 计算，15 分钟内最多 5 次失败；成功登录清零，限速状态只存内存。

空数据库首次启动必须通过环境变量或命令行参数提供初始管理员密码，应用只保存密码哈希。忘记密码时停服执行 `model-confluence admin reset-password`，直接更新指定 SQLite 并撤销全部会话。不实现邮件或网页找回。

### 12.2 导航模块

1. 性能监控；
2. 使用记录；
3. 用量统计；
4. 上游健康；
5. 访问密钥；
6. 供应商；
7. 模型路由。

性能监控页按日期范围展示请求数、成功率、首内容与总耗时 P95、状态分布和异常与慢请求列表。用量统计按日期和模型汇总已完成请求的已知 Token 用量，不做金额估算；查询口径见 [用量聚合](../internal/store/costs.go)。上游健康页分别展示密钥池状态、候选历史失败及网关实时冷却。无可用路由汇总不表示特定请求的能力匹配；模型列表展开后可预演协议、流式、工具和并行工具条件，不调用上游或占用探测。请求详情保存当时的路由快照与选择、冷却跳过事件，实际调用结果通过 attempts 查看；旧记录没有路由快照。

精简安全事件不增加用户/审计管理模块；独立查看视图的范围见第 14 节。

### 12.3 使用记录页

列表按时间倒序，使用服务端分页与筛选；提供时间范围、请求 ID、访问密钥、状态、供应商、虚拟模型、真实模型和入站/上游协议条件，并在 URL 保存查询状态。供应商、真实模型与上游协议匹配同一次 attempt，包含失败后切换的尝试；名称精确匹配。前端查询缓存包含全部服务端查询条件。

请求详情采用宽抽屉，左侧按调用过程选择入站请求、上游尝试和客户端响应，右侧查看对应元数据与载荷。关闭详情返回原列表筛选和分页，摘要不展示与排障无关的配置数量。

不做跨记录正文全文搜索。详情页内可以查找当前 JSON/SSE 文本。

请求详情包含：

- 请求摘要和状态；
- attempt 时间线；
- 四阶段载荷查看器；
- JSON 格式化与原文切换；
- SSE 事件查看；
- 复制与下载；
- Token 和延迟明细；
- 原始错误；
- 凭据默认遮罩与手动显示。

详情可按 JSON 路径比较入站与各次上游请求的字段差异。调试重放允许编辑原协议请求正文，通过当前路由和凭据产生新 request，并关联原 request；沿用原访问密钥身份及 Anthropic 版本/Beta、OpenAI Beta 头，不重放旧鉴权、Cookie 或代理来源头。原密钥不可用、载荷已清理或请求进行中时拒绝；Antigravity 历史继续受原账号与模型绑定约束。调试不会执行模型返回的外部工具。

### 12.4 配置页

配置校验、目录查询、重放和清理沿用结构化管理错误。新兼容性验证失败时，在验证历史中保留原始消息及可用的翻译参数和错误码，已有无错误码的记录继续显示原文。

供应商与模型路由使用独立新增、编辑页，支持直接访问和刷新；模型候选按左侧顺序列表、右侧配置编辑组织。未保存修改在离开时确认。访问密钥与密码等短表单使用弹窗，保存结果通过页面数据变化反馈。

- 访问密钥支持创建、停用、过期、归档和最后使用时间查看。
- 普通供应商支持完整 URL、鉴权方式、静态头、额度错误码、结构化密钥池和状态编辑；OAuth 供应商提供浏览器登录、文件导入、同身份原位重新登录、账号元数据、启停和删除，不提供文件编辑、下载或导出。
- 模型路由支持虚拟模型、候选顺序、真实模型、协议入口顺序和能力编辑。
- 模型路由提供文本连通性测试，以及按入站协议、流式方式和指定候选/上游协议执行的兼容性验证。验证覆盖文本、工具连续两轮及并行工具连续两轮，通过真实路由与日志调用上游；测试工具在管理端返回收到的参数，不执行外部工具。每个模型保留最近验证记录，展示测试时间、实际上游及请求 ID。单次通过只证明该场景和当时配置，不代表其他候选或私有思考历史兼容。
- 被历史记录引用的配置需要保留关联，通过归档退出使用；无关联引用的配置才允许物理删除。仍被模型路由使用的供应商或协议端点不得删除。历史日志保存名称快照。

## 13. 配置、安全与运行

- 配置项、默认值和参数校验以 [配置定义](../internal/config/config.go) 为准；用户操作说明集中在运行与开发文档，不在本节重复数值表。
- 上游连接、响应头等待和读取空闲超时分别控制，不设置生成请求总时长上限，以适应长时间生成。请求体有可配置上限，超过时拒绝；响应流不设应用层总大小上限。
- 管理后台与管理 API 同源，不启用 CORS。
- SQLite 使用 WAL，所有时间以 UTC 保存，界面按浏览器时区显示。
- 数据库迁移嵌入二进制并在启动时以事务执行；schema 变化必须兼顾新建与已有数据库。
- 配置和日志写入失败时应明确失败：无法在调用上游前建立 request / attempt 记录就拒绝，不允许产生已知的无日志调用。调用后的持久化收尾差距见第 17 节。
- 客户端断开、上游取消和进程退出要传播 Go context 取消；当前进程退出行为见第 17 节。
- 进程诊断使用标准库 `log/slog` 输出到标准输出/标准错误，不另建应用日志文件。业务载荷保存在 SQLite，不写入普通运行日志。

## 14. 冻结能力与非目标

以下规划尚未实现，且不属于默认开发范围；保留它们是为了说明边界，不是待 Agent 自动完成的任务。扩展需由用户明确要求：

- 按筛选条件导出 JSONL，每行一个使用记录并内嵌 attempts、四阶段载荷和原始 usage；若未来启用，仍沿用载荷原文契约；
- 精简安全事件独立查看视图；

长期非目标：

- 多用户、团队、租户、RBAC；
- 入站密钥模型权限、额度和速率限制；
- 计费、模型价格和金额估算；
- 时间序列趋势图和告警通知；
- CSV 导出；
- 自动同步供应商模型；
- 供应商插件体系；
- 配置导入导出、自动备份恢复；
- 横向扩容、外部数据库和高可用；
- 浏览器跨域模型调用；
- 后台实时尾随或取消进行中的模型请求；
- 完整移动端管理体验。

## 15. 性能目标

在常规个人服务器上，单实例目标为：

- 50 个并发流式请求；
- 短请求持续 20 RPS；
- 管理后台列表查询不加载完整载荷，详情按需读取；
- 网关转换不人为缓冲完整流式响应，只缓冲提交点前的起始元事件。

上述目标不包含上游模型延迟，也不承诺团队级或公网 SaaS 负载；这是设计容量目标，不能作为已经完成压测的声明。完整日志仍需保存流式载荷，因此「不缓冲完整响应再发送」不代表内存消耗与响应长度无关。

## 16. 核心验收目标

以下用于评估相关能力是否达到设计目标，不是每个任务的固定检查表，也不是现有测试覆盖率或真实客户端集成结果的声明。按变更语义选择受影响的场景；测试依据见 [协议测试](../internal/protocol/request_test.go)、[流式测试](../internal/protocol/stream_test.go)、[网关测试](../internal/gateway/handler_test.go) 和 store 相关测试。

### 16.1 构建与启动

- 前端构建后可生成一个包含管理后台的 Go 可执行文件；运行不依赖 Node.js。
- 空数据目录可初始化 SQLite 和管理员；再次启动不重复初始化。
- Linux 和 Windows 目标可以使用同一套源码构建。

### 16.2 管理闭环

- 管理员能够登录、修改密码和退出。
- 能创建访问密钥、供应商、多个上游密钥、虚拟模型及候选协议能力。
- 配置保存后，新请求无需重启即可使用。

### 16.3 API 与转换

- 9 个协议组合分别通过至少一个非流式文本场景和一个 SSE 文本场景。
- 6 个跨协议方向分别通过多轮工具调用；至少一个场景包含两个并行工具调用。
- Codex 通过 `/v1/responses` 转到 Chat Completions 候选，连续完成至少 3 轮客户端工具调用。
- Claude Code 通过 `/v1/messages` 转到 Chat Completions 或 Responses 候选，连续完成至少 3 轮客户端工具调用。
- 不支持字段、状态会话、未支持的多模态字段和思考块在上游调用前返回明确错误；URL、data URL 和 base64 图片输入除外。
- 同协议未知字段可以透传，跨协议未知非空字段被拒绝。

“支持 Codex/Claude Code”表示配置网关地址、访问密钥、虚拟模型和少量明确兼容设置后，文本、图片输入、流式和工具核心代理循环可用；不承诺主动开启音频、视频、文件、跨协议思考块、状态会话或托管工具后仍然可用。

### 16.4 路由与故障

- 密钥池能在 401、明确额度耗尽和普通 429 下按规则切换。
- 403 不会永久禁用密钥。
- 候选能在连接失败、超时、5xx、模型不存在和提交点前解析失败时切换。
- 流式提交后不会拼接第二个上游响应。
- 客户端断开会取消上游并保存 partial/cancelled 记录。

### 16.5 日志与后台

- 每个已授权请求能查看完整 request、attempt 和四阶段载荷。
- Token 缺失显示为空，不显示伪造的 0 或估算值。
- 首内容延迟不被 created/start 元事件提前触发。
- 请求详情与已开放的服务端筛选正确工作；冻结能力见第 14 节。
- 未授权请求只产生精简安全事件。

## 17. 已知实现差距与兼容边界

此处集中区分仍有效的设计要求、现有兼容边界和实现缺口。条目依据仓库代码与测试，不能当作供应商最新行为或永久承诺；涉及修改时只复核相关条目。修复缺口不要求同步重写全部文档，撤销设计约束则需在对应章节说明原因。

### 17.1 实现缺口

以下行为仍需按对应设计要求修复，不构成新的兼容许可。

| 概念 / 设计依据 | 当前实现与处理边界 | 代码 / 测试依据 |
| --- | --- | --- |
| 未知字段与严格转换（6.3、7） | 公共跨协议解码器没有统一拒绝非空未知字段；已知状态字段和部分不支持模态会报错，不代表校验完整。Antigravity 已在公共解码前按允许字段集合校验，管理 API 也严格解码，不能将公共转换器的缺口推广到这些路径。 | [公共转换](../internal/protocol/request.go)、[Antigravity 校验及测试](../internal/protocol/antigravity_test.go)、[管理 JSON](../internal/httpx/httpx.go) |
| 输出 Token 上限（6.1） | 普通供应商未执行客户端超限拒绝；默认值只在跨协议转到 Messages 且客户端未给值时填充，同协议 Messages 不走该填充。Antigravity 已填充默认值并拒绝非正数或超限值；Codex 忽略输出长度属于 6.3 节明确例外。 | [请求转换](../internal/protocol/request.go)、[Antigravity 请求](../internal/protocol/antigravity_request.go)、[网关](../internal/gateway/handler.go) |
| 明文推理与历史（6.1–6.3） | 响应侧支持明文推理输出转换，不能声称完整 thinking 往返。跨协议请求仅 Messages→Chat 保留明文 thinking；Chat 解码忽略历史 `reasoning_content`，Responses 历史 reasoning item 会被拒绝，编码到 Responses / Messages 不保留 reasoning 块。同协议绕过规范模型，保留这些字段的语义。 | [请求转换](../internal/protocol/request.go)、[响应转换](../internal/protocol/response.go)、[thinking 测试](../internal/protocol/stream_test.go) |
| 受保护思考与 Messages 兼容（6.3） | Messages 请求/响应转换不保留 signature、redacted_thinking，流式 signature_delta 被忽略；thinking / tool_use / tool_result 的部分字段类型使用宽松解码，不能保证均在调用前报错。Responses 只提取明文 reasoning summary，不解析 encrypted_content。不伪造受保护字段，亦不承诺加密思考可转换。 | [请求](../internal/protocol/request.go)、[响应](../internal/protocol/response.go)、[流式解码](../internal/protocol/stream_decode.go)、[兼容测试](../internal/protocol/stream_test.go) |
| 高优先级历史指令（6.1） | 公共 Chat 解码器拒绝对话中途的 system/developer，Responses 解码器会收集并前移这些指令。Antigravity 在公共解码前已有位置校验。 | [公共转换](../internal/protocol/request.go)、[Antigravity 校验](../internal/protocol/antigravity_request.go) |
| 工具并行控制（6.1、7） | Chat / Responses 转换已区分 parallel_tool_calls 未提供、null 与显式 false/true，未提供时不补 false。Messages 的 disable_parallel_tool_use 仍未映射，转入 Messages 也不编码对应限制。完整客户端意图保留仍有缺口；同协议透传和 Antigravity 专属校验不走此编码路径。 | [请求解码与编码](../internal/protocol/request.go)、[字段存在性测试](../internal/protocol/request_test.go)、[工具选择](../internal/protocol/tools.go)、[规范模型](../internal/protocol/types.go) |
| 特殊工具与 ID（6.1、7） | Responses 的 custom / shell / apply_patch 定义可以规范化为具名工具，但响应编码缺少原工具类型上下文，通常返回 function_call，不能保证特殊工具历史还原。跨协议转入 Responses 的请求会将超过 64 字符的调用 ID 映射为请求内短 ID，调用与结果使用同一映射，并避开已有 ID；其他调用 / 响应 ID 仍会复用，仅部分对象生成新 ID；没有独立源 / 目标 ID 日志字段。完整安全 ID 和类型往返要求仍是设计目标。 | [请求转换](../internal/protocol/request.go)、[ID 测试](../internal/protocol/request_test.go)、[工具定义](../internal/protocol/tools.go)、[响应编码](../internal/protocol/response.go)、[流式编码](../internal/protocol/stream_encode.go)、[日志 schema](../internal/store/migrations.go) |
| 流式提交与协议校验（8、9） | 普通供应商同协议 SSE 收到上游响应头即提交；跨协议在编码器产生首批输出时提交，可能早于首语义内容，心跳也可能提前提交 HTTP 头。已提交后不再切换；普通同协议逐行透传也不提供完整 JSON/SSE 协议校验。Codex 和 Antigravity 有独立终止校验并缓冲起始元事件，不能推广为所有路径均已修复。 | [普通代理及测试](../internal/gateway/handler_test.go)、[心跳](../internal/gateway/stream_heartbeat.go)、[Codex](../internal/gateway/codex.go)、[Antigravity](../internal/gateway/antigravity.go) |
| 密钥恢复与结构化错误（9） | 普通 429 可按 Retry-After 恢复；普通供应商 quota_exhausted 保持不可用，直至管理员重置或更换密钥，不读取可靠额度恢复信号；Codex 已读取结构化额度恢复时间。错误码读取兼容嵌套 error.code / error.type 及顶层 code / type，仍为精确匹配，不依赖错误文案。 | [错误分类](../internal/gateway/handler.go)、[密钥可用性](../internal/store/routing.go)、[状态重置测试](../internal/store/upstream_keys_test.go) |
| 模型列表（4） | 模型列表查询所有启用且未归档的虚拟模型，未检查候选存在性；「有已配置候选」仍是设计要求，列表不表示即时可路由。 | [模型列表](../internal/store/routing.go) |
| 错误追踪（10） | 正常生成处理建立 request_id 并返回响应头，但鉴权失败和请求体读取失败发生在此之前；这些响应未必有 request_id，读取失败直接返回 HTTP 错误文本。设计要求统一协议错误不代表这些入口已满足。 | [网关鉴权与读取](../internal/gateway/handler.go) |
| 日志收尾与指标（11、13） | 调用前创建记录失败会阻止上游调用；部分调用后的收尾和状态更新错误未显式处理。日志不保存原始 HTTP 状态行或独立连接耗时，推理强度只有入站值。普通非流式保存原 usage JSON，普通流式及 Codex 保存合并后的标准化指标；Antigravity 保存上游 usageMetadata。原始事件仍在未清理的响应载荷中。 | [普通代理](../internal/gateway/handler.go)、[usage 提取](../internal/protocol/usage.go)、[Antigravity 收尾](../internal/gateway/antigravity.go)、[schema](../internal/store/migrations.go) |
| 延迟口径（11.4） | request 计时在读取入站正文前启动；流式 attempt.first_content_ms 复用 request 起点，没有扣除前置路由、重试及转换时间。Codex / Antigravity 非流式聚合也按上游语义事件记首内容，早于向客户端写出 JSON。现有数值不能全部按 11.4 节的设计口径解释。 | [普通代理](../internal/gateway/handler.go)、[Codex](../internal/gateway/codex.go)、[Antigravity](../internal/gateway/antigravity.go) |
| 客户端流式 usage（11.3） | 普通供应商上游支持时会启用 Chat include_usage，但代理与转换编码没有按客户端是否请求 usage 统一过滤。Codex 与 Antigravity 的 Chat 输出已有相应过滤，不能将普通路径的缺口推广到全部供应商。 | [普通代理](../internal/gateway/handler.go)、[Codex 过滤](../internal/gateway/codex.go)、[Antigravity 过滤](../internal/gateway/antigravity.go) |
| 可信代理与退出（2、13） | 客户端 IP 解析只处理可信对端的 X-Forwarded-For，尚未支持 Forwarded。进程信号触发有期限的 HTTP Shutdown，但未把进程信号 context 直接作为所有请求 context 的取消源；不能声称信号到来立即取消所有上游。 | [IP 解析](../internal/httpx/httpx.go)、[程序入口](../cmd/model-confluence/main.go) |

### 17.2 供应商验证边界

下表区分仓库测试覆盖与历史线上验收记录。接入限制和用户操作集中在 [运行与开发](operations.zh-CN.md#管理后台与客户端调用)。

| 接入 | 验证范围与限制 | 依据 |
| --- | --- | --- |
| Codex OAuth 集成 | auth.json 解析、刷新、三入口流式与非流式、function 工具多轮及失败边界已覆盖本地 mock；缺少专用账号真实调用验收，不能将 mock 视为订阅模型权限或线上兼容性证明。 | [Codex 测试](../internal/codex/auth_test.go)、[网关测试](../internal/gateway/codex_test.go) |
| Antigravity OAuth 集成 | 仓库 mock 测试覆盖三入口流式与非流式、签名工具并行与连续调用、访问密钥隔离、重启及日志清理。历史验收记录记载：2026-10-27 在 sg1 使用单账号、gemini-3-flash、Chat Completions 入站，流式与非流式各连续两次带签名工具调用及最终回答，共六次真实请求成功；未覆盖其他账号、模型、schema 或其他入站的线上行为。 | [协议测试](../internal/protocol/antigravity_test.go)、[网关测试](../internal/gateway/antigravity_test.go)、[历史存储测试](../internal/store/antigravity_tools_test.go)、[历史验收记录](https://github.com/Sanjeever/model-confluence/commit/bfa71f6f409ff8d02497d022abff228c935ae47d) |
| 浏览器 OAuth 登录 | 两种供应商支持自动回调、完整 URL 手动提交及同身份原位重新登录。既有授权链接、PKCE、令牌交换与落库覆盖本地 mock；单次处理、会话隔离、取消、超时和保存失败已有测试。原位替换的身份/版本及启停约束由 store 测试验证，尚未进行新入口的真实授权验收。Antigravity 曾在 sg1 通过 SSH 补送一次真实授权回调并成功保存账号，只证明该次登录与身份、项目发现成功，不代表模型权限或所有客户端兼容。不支持设备码和公网自动回调。回环监听位于进程网络命名空间，普通 Docker 端口发布不能作为自动回调通道。 | [登录会话](../internal/oauthlogin/login.go)、[登录流程测试](../internal/gateway/oauth_login_test.go)、[凭据替换](../internal/store/oauth_relogin.go)、[运行说明](operations.zh-CN.md#浏览器登录) |

供应商兼容知识应落到协议字段和测试中。以已有火山方舟接入观察为例：Messages 的 `cache_creation_input_tokens` 按该协议映射为缓存写入；Chat / Responses 不能凭其他协议的字段补数。未来供应商改变回包时，以真实样本和对应协议的 usage 定义重新评估，不按供应商名称猜测指标。保留明文 reasoning summary 的转换能力，也不对只含 encrypted_content 的回包承诺等价转换。
