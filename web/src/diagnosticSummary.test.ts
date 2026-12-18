import { expect, test } from 'vitest'
import type { RequestDetail } from './api'
import { diagnosticSummary } from './diagnosticSummary'

test('summarizes attempts without credentials, configuration names, errors or payloads', () => {
  const privateFields = {
    request_headers: 'private-cookie',
    response_headers: 'private-token',
    request_body: 'private-code',
    response_body: 'private-output',
    error_message: 'private-error',
  }
  const detail = {
    ...privateFields,
    id: 'req_test',
    status: 'failed',
    virtual_model: 'private-model',
    client_ip: 'private-address',
    access_key_name: 'private-access',
    attempts: [
      {
        ...privateFields,
        position: 0,
        provider_name: 'private-provider',
        upstream_key_name: 'private-key',
        upstream_model: 'private-name',
        upstream_endpoint: 'private-endpoint',
        raw_usage_json: 'private-usage',
        response_status: 200,
        diagnostics: {
          failure_stage: 'upstream_stream',
          usage_status: 'partial',
          dns_ms: 0,
          extra: 'private-diagnostic',
        },
      },
      { position: 1, status: 'cancelled' },
    ],
  } as unknown as RequestDetail
  const summary = diagnosticSummary(detail)
  expect(summary).not.toContain('private-')
  expect(JSON.parse(summary)).toMatchObject({
    request_id: 'req_test',
    attempts: [
      {
        attempt: 1,
        http_status: 200,
        failure_stage: 'upstream_stream',
        usage_status: 'partial',
        dns_ms: 0,
      },
      { attempt: 2, status: 'cancelled' },
    ],
  })
})
