// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, expect, it, vi } from 'vitest'
import { setLanguage } from '../i18n'
import UpstreamLimits from './UpstreamLimits'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})
it('marks unchanged observations as historical on refresh after reset', async () => {
  setLanguage('en')
  const data = [
    {
      observed_at: '2026-01-01T00:00:00Z',
      request_id: 'one',
      model: 'demo',
      headers: {
        'x-codex-primary-used-percent': ['30'],
        'x-codex-primary-reset-at': ['1800000000'],
      },
    },
  ]
  const queryKey = ['upstream-limits', 1]
  const client = new QueryClient({
    defaultOptions: { queries: { staleTime: Infinity } },
  })
  client.setQueryData(queryKey, data, { updatedAt: 1799999900000 })
  render(
    <MemoryRouter>
      <QueryClientProvider client={client}>
        <UpstreamLimits keyID={1} showTitle={false} />
      </QueryClientProvider>
    </MemoryRouter>,
  )
  expect(screen.getByText(/Resets at/)).toBeTruthy()
  act(() => {
    client.setQueryData(queryKey, data, { updatedAt: 1800000001000 })
  })
  expect(await screen.findByText(/Historical/)).toBeTruthy()
})
