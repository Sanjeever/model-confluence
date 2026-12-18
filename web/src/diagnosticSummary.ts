import type { RequestDetail } from './api'
import { version } from '../package.json'

// 采用白名单。原始错误、载荷、地址和管理员填写的名称都可能含凭据。
export function diagnosticSummary(detail: RequestDetail) {
  return JSON.stringify(
    {
      version,
      request_id: detail.id,
      status: detail.status,
      protocol: detail.inbound_protocol,
      stream: detail.stream,
      http_status: detail.response_status,
      first_content_ms: detail.first_content_ms,
      total_ms: detail.total_ms,
      attempts: detail.attempts.map((a) => ({
        attempt: a.position + 1,
        protocol: a.upstream_protocol,
        stream: a.upstream_stream,
        status: a.status,
        http_status: a.response_status,
        failure_stage: a.diagnostics?.failure_stage,
        terminal_event: a.diagnostics?.terminal_event,
        finish_reason: a.diagnostics?.finish_reason,
        usage_status: a.diagnostics?.usage_status,
        reused: a.diagnostics?.reused,
        dns_ms: a.diagnostics?.dns_ms,
        connect_ms: a.diagnostics?.connect_ms,
        tls_ms: a.diagnostics?.tls_ms,
        write_ms: a.diagnostics?.write_ms,
        wait_ms: a.diagnostics?.wait_ms,
        first_byte_ms: a.first_byte_ms,
        first_content_ms: a.first_content_ms,
        total_ms: a.total_ms,
      })),
    },
    null,
    2,
  )
}
