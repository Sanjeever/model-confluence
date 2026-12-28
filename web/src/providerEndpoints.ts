export function serviceURL(raw: string) {
  try {
    const url = new URL(raw.trim())
    if (
      !['http:', 'https:'].includes(url.protocol) ||
      url.username ||
      url.password ||
      url.search ||
      url.hash
    )
      return
    return url
  } catch {
    return
  }
}

export function suggestEndpoints(raw: string) {
  const url = serviceURL(raw)
  if (!url) return
  const path = url.pathname.replace(/\/+$/, '')
  const prefix = path.replace(
    /\/(chat\/completions|responses|messages(?:\/count_tokens)?|models)$/,
    '',
  )
  const base = url.origin + (prefix || (path ? '' : '/v1'))
  return {
    host: url.host,
    chat_completions: base + '/chat/completions',
    responses: base + '/responses',
    messages: base + '/messages',
  }
}
