import i18n from '@/i18n'
import { cn } from '@/lib/utils'

const labels: Record<string, string> = {
  completed: 'completed',
  in_progress: 'inProgress',
  failed: 'failed',
  cancelled: 'cancelled',
  available: 'available',
  auth_invalid: 'authenticationFailed',
  quota_exhausted: 'quotaExhausted',
  rate_limited: 'rateLimited',
  config_error: 'configurationError',
  disabled: 'disabled',
}
const tones: Record<string, string> = {
  completed: 'text-success',
  available: 'text-success',
  in_progress: 'text-info',
  failed: 'text-destructive',
  auth_invalid: 'text-destructive',
  quota_exhausted: 'text-destructive',
  config_error: 'text-destructive',
  rate_limited: 'text-warning',
}
export function Status({ value, label }: { value: string; label?: string }) {
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.5 whitespace-nowrap text-xs',
        tones[value] ?? 'text-muted-foreground',
      )}
    >
      <span
        aria-hidden="true"
        className="size-1.5 shrink-0 rounded-full bg-current"
      />
      {label ?? statusName(value)}
    </span>
  )
}
export function statusName(value: string) {
  return Object.hasOwn(labels, value) ? i18n.t(labels[value]) : value
}
export function protocolName(value: string) {
  return (
    (
      {
        chat_completions: 'Chat Completions',
        responses: 'Responses',
        messages: 'Messages',
        antigravity: 'Antigravity',
      } as Record<string, string>
    )[value] ??
    (value || i18n.t('notCalled'))
  )
}
export function ProtocolFlow({
  inbound,
  upstream,
}: {
  inbound: string
  upstream: string
}) {
  return (
    <span className="whitespace-nowrap text-xs">
      <span>{protocolName(inbound)}</span>
      <span className="mx-1.5 text-muted-foreground">→</span>
      <span className="text-muted-foreground">{protocolName(upstream)}</span>
    </span>
  )
}
