// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { setLanguage } from '../i18n'
import { BatchModels } from './BatchModels'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})
it('imports distinct names from the selected protocol and retries only failed rows', async () => {
  setLanguage('en')
  const fetchMock = vi
    .fn()
    .mockResolvedValueOnce(
      Response.json({
        models: ['a', 'b', 'c'],
        directories: [
          { protocols: ['messages'], models: ['a', 'b', 'a'] },
          { protocols: ['responses'], models: ['c'] },
        ],
      }),
    )
    .mockResolvedValueOnce(Response.json({}))
    .mockResolvedValueOnce(
      Response.json({ error: 'conflict' }, { status: 409 }),
    )
    .mockResolvedValueOnce(Response.json({}))
  vi.stubGlobal('fetch', fetchMock)
  render(
    <QueryClientProvider client={new QueryClient()}>
      <BatchModels
        providers={[
          {
            id: 1,
            name: 'demo',
            kind: 'generic',
            enabled: true,
            endpoints: { messages: 'https://example.org/messages' },
          },
        ]}
      />
    </QueryClientProvider>,
  )
  fireEvent.click(screen.getByText('Create from catalog'))
  fireEvent.change(await screen.findByLabelText('Providers'), {
    target: { value: '1' },
  })
  fireEvent.change(screen.getByLabelText('Upstream protocol'), {
    target: { value: 'messages' },
  })
  fireEvent.click(screen.getByText('Fetch models'))
  fireEvent.click(await screen.findByLabelText('Select matching models'))
  fireEvent.click(screen.getByText('Create 2 routes'))
  await screen.findByText('conflict')
  expect(screen.getByText('Created a')).toBeTruthy()
  fireEvent.change(screen.getByLabelText('Virtual name for b'), {
    target: { value: 'fast' },
  })
  fireEvent.click(screen.getByText('Create 1 routes'))
  await screen.findByText('Created fast')
  expect(fetchMock).toHaveBeenCalledTimes(4)
  expect(JSON.parse(fetchMock.mock.calls[3][1].body)).toMatchObject({
    name: 'fast',
    candidates: [
      { upstream_model: 'b', protocols: [{ protocol: 'messages' }] },
    ],
  })
})
