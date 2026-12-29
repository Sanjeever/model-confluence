import i18n from './i18n'

export type ErrorPayload = {
  error?: string
  error_code?: string
  error_params?: Record<string, string>
}

export function errorMessage({
  error,
  error_code,
  error_params,
}: ErrorPayload) {
  const key = `error_${error_code}`
  return error_code && i18n.exists(key)
    ? i18n.t(key, { replace: error_params })
    : (error ?? '')
}

export class APIError extends Error {
  constructor(
    readonly status: number,
    private payload: ErrorPayload,
  ) {
    super()
  }

  override get message() {
    return errorMessage(this.payload)
  }
}

const unauthorizedListeners = new Set<() => void>()

export function onUnauthorized(listener: () => void): () => void {
  unauthorizedListeners.add(listener)
  return () => {
    unauthorizedListeners.delete(listener)
  }
}

function cookie(name: string): string {
  const prefix = `${name}=`
  return (
    document.cookie
      .split(';')
      .map((item) => item.trim())
      .find((item) => item.startsWith(prefix))
      ?.slice(prefix.length) ?? ''
  )
}

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  if (init.body && !(init.body instanceof FormData))
    headers.set('Content-Type', 'application/json')
  const method = init.method?.toUpperCase() ?? 'GET'
  if (!['GET', 'HEAD', 'OPTIONS'].includes(method)) {
    headers.set('X-CSRF-Token', decodeURIComponent(cookie('mc_csrf')))
  }
  const response = await fetch(path, {
    ...init,
    headers,
    credentials: 'same-origin',
  })
  if (!response.ok) {
    const payload = (await response
      .json()
      .catch(() => ({ error: response.statusText }))) as ErrorPayload
    if (
      response.status === 401 &&
      path !== '/api/admin/login' &&
      path !== '/api/admin/session'
    ) {
      unauthorizedListeners.forEach((listener) => listener())
    }
    throw new APIError(response.status, {
      ...payload,
      error: payload.error ?? response.statusText,
    })
  }
  if (response.status === 204) return undefined as T
  return response.json() as Promise<T>
}

export type Overview = {
  has_access: boolean
  has_provider: boolean
  has_route: boolean
  access_keys: number
  providers: number
  virtual_models: number
}

export type LiveRoutingNodeKind = 'access_key' | 'virtual_model' | 'provider'
export type LiveRoutingCatalogNode = {
  kind: LiveRoutingNodeKind
  id: number
  name: string
}
export type LiveRoutingStage =
  | 'routing'
  | 'waiting'
  | 'receiving'
  | 'aggregating'
  | 'streaming'
  | 'retrying'
  | 'completed'
  | 'failed'
  | 'cancelled'

export type LiveRouteTarget = {
  provider_id: number
  provider_name: string
  model: string
  protocol: string
}
export type LiveRouteEvent = {
  kind: LiveRoutingStage | 'attempt_started' | 'attempt_failed'
  at: string
  upstream?: LiveRouteTarget
  response_status?: number
}

export type LiveRoutingRequest = {
  id: string
  access_key_id: number | null
  access_key_name: string
  virtual_model: string
  inbound_protocol: string
  stream: boolean
  stage: LiveRoutingStage
  started_at: string
  completed_at?: string
  attempts: number
  upstream?: LiveRouteTarget
  events: LiveRouteEvent[]
}

export type LiveRoutingSnapshot = {
  now: string
  active: LiveRoutingRequest[]
  recent: LiveRoutingRequest[]
}

export type Page<T> = {
  items: T[]
  total: number
  page: number
  page_size: number
}

export type PerformanceLatencyStats = {
  p50: number | null
  p95: number | null
  sample_count: number
}

export type PerformanceRequest = {
  id: string
  status: string
  virtual_model: string
  inbound_protocol: string
  upstream_protocol: string
  provider_name: string
  upstream_model: string
  response_status: number | null
  first_content_ms: number | null
  total_ms: number | null
  error_message: string
  created_at: string
}

export type PerformanceTPSStats = {
  p50: number | null
  p95: number | null
  sample_count: number
}

export type VirtualModelPerformance = {
  virtual_model: string
  request_count: number
  success_rate: number | null
  first_content_latency: PerformanceLatencyStats
  tps: PerformanceTPSStats
}

export type PerformanceOverview = {
  request_count: number
  status_counts: {
    completed: number
    failed: number
    cancelled: number
    in_progress: number
  }
  success_rate: number | null
  first_content_latency: PerformanceLatencyStats
  total_latency: PerformanceLatencyStats
  virtual_models: VirtualModelPerformance[]
  attention_requests: PerformanceRequest[]
}

export type AccessKey = {
  id: number
  name: string
  secret?: string
  secret_hint: string
  enabled: boolean
  expires_at: string | null
  last_used_at: string | null
  created_at: string
}

export type UpstreamKey = {
  file_name?: string
  oauth_identity?: {
    user_id: string
    account_id: string
    email?: string
    plan?: string
  }
  antigravity_identity?: { subject: string; email: string; project_id: string }
  access_token_expires_at?: string
  last_refresh?: string
  id: number
  name: string
  secret?: string
  secret_hint: string
  position: number
  enabled: boolean
  expires_at: string | null
  runtime_status: string
  runtime_reason?: string
  recover_at: string | null
  last_used_at: string | null
}

export type Provider = {
  kind: 'generic' | 'codex_oauth' | 'antigravity_oauth'
  id: number
  name: string
  enabled: boolean
  auth_type: 'bearer' | 'x-api-key' | 'custom' | 'oauth'
  auth_header?: string
  static_headers: Record<string, string>
  quota_codes: string[]
  endpoints: Record<string, string>
  keys: UpstreamKey[]
  created_at: string
}

