import { expect, it } from 'vitest'
import { quotaWindows } from './quota'
it('uses the observation timestamp for relative resets, retaining actual zero readings', () => {
  const at = '2026-01-01T00:00:00Z'
  expect(
    quotaWindows(
      {
        'X-Codex-Primary-Used-Percent': ['0'],
        'x-codex-primary-window-minutes': ['300'],
        'x-codex-primary-reset-at': ['1000'],
        'X-Ratelimit-Limit-Requests': ['20'],
        'X-Ratelimit-Remaining-Requests': ['5'],
        'X-Ratelimit-Reset-Requests': ['1m30s'],
        'anthropic-ratelimit-tokens-limit': ['10'],
        'anthropic-ratelimit-tokens-remaining': ['0'],
        'anthropic-ratelimit-tokens-reset': [at],
      },
      at,
    ),
  ).toMatchObject([
    { used: 0, minutes: 300, reset: 1000000 },
    { used: 75, reset: Date.parse(at) + 90000 },
    { used: 100, reset: Date.parse(at) },
  ])
  expect(
    quotaWindows(
      {
        'X-Codex-Primary-Used-Percent': [''],
        'X-Ratelimit-Limit-Requests': ['20'],
      },
      at,
    ),
  ).toEqual([])
})
