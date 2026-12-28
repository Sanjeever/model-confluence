import { expect, it } from 'vitest'
import { suggestEndpoints } from './providerEndpoints'

it('retains custom prefixes and distinguishes a bare host from a complete endpoint', () => {
  expect(suggestEndpoints(' https://example.org/ ')?.messages).toBe(
    'https://example.org/v1/messages',
  )
  expect(
    suggestEndpoints('http://localhost:8000/custom/v3/chat/completions/')
      ?.responses,
  ).toBe('http://localhost:8000/custom/v3/responses')
  expect(suggestEndpoints('https://example.org/messages')?.messages).toBe(
    'https://example.org/messages',
  )
  expect(suggestEndpoints('https://example.org/v1/models')?.responses).toBe(
    'https://example.org/v1/responses',
  )
  for (const invalid of [
    'file:///etc',
    'https://user:key@example.org',
    'https://example.org/?key=a',
    'bad',
  ])
    expect(suggestEndpoints(invalid)).toBeUndefined()
})