export type ProviderOption = Pick<
  Provider,
  'id' | 'name' | 'enabled' | 'endpoints' | 'kind'
>

export type AccessKeyOption = {
  id: number
  name: string
  enabled: boolean
  archived: boolean
}

export type CandidateProtocol = {
  protocol: 'chat_completions' | 'responses' | 'messages' | 'antigravity'
  position: number
  supports_stream: boolean
  supports_tools: boolean
  supports_parallel_tools: boolean
  effort_levels: string[]
  supports_stream_usage: boolean
}

export type VirtualModel = {
  id: number
  name: string
  enabled: boolean
  candidates: Array<{
    id: number
    provider_id: number
    provider_name: string
    upstream_model: string
    position: number
    enabled: boolean
    default_max_output_tokens: number
    max_output_tokens: number
    runtime_status: string
    protocols: CandidateProtocol[]
  }>
  created_at: string
}

export type ModelTestResult = {
  request_id: string
  response: unknown
}

export type RequestSummary = {
  id: string
  status: string
  access_key_name: string
  virtual_model: string
  inbound_protocol: string
  upstream_protocol: string
  stream: boolean
  client_ip: string
  user_agent: string
  response_status: number | null
  first_content_ms: number | null
  total_ms: number | null
  payload_pruned: boolean
  created_at: string
  completed_at: string | null
}

export type StreamSummaryBlock = {
  type: 'text' | 'reasoning' | 'tool_call'
  index: number
  content?: string
  call_id?: string
  name?: string
  arguments?: string
  arguments_valid: boolean
  complete: boolean
}

export type StreamSummary = {
  parse_status: 'ok' | 'partial' | 'unavailable'
  completed: boolean
  stop_reason: string | null
  blocks: StreamSummaryBlock[]
  warnings: string[]
}

export type RequestPage = {
  items: RequestSummary[]
  total: number
  page: number
  page_size: number
}

export type AttemptDiagnostics = {
  dns_ms?: number
  connect_ms?: number
  tls_ms?: number
  write_ms?: number
  wait_ms?: number
  reused?: boolean
  failure_stage?: string
  usage_status?: 'reported' | 'partial' | 'missing'
  terminal_event?: string
  finish_reason?: string
}

export type AttemptDetail = {
  diagnostics?: AttemptDiagnostics
  upstream_stream: boolean
  ignored_parameters: string[]
  id: number
  position: number
  provider_name: string
  upstream_key_name: string
  upstream_model: string
  upstream_protocol: string
  upstream_endpoint: string
  status: string
  payload_pruned: boolean
  request_headers: string
  request_body: string
  response_status: number | null
  response_headers: string
  response_body: string
  response_summary?: StreamSummary
  raw_usage_json: string
  first_byte_ms: number | null
  first_content_ms: number | null
  total_ms: number | null
  error_message: string
  created_at: string
  completed_at: string | null
}

export type RequestDetail = RequestSummary & {
  /** Scoped client session, when explicitly identified. */
  session_ref?: string
  replay_of: string
  route_decisions: RouteDecision[] | null
  routing_events: Array<{
    candidate_id: number
    key_id: number
    action: string
    action_code?: string
  }> | null
  inbound_endpoint: string
  reasoning_effort: string
  request_headers: string
  request_body: string
  response_headers: string
  response_body: string
  response_summary?: StreamSummary
  input_tokens: number | null
  cache_read_tokens: number | null
  cache_write_tokens: number | null
  output_tokens: number | null
  reasoning_tokens: number | null
  total_tokens: number | null
  error_message: string
  attempts: AttemptDetail[]
}

export type DeleteResult = {
  archived: boolean
}

export type TokenUsageBreakdown = {
  input_tokens: number
  cache_read_tokens: number
  cache_write_tokens: number
  output_tokens: number
  reasoning_tokens: number
  total_tokens: number
  input_cached_tokens: number
}

export type UsageGroup = {
  date: string
  virtual_model: string
  upstream_model: string
  provider_name: string
  request_count: number
  usage: TokenUsageBreakdown
}

export type UsageSummary = {
  request_count: number
  group_count: number
  usage: TokenUsageBreakdown
}

export type UsagePage = {
  groups: UsageGroup[]
  summary: UsageSummary
}

export type UpstreamKeyHealth = {
  provider_kind: Provider['kind']
  access_token_expires_at?: string
  id: number
  provider_name: string
  name: string
  position: number
  enabled: boolean
  runtime_status: string
  runtime_reason?: string
  recover_at: string | null
  expires_at: string | null
  last_used_at: string | null
}

export type CandidateHealth = {
  candidate_id: number
  virtual_model: string
  upstream_model: string
  provider_name: string
  last_failure: string
  last_failed_at: string
  failed_count: number
}

export type HealthOverview = {
  candidate_cooldowns: Array<{
    candidate_id: number
    revision: number
    failures: number
    recover_at: string
    probing: boolean
  }>
  model_cooldowns: Array<{
    upstream_key_id: number
    provider_name: string
    account_name: string
    upstream_model: string
    reason: string
    recover_at: string
  }>
  keys: UpstreamKeyHealth[]
  candidates: CandidateHealth[]
  unrouted_models: string[]
  abnormal_key_count: number
  failed_candidates: number
}

export type RouteDecision = {
  reason_code?: string
  reason_status?: string
  mismatches?: Array<{ protocol: string; codes: string[] }>
  candidate_id: number
  revision: number
  provider: string
  model: string
  protocol: string
  key_id: number
  key_name: string
  reason: string
  recover_at?: string
}
