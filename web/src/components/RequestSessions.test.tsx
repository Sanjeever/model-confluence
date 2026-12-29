// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter, useSearchParams } from 'react-router-dom'
import { afterEach, expect, it, vi } from 'vitest'
import { setLanguage } from '../i18n'
import RequestSessions from './RequestSessions'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function Sessions() {
  const [, setParams] = useSearchParams()
  return (
    <RequestSessions
      from="start"
      to="end"
      keyID="7"
      live={false}
      update={(fields) =>
        setParams((params) => {
          for (const [name, value] of Object.entries(fields)) {
            if (value) params.set(name, value)
            else params.delete(name)
          }
          return params
        })
      }
    />
  )
}

it('preserves list filters and distinguishes a cache drop to zero from missing usage', async () => {
  setLanguage('en')
  const summary = {
    session_ref: '1234567890abcdef',
    session_source: 'X-Session-ID',
    requests: 3,
    reported: 2,
    virtual_model: 'coding',
    access_key_name: 'agent',
    cache_read_tokens: 800,
    cache_write_tokens: null,
    output_tokens: 20,
  }
  const call = {
    status: 'completed',
    protocol: 'responses',
    context_tokens: 1000,
    cache_write_tokens: null,
    provider: 'demo',
    attempts: 1,
    created_at: '2026-01-02T12:00:00Z',
  }
  const fetchMock = vi.fn(async (path: string) =>
    Response.json(
      path.includes('/cache-comparison')
        ? { available: true, tools_changed: true }
        : path.includes('/request-sessions/')
          ? {
              summary,
              items: [
                {
                  ...call,
                  id: 'req_b',
                  previous_id: 'req_a',
                  previous_read: 800,
                  cache_read_tokens: 0,
                  changes: ['key'],
                },
                {
                  ...call,
                  id: 'req_c',
                  previous_id: 'req_b',
                  previous_read: 800,
                  cache_read_tokens: null,
                  changes: [],
                },
              ],
            }
          : { items: [summary], total: 11 },
    ),
  )
  vi.stubGlobal('fetch', fetchMock)
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={['/requests?session_page=2']}>
        <Sessions />
      </MemoryRouter>
    </QueryClientProvider>,
  )
  fireEvent.click(await screen.findByText('1234567890ab'))
  expect(fetchMock.mock.calls[0][0]).toContain(
    'page=2&page_size=10&created_from=start&created_to=end&access_key_id=7',
  )
  await screen.findByText('Reads fell from 800 to 0')
  expect(screen.getAllByText('0.0%')).toHaveLength(1)
  expect(screen.getByText('Upstream key changed')).toBeTruthy()
  expect(fetchMock).toHaveBeenCalledTimes(2)
  fireEvent.click(screen.getByText('Compare instructions and tools'))
  await screen.findByText('Tool definitions changed')
  expect(fetchMock.mock.calls[2][0]).toBe(
    '/api/admin/requests/req_b/cache-comparison?previous_id=req_a',
  )
  expect(screen.getByText('Previous request').getAttribute('href')).toContain(
    '/requests/req_a?session_page=2&session_ref=',
  )
  fireEvent.click(screen.getByText('Back to sessions'))
  await screen.findByText('1234567890ab')
  expect(fetchMock.mock.calls.at(-1)?.[0]).toBe(fetchMock.mock.calls[0][0])
})
