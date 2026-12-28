type Window = {
  label: string
  used: number
  minutes?: number
  reset?: number
  remaining?: number
  limit?: number
}
function number(raw?: string) {
  if (raw === undefined || !/^\d+(?:\.\d+)?$/.test(raw)) return
  const n = Number(raw)
  if (Number.isFinite(n)) return n
}
function resetAt(raw: string | undefined, observed: string) {
  if (!raw) return
  if (/^\d{4}-/.test(raw)) return Date.parse(raw)
  const duration =
    /^(?:(\d+)h)?(?:(\d+)m)?(?:(\d+(?:\.\d+)?)s)?(?:(\d+)ms)?$/.exec(raw)
  if (duration)
    return (
      Date.parse(observed) +
      Number(duration[1] ?? 0) * 3600000 +
      Number(duration[2] ?? 0) * 60000 +
      Number(duration[3] ?? 0) * 1000 +
      Number(duration[4] ?? 0)
    )
}
export function quotaWindows(
  headers: Record<string, string[]>,
  observed: string,
) {
  const values = new Map(
    Object.entries(headers).map(([name, v]) => [name.toLowerCase(), v[0]]),
  )
  const windows: Window[] = []
  for (const slot of ['primary', 'secondary']) {
    const prefix = 'x-codex-' + slot + '-'
    const used = number(values.get(prefix + 'used-percent'))
    if (used === undefined || used > 100) continue
    const reset = number(values.get(prefix + 'reset-at'))
    windows.push({
      label: slot === 'primary' ? 'primaryQuota' : 'secondaryQuota',
      used,
      minutes: number(values.get(prefix + 'window-minutes')),
      reset: reset === undefined ? undefined : reset * 1000,
    })
  }
  for (const [kind, label] of [
    ['requests', 'quotaRequests'],
    ['tokens', 'quotaTokens'],
    ['input-tokens', 'quotaInput'],
    ['output-tokens', 'quotaOutput'],
  ]) {
    for (const vendor of ['anthropic', 'x']) {
      const field = (name: string) =>
        values.get(
          vendor === 'x'
            ? 'x-ratelimit-' + name + '-' + kind
            : 'anthropic-ratelimit-' + kind + '-' + name,
        )
      const limit = number(field('limit'))
      const remaining = number(field('remaining'))
      if (!limit || remaining === undefined || remaining > limit) continue
      windows.push({
        label,
        remaining,
        limit,
        used: Math.round(((limit - remaining) * 1000) / limit) / 10,
        reset: resetAt(field('reset'), observed),
      })
      break
    }
  }
  for (const w of windows)
    if (w.reset !== undefined && !Number.isFinite(new Date(w.reset).valueOf()))
      delete w.reset
  return windows
}
