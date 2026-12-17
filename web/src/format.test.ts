// @vitest-environment jsdom
import { expect, it } from 'vitest'
import { formatTPS, requestTPS } from './format'

it('formats TPS with one decimal and a dash for missing values', () => {
  expect(formatTPS(null)).toBe('—')
  expect(formatTPS(undefined)).toBe('—')
  expect(formatTPS(123.456)).toBe('123.5 tok/s')
})

it('calculates request TPS only for completed streaming requests with output', () => {
  const valid = {
    stream: true,
    status: 'completed',
    output_tokens: 100,
    first_content_ms: 100,
    total_ms: 1100,
  }
  expect(requestTPS(valid)).toBe(100)
  expect(requestTPS({ ...valid, stream: false })).toBeNull()
  expect(requestTPS({ ...valid, status: 'failed' })).toBeNull()
  expect(requestTPS({ ...valid, output_tokens: null })).toBeNull()
  expect(requestTPS({ ...valid, output_tokens: 0 })).toBeNull()
  expect(requestTPS({ ...valid, first_content_ms: null })).toBeNull()
  expect(requestTPS({ ...valid, total_ms: 100 })).toBeNull()
})
