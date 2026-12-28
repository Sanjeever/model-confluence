import { serviceURL } from './providerEndpoints'

export const clients = [
  'Codex',
  'Claude Code',
  'OpenCode',
  'Pi',
  'cURL',
  'OpenAI · Python',
  'OpenAI · TypeScript',
  'Anthropic · Python',
  'Anthropic · TypeScript',
  '.env',
] as const
export type Client = (typeof clients)[number]
export type Wire = 'chat_completions' | 'responses' | 'messages'
export function clientProtocol(client: Client): Wire {
  if (client === 'Codex') return 'responses'
  if (client === 'Claude Code' || client.startsWith('Anthropic'))
    return 'messages'
  return 'chat_completions'
}

export function gatewayRoot(address: string) {
  const url = serviceURL(address)
  if (url)
    return url.origin + url.pathname.replace(/\/+$/, '').replace(/\/v1$/, '')
}

const quote = (s: string) => "'" + s.replaceAll("'", "'\"'\"'") + "'"
const key = 'MODEL_CONFLUENCE_API_KEY'
export function exportKey(secret: string) {
  return 'export ' + key + '=' + quote(secret)
}

export function clientExample(
  client: Client,
  root: string,
  model: string,
  wire: Wire,
  secret: string,
) {
  const v1 = root + '/v1'
  const json = (value: unknown) => JSON.stringify(value, null, 2)
  const id = JSON.stringify(model)
  const messages = [{ role: 'user', content: 'Hello' }]
  switch (client) {
    case 'Codex': {
      const fields = {
        name: 'Model Confluence',
        base_url: v1,
        env_key: key,
        wire_api: 'responses',
      }
      const entries = Object.entries(fields).map(
        ([k, v]) => k + ' = ' + JSON.stringify(v),
      )
      return [
        {
          title: 'sh',
          code: [
            'codex',
            '-m ' + quote(model),
            '-c ' + quote('model_provider="confluence"'),
            ...entries.map(
              (e) =>
                '-c ' +
                quote('model_providers.confluence.' + e.replace(' = ', '=')),
            ),
          ].join(' '),
        },
        {
          title: '~/.codex/config.toml',
          code: [
            'model = ' + id,
            'model_provider = "confluence"',
            '',
            '[model_providers.confluence]',
            ...entries,
          ].join('\n'),
        },
      ]
    }
    case 'Claude Code':
      return [
        {
          title: 'sh',
          code:
            'env -u ANTHROPIC_API_KEY ANTHROPIC_BASE_URL=' +
            quote(root) +
            ' ANTHROPIC_AUTH_TOKEN="$' +
            key +
            '" ANTHROPIC_MODEL=' +
            quote(model) +
            ' claude',
        },
        {
          title: '~/.claude/settings.json',
          code: json({
            env: {
              ANTHROPIC_BASE_URL: root,
              ANTHROPIC_MODEL: model,
              ANTHROPIC_AUTH_TOKEN: secret,
            },
          }),
        },
      ]
    case 'Pi':
      return [
        {
          title: '~/.pi/agent/models.json',
          code: json({
            providers: {
              confluence: {
                baseUrl: v1,
                api: 'openai-completions',
                apiKey: '$' + key,
                models: [{ id: model }],
              },
            },
          }),
        },
        {
          title: 'sh',
          code: 'pi --provider confluence --model ' + quote(model),
        },
      ]
    case 'OpenCode':
      return [
        {
          title: 'opencode.json',
          code: json({
            $schema: 'https://opencode.ai/config.json',
            model: 'confluence/' + model,
            providers: {
              confluence: {
                name: 'Model Confluence',
                env: [key],
                package: '@opencode/ai/providers/openai-compatible',
                settings: { baseURL: v1 },
                models: { [model]: { name: model } },
              },
            },
          }),
        },
      ]
    case '.env':
      return [
        {
          title: client,
          code: [
            key + '=' + secret,
            'OPENAI_API_KEY=' + secret,
            'OPENAI_BASE_URL=' + JSON.stringify(v1),
            'ANTHROPIC_API_KEY=' + secret,
            'ANTHROPIC_BASE_URL=' + JSON.stringify(root),
            'MODEL_CONFLUENCE_MODEL=' + id,
          ].join('\n'),
        },
      ]
    case 'cURL': {
      const path = wire === 'chat_completions' ? 'chat/completions' : wire
      const body =
        wire === 'responses'
          ? { model, input: 'Hello' }
          : { model, messages, max_tokens: 256 }
      return [
        {
          title: 'sh',
          code:
            'curl -sS ' +
            quote(v1 + '/' + path) +
            ' -H "Authorization: Bearer $' +
            key +
            '" -H "Content-Type: application/json" ' +
            (wire === 'messages' ? '-H "anthropic-version: 2023-06-01" ' : '') +
            '-d ' +
            quote(JSON.stringify(body)),
        },
      ]
    }
    default: {
      const anthropic = client.startsWith('Anthropic')
      const sdk = anthropic ? 'Anthropic' : 'OpenAI'
      const url = JSON.stringify(anthropic ? root : v1)
      const method = anthropic ? 'messages' : 'chat.completions'
      if (client.endsWith('Python'))
        return [
          {
            title: 'Python',
            code: [
              'import os',
              'from ' + sdk.toLowerCase() + ' import ' + sdk,
              '',
              'client = ' +
                sdk +
                '(base_url=' +
                url +
                ', api_key=os.environ["' +
                key +
                '"])',
              'print(client.' +
                method +
                '.create(model=' +
                id +
                ', max_tokens=256, messages=' +
                JSON.stringify(messages) +
                '))',
            ].join('\n'),
          },
        ]
      return [
        {
          title: 'TypeScript',
          code: [
            'import ' +
              sdk +
              ' from "' +
              (anthropic ? '@anthropic-ai/sdk' : 'openai') +
              '"',
            '',
            'const client = new ' +
              sdk +
              '({ baseURL: ' +
              url +
              ', apiKey: process.env.' +
              key +
              '! })',
            'console.log(await client.' +
              method +
              '.create(' +
              json({ model, max_tokens: 256, messages }) +
              '))',
          ].join('\n'),
        },
      ]
    }
  }
}
