import i18n from './i18n'

export function formatCount(value: number | null | undefined): string {
  return value == null ? '—' : value.toLocaleString(i18n.language)
}

export function formatPercent(value: number | null | undefined): string {
  return value == null ? '—' : `${(value * 100).toFixed(1)}%`
}

export function formatDuration(value: number | null | undefined): string {
  if (value == null) return '—'
  if (value < 1000) return `${value} ms`
  const seconds = value / 1000
  return `${seconds.toFixed(seconds >= 10 ? 1 : 2)} s`
}

export function formatTPS(value: number | null | undefined): string {
  return value == null ? '—' : `${value.toFixed(1)} tok/s`
}

export function requestTPS({
  stream,
  status,
  output_tokens,
  first_content_ms,
  total_ms,
}: {
  stream: boolean
  status: string
  output_tokens: number | null
  first_content_ms: number | null
  total_ms: number | null
}): number | null {
  if (
    !stream ||
    status !== 'completed' ||
    output_tokens == null ||
    output_tokens <= 0 ||
    first_content_ms == null ||
    total_ms == null ||
    total_ms <= first_content_ms
  ) {
    return null
  }
  return (output_tokens * 1000) / (total_ms - first_content_ms)
}
