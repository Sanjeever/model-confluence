import { expect, it } from 'vitest'
import {
  clients,
  clientExample,
  clientProtocol,
  gatewayRoot,
} from './clientExamples'

it('normalizes /v1 and quotes model names without placing credentials in shell arguments', () => {
  const root = gatewayRoot('https://gateway.example.org/mc/v1/')!
  expect(root).toBe('https://gateway.example.org/mc')
  const model = "a'b$(echo hi)"
  for (const client of clients) {
    const snippets = clientExample(
      client,
      root,
      model,
      clientProtocol(client),
      'sample-key',
    )
    for (const { title, code } of snippets) {
      expect(code).not.toContain('/v1/v1')
      if (title.endsWith('json')) expect(JSON.parse(code)).toBeTruthy()
      if (title === 'sh') {
        expect(code).not.toContain('sample-key')
        expect(code).toContain("a'\"'\"'b")
      }
    }
  }
  expect(clientExample('cURL', root, model, 'messages', '')[0].code).toContain(
    '/mc/v1/messages',
  )
  expect(clientExample('cURL', root, model, 'responses', '')[0].code).toContain(
    '/mc/v1/responses',
  )
  expect(
    clientExample('Claude Code', root, model, 'messages', '')[0].code,
  ).not.toContain('/v1')
})
