import { useQuery } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import type { ColumnDef } from '@tanstack/react-table'
import { ArrowLeft, ArrowDownRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import type { TFunction } from 'i18next'
import { Link, useLocation, useSearchParams } from 'react-router-dom'
import { api } from '../api'
import { formatCount, formatDuration, formatPercent } from '../format'
import DataTable from './DataTable'
import { Status, protocolName } from './Status'
import { displayDate, ErrorNotice } from './console'
import { Button } from './ui/button'

type Usage = {
  /** Upstream cache reads, including an explicit zero. */
  cache_read_tokens: number | null
  /** Upstream cache writes, if reported. */
  cache_write_tokens: number | null
  /** Reported output tokens. */
  output_tokens: number | null
}

type Summary = Usage & {
  /** Access-key-scoped digest. */
  session_ref: string
  /** Name of the client header used for grouping. */
  session_source: string
  /** Latest access key name in the range. */
  access_key_name: string
  /** Last requested virtual model. */
  virtual_model: string
  /** Start of the latest request in the range. */
  last_request_at: string
  /** Number of recorded requests. */
  requests: number
  /** Requests reporting cache reads. */
  reported: number
}

type Call = Usage & {
  /** Request detail target. */
  id: string
  /** Client request start time. */
  created_at: string
  /** Overall request outcome. */
  status: string
  /** Model selected by the client. */
  virtual_model: string
  /** Last attempted provider. */
  provider: string
  /** Last attempted upstream key. */
  key_name: string
  /** Actual upstream model. */
  model: string
  /** Actual upstream protocol. */
  protocol: string
  /** Total upstream attempts. */
  attempts: number
  /** Input including the cache, if known. */
  context_tokens: number | null
  /** Time to the first content delta. */
  first_content_ms: number | null
  /** Previous adjacent successful request. */
  previous_id?: string
  /** Cache reads for that request. */
  previous_read: number | null
  /** Observed differences from the preceding request. */
  changes: string[]
}

type SessionProps = {
  from: string
  to: string
  keyID: string
  live: boolean
  update: (values: Record<string, string>) => void
}

const endpoint = '/api/admin/request-sessions'
const right = { align: 'right' }

export default function RequestSessions({
  from,
  to,
  keyID,
  live,
  update,
}: SessionProps) {
  const { t } = useTranslation()
  const [params] = useSearchParams()
  const ref = params.get('session_ref')
  const timelineColumns = useMemo(() => callColumns(t), [t])
  const prefix = ref ? 'turn' : 'session'
  const page = Math.max(1, Number(params.get(prefix + '_page')) || 1)
  const size = Number(params.get(prefix + '_size')) || 10
  const query = new URLSearchParams({
    page: String(page),
    page_size: String(size),
  })
  if (!ref) {
    query.set('created_from', from)
    query.set('created_to', to)
    if (keyID) query.set('access_key_id', keyID)
  }
  const url =
    (ref ? endpoint + '/' + encodeURIComponent(ref) : endpoint) + '?' + query
  const data = useQuery<
    { summary: Summary; items: Call[] } | { items: Summary[]; total: number }
  >({
    queryKey: ['requests', 'sessions', url],
    queryFn: ({ signal }) =>
      ref
        ? api<{ summary: Summary; items: Call[] }>(url, { signal })
        : api<{ items: Summary[]; total: number }>(url, { signal }),
    refetchInterval: ref || live ? 10000 : false,
  })
  const pagination = {
    loading: data.isPending,
    fetching: data.isFetching,
    pagination: { pageIndex: page - 1, pageSize: size },
    onPaginationChange: (next: { pageIndex: number; pageSize: number }) =>
      update({
        [prefix + '_page']: String(next.pageIndex + 1),
        [prefix + '_size']: String(next.pageSize),
      }),
  }
  const columns: ColumnDef<Summary>[] = [
    {
      id: 'session',
      header: t('requestSession'),
      size: 195,
      cell: ({ row }) => (
        <div>
          <button
            type="button"
            title={row.original.session_ref}
            className="text-link cursor-pointer font-mono text-xs"
            onClick={() =>
              update({ session_ref: row.original.session_ref, turn_page: '' })
            }
          >
            {row.original.session_ref.slice(0, 12)}
          </button>
          <div className="text-xs text-muted-foreground">
            {row.original.session_source}
          </div>
        </div>
      ),
    },
    {
      accessorKey: 'last_request_at',
      header: t('sessionLastRequest'),
      cell: ({ row }) => displayDate(row.original.last_request_at),
    },
    {
      accessorKey: 'access_key_name',
      header: t('accessKey'),
      cell: ({ row }) => (
        <div className="max-w-36 truncate" title={row.original.access_key_name}>
          {row.original.access_key_name}
        </div>
      ),
    },
    {
      accessorKey: 'virtual_model',
      header: t('lastVirtualModel'),
      cell: ({ row }) => (
        <div className="max-w-44 truncate" title={row.original.virtual_model}>
          {row.original.virtual_model || '—'}
        </div>
      ),
    },
    { accessorKey: 'requests', header: t('requestCount'), meta: right },
    {
      accessorKey: 'cache_read_tokens',
      header: t('cacheRead'),
      meta: right,
      cell: ({ row }) => (
        <>
          <div>{formatCount(row.original.cache_read_tokens)}</div>
          <Coverage summary={row.original} />
        </>
      ),
    },
    {
      accessorKey: 'cache_write_tokens',
      header: t('cacheWrite'),
      meta: right,
      cell: ({ row }) => formatCount(row.original.cache_write_tokens),
    },
    {
      accessorKey: 'output_tokens',
      header: t('outputTokens'),
      meta: right,
      cell: ({ row }) => formatCount(row.original.output_tokens),
    },
  ]
  return (
    <>
      {ref && (
        <Button
          variant="ghost"
          size="sm"
          className="mb-3"
          onClick={() => update({ session_ref: '', turn_page: '' })}
        >
          <ArrowLeft />
          {t('backToSessions')}
        </Button>
      )}
      <ErrorNotice error={data.error} retry={() => data.refetch()} />
      {ref ? (
        <>
          {data.data && 'summary' in data.data && (
            <SessionHeader summary={data.data.summary} />
          )}
          <DataTable
            {...pagination}
            data={data.data && 'summary' in data.data ? data.data.items : []}
            total={
              data.data && 'summary' in data.data
                ? data.data.summary.requests
                : 0
            }
            columns={timelineColumns}
            rowID={(row) => row.id}
            minWidth={960}
          />
        </>
      ) : (
        <>
          <p className="mb-3 text-xs text-muted-foreground">
            {t('sessionListHint')}
          </p>
          <DataTable
            {...pagination}
            data={data.data && 'total' in data.data ? data.data.items : []}
            total={data.data && 'total' in data.data ? data.data.total : 0}
            columns={columns}
            rowID={(row) => row.session_ref}
            empty={t('noRequestSessions')}
            minWidth={950}
          />
        </>
      )}
    </>
  )
}

function Coverage({ summary }: { summary: Summary }) {
  const { t } = useTranslation()
  return (
    <div className="text-xs text-muted-foreground">
      {t('sessionCoverage', {
        reported: summary.reported,
        total: summary.requests,
      })}
    </div>
  )
}

function SessionHeader({ summary }: { summary: Summary }) {
  const { t } = useTranslation()
  return (
    <>
      <div className="mb-3 flex flex-wrap items-center gap-3 text-sm">
        <h2 className="font-semibold">
          {t('requestSession')} <code>{summary.session_ref.slice(0, 12)}</code>
        </h2>
        <span className="text-muted-foreground">
          {summary.access_key_name} · {summary.session_source}
        </span>
      </div>
      <dl className="mb-4 grid grid-cols-2 gap-4 border-y py-3 sm:grid-cols-4">
        {(
          [
            ['requestCount', summary.requests],
            ['cacheRead', summary.cache_read_tokens],
            ['cacheWrite', summary.cache_write_tokens],
            ['outputTokens', summary.output_tokens],
          ] as const
        ).map(([label, value]) => (
          <div key={label}>
            <dt className="text-xs text-muted-foreground">{t(label)}</dt>
            <dd className="mt-1 font-medium tabular-nums">
              {formatCount(value)}
              {label === 'cacheRead' && <Coverage summary={summary} />}
            </dd>
          </div>
        ))}
      </dl>
      <p className="mb-3 text-xs text-muted-foreground">
        {t('sessionTimelineHint')}
      </p>
    </>
  )
}

function callColumns(t: TFunction): ColumnDef<Call>[] {
  return [
    {
      id: 'request',
      header: t('requestTime'),
      size: 145,
      cell: ({ row }) => (
        <div>
          <RequestLink
            id={row.original.id}
            label={displayDate(row.original.created_at)}
          />
          <div>
            <Status value={row.original.status} />
          </div>
        </div>
      ),
    },
    {
      id: 'route',
      header: t('upstreamModelProvider'),
      size: 175,
      cell: ({ row }) => {
        const call = row.original
        const route = [call.provider, call.key_name].filter(Boolean).join(' / ')
        return (
          <div className="max-w-48">
            <div
              className="truncate"
              title={call.virtual_model + ' → ' + call.model}
            >
              {call.model || call.virtual_model || '—'}
            </div>
            <div
              className="truncate text-xs text-muted-foreground"
              title={route}
            >
              {route || '—'}
            </div>
            <div className="text-xs text-muted-foreground">
              {protocolName(call.protocol)}
              {call.attempts > 1 &&
                ' · ' + t('sessionAttempts', { amount: call.attempts })}
            </div>
          </div>
        )
      },
    },
    {
      id: 'cache',
      header: t('cacheReadWrite'),
      size: 145,
      meta: right,
      cell: ({ row }) => {
        const {
          context_tokens: input,
          cache_read_tokens: read,
          cache_write_tokens: write,
        } = row.original
        const ratio =
          input != null &&
          input > 0 &&
          read != null &&
          read >= 0 &&
          read <= input
            ? read / input
            : null
        return (
          <div className="tabular-nums">
            {formatCount(read)} / {formatCount(write)}
            {ratio != null && (
              <div
                className="mt-1 flex items-center justify-end gap-2 text-xs text-muted-foreground"
                title={t('cachedInputRatio')}
              >
                <span
                  aria-hidden
                  className="h-1.5 w-16 overflow-hidden rounded-full bg-muted"
                >
                  <span
                    className="block h-full rounded-full bg-foreground/60"
                    style={{ width: ratio * 100 + '%' }}
                  />
                </span>
                {formatPercent(ratio)}
              </div>
            )}
          </div>
        )
      },
    },
    {
      id: 'diagnosis',
      header: t('sessionDiagnostics'),
      size: 235,
      cell: ({ row }) => <CacheDiagnosis call={row.original} />,
    },
    {
      accessorKey: 'context_tokens',
      header: t('sessionContext'),
      size: 120,
      meta: right,
      cell: ({ row }) => formatCount(row.original.context_tokens),
    },
    {
      accessorKey: 'output_tokens',
      header: t('outputTokens'),
      size: 110,
      meta: right,
      cell: ({ row }) => formatCount(row.original.output_tokens),
    },
    {
      accessorKey: 'first_content_ms',
      header: t('firstContent'),
      size: 100,
      meta: right,
      cell: ({ row }) => formatDuration(row.original.first_content_ms),
    },
  ]
}

function RequestLink({ id, label }: { id: string; label: string }) {
  const location = useLocation()
  return (
    <Link
      className="text-link text-xs"
      title={id}
      to={{ pathname: '/requests/' + id, search: location.search }}
      state={{ returnTo: '/requests' + location.search }}
    >
      {label}
    </Link>
  )
}

function CacheDiagnosis({ call }: { call: Call }) {
  const { t } = useTranslation()
  const { previous_read: before, cache_read_tokens: after, changes } = call
  const drop = before != null && after != null && after < before
  if (!drop && !changes.length)
    return <span className="text-muted-foreground">—</span>
  return (
    <div className="space-y-1 text-xs whitespace-normal">
      {drop && (
        <div className="flex items-center gap-1 font-medium text-warning">
          <ArrowDownRight className="size-3.5" />
          {t('sessionCacheDrop', {
            before: formatCount(before),
            after: formatCount(after),
          })}
        </div>
      )}
      <div>
        {changes.length
          ? changes.map((change) => t('sessionChange_' + change)).join(' · ')
          : t('sessionUnknownReason')}
      </div>
      <div className="flex flex-wrap gap-x-3 gap-y-1">
        {call.previous_id && (
          <RequestLink id={call.previous_id} label={t('sessionPrevious')} />
        )}
        {drop && call.previous_id && !changes.includes('protocol') && (
          <CompareInputs
            key={call.previous_id}
            id={call.id}
            previous={call.previous_id}
          />
        )}
      </div>
    </div>
  )
}

function CompareInputs({ id, previous }: { id: string; previous: string }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const result = useQuery({
    queryKey: ['requests', 'cache-comparison', id, previous],
    enabled: open,
    staleTime: Infinity,
    queryFn: ({ signal }) =>
      api<{
        available: boolean
        system_changed?: boolean
        tools_changed?: boolean
      }>(
        '/api/admin/requests/' +
          id +
          '/cache-comparison?previous_id=' +
          encodeURIComponent(previous),
        { signal },
      ),
  })
  if (!open)
    return (
      <button
        type="button"
        className="text-link cursor-pointer"
        onClick={() => setOpen(true)}
      >
        {t('compareSessionInputs')}
      </button>
    )
  if (result.error)
    return <ErrorNotice error={result.error} retry={() => result.refetch()} />
  if (!result.data) return <span role="status">{t('loading')}</span>
  const { available, system_changed, tools_changed } = result.data
  return (
    <span className="basis-full text-muted-foreground" role="status">
      {!available
        ? t('sessionInputsUnavailable')
        : [
            system_changed && t('sessionSystemChanged'),
            tools_changed && t('sessionToolsChanged'),
          ]
            .filter(Boolean)
            .join(' · ') || t('sessionInputsUnchanged')}
    </span>
  )
}
