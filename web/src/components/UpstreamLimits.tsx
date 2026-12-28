import { useTranslation } from 'react-i18next'
import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { api } from '../api'
import { ErrorNotice, displayDate } from './console'
import { quotaWindows } from '../quota'

type Observation = {
  model: string
  request_id: string
  observed_at: string
  headers: Record<string, string[]>
}
export default function UpstreamLimits({
  keyID,
  showTitle = true,
}: {
  keyID: number
  showTitle?: boolean
}) {
  const { t } = useTranslation()

  const limits = useQuery({
    queryKey: ['upstream-limits', keyID],
    queryFn: () =>
      api<Observation[]>(`/api/admin/upstream-keys/${keyID}/limits`),
    refetchInterval: 15000,
    refetchOnWindowFocus: true,
  })
  return (
    <div className="space-y-3 border-t pt-3">
      {showTitle && (
        <h3 className="text-xs font-medium">{t('upstreamLimitsAndQuotas')}</h3>
      )}
      <ErrorNotice error={limits.error} />
      {limits.isPending ? (
        <p className="text-xs text-muted-foreground">{t('reading')}</p>
      ) : limits.data?.length ? (
        limits.data.map((o) => (
          <div key={o.model} className="space-y-2 text-xs">
            <div className="flex flex-wrap gap-3">
              <code>{o.model}</code>
              <span className="text-muted-foreground">
                {displayDate(o.observed_at)}
              </span>
              <Link className="text-link" to={`/requests/${o.request_id}`}>
                {t('sourceRequest')}
              </Link>
            </div>
            {quotaWindows(o.headers, o.observed_at).map((window) => {
              const expired =
                window.reset !== undefined &&
                window.reset <= limits.dataUpdatedAt
              const label = window.minutes
                ? t('quotaMinutes', { amount: window.minutes })
                : t(window.label)
              const value =
                window.remaining === undefined
                  ? t('quotaUsed', { amount: window.used })
                  : t('quotaRemaining', {
                      remaining: window.remaining,
                      limit: window.limit,
                    })
              return (
                <div key={window.label} className="space-y-1">
                  <div className="flex flex-wrap justify-between gap-x-3 tabular-nums">
                    <span>
                      {label} · {value}
                    </span>
                    {window.reset !== undefined && (
                      <span className="text-muted-foreground">
                        {t(expired ? 'pastWindow' : 'quotaReset', {
                          time: displayDate(
                            new Date(window.reset).toISOString(),
                          ),
                        })}
                      </span>
                    )}
                  </div>
                  <div
                    role="progressbar"
                    aria-label={label}
                    aria-valuetext={value}
                    aria-valuenow={window.used}
                    className="h-1.5 overflow-hidden rounded-full bg-muted"
                  >
                    <div
                      className={
                        expired
                          ? 'h-full bg-muted-foreground'
                          : 'h-full bg-primary'
                      }
                      style={{ width: window.used + '%' }}
                    />
                  </div>
                </div>
              )
            })}
            <details>
              <summary className="cursor-pointer text-muted-foreground">
                {t('quotaRaw')}
              </summary>
              <dl className="mt-2 grid gap-1">
                {Object.entries(o.headers).map(([name, value]) => (
                  <div key={name} className="flex flex-wrap gap-x-3">
                    <dt className="font-mono text-muted-foreground">{name}</dt>
                    <dd className="break-all font-mono">{value.join(', ')}</dd>
                  </div>
                ))}
              </dl>
            </details>
          </div>
        ))
      ) : (
        <p className="text-xs text-muted-foreground">
          {t('unknownTheUpstreamHasNotReported')}
        </p>
      )}
    </div>
  )
}
