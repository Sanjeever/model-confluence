import { useTranslation } from 'react-i18next'
import { useMemo, useState } from 'react'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { Link, useLocation } from 'react-router-dom'
import type { ColumnDef } from '@tanstack/react-table'
import { RefreshCw } from 'lucide-react'
import {
  api,
  type PerformanceOverview,
  type PerformanceRequest,
  type VirtualModelPerformance,
} from '../api'
import {
  formatCount,
  formatDuration,
  formatPercent,
  formatTPS,
} from '../format'
import MetricCard from '../components/MetricCard'
import DataTable from '../components/DataTable'
import { ProtocolFlow, Status } from '../components/Status'
import {
  DateRangePicker,
  ErrorNotice,
  PageHeader,
  displayDate,
  includesToday,
  rangeBounds,
  todayRange,
} from '../components/console'
import { Button } from '@/components/ui/button'

const statuses = [
  {
    key: 'completed',
    label: 'completed',
    color: 'var(--success)',
  },
  {
    key: 'failed',
    label: 'failed',
    color: 'var(--destructive)',
  },
  {
    key: 'cancelled',
    label: 'cancelled',
    color: 'var(--muted-foreground)',
  },
  {
    key: 'in_progress',
    label: 'inProgress',
    color: 'var(--info)',
  },
] as const
export default function PerformancePage() {
  const { t } = useTranslation()

  const [range, setRange] = useState(() => todayRange())
  const location = useLocation()
  const [from, to] = rangeBounds(range)
  const performance = useQuery({
    queryKey: ['performance', from, to],
    queryFn: ({ signal }) =>
      api<PerformanceOverview>(
        `/api/admin/performance?${new URLSearchParams({ created_from: from, created_to: to })}`,
        { signal },
      ),
    placeholderData: keepPreviousData,
    refetchInterval: includesToday(range) ? 10000 : false,
  })
  const overview = performance.data
  const modelColumns = useMemo<ColumnDef<VirtualModelPerformance>[]>(
    () => [
      {
        accessorKey: 'virtual_model',
        header: t('virtualModel'),
        size: 160,
        cell: ({ row }) => (
          <code
            className="block max-w-44 truncate text-xs"
            title={row.original.virtual_model}
          >
            {row.original.virtual_model || t('unspecified')}
          </code>
        ),
      },
      {
        accessorKey: 'request_count',
        header: t('requestCount'),
        size: 90,
        meta: { align: 'right' },
        cell: ({ row }) => formatCount(row.original.request_count),
      },
      {
        accessorKey: 'success_rate',
        header: t('successRate'),
        size: 90,
        meta: { align: 'right' },
        cell: ({ row }) => formatPercent(row.original.success_rate),
      },
      {
        id: 'ttft_p50',
        header: () => <span title={t('ttftHint')}>{t('ttftP50')}</span>,
        size: 100,
        meta: { align: 'right' },
        cell: ({ row }) =>
          formatDuration(row.original.first_content_latency.p50),
      },
      {
        id: 'ttft_p95',
        header: () => <span title={t('ttftHint')}>{t('ttftP95')}</span>,
        size: 100,
        meta: { align: 'right' },
        cell: ({ row }) =>
          formatDuration(row.original.first_content_latency.p95),
      },
      {
        id: 'tps_p50',
        header: () => <span title={t('tpsHint')}>{t('tpsP50')}</span>,
        size: 100,
        meta: { align: 'right' },
        cell: ({ row }) => formatTPS(row.original.tps.p50),
      },
      {
        id: 'tps_p95',
        header: () => <span title={t('tpsHint')}>{t('tpsP95')}</span>,
        size: 100,
        meta: { align: 'right' },
        cell: ({ row }) => formatTPS(row.original.tps.p95),
      },
      {
        id: 'samples',
        header: t('ttftTpsSamples'),
        size: 140,
        meta: { align: 'right' },
        cell: ({ row }) =>
          `${formatCount(row.original.first_content_latency.sample_count)} / ${formatCount(row.original.tps.sample_count)}`,
      },
    ],
    [t],
  )
  const columns = useMemo<ColumnDef<PerformanceRequest>[]>(
    () => [
      {
        accessorKey: 'created_at',
        header: t('requestTime'),
        size: 160,
        cell: ({ row }) => (
          <Link
            className="text-link text-xs tabular-nums"
            to={`/requests/${row.original.id}`}
            state={{ returnTo: location.pathname + location.search }}
          >
            {displayDate(row.original.created_at)}
          </Link>
        ),
      },
      {
        accessorKey: 'virtual_model',
        header: t('model'),
        cell: ({ row }) => (
          <code
            className="block max-w-40 truncate text-xs"
            title={row.original.virtual_model}
          >
            {row.original.virtual_model || t('unspecified')}
          </code>
        ),
      },
      {
        id: 'upstream',
        header: t('upstream'),
        cell: ({ row }) => (
          <div className="max-w-44">
            <span className="block truncate text-xs">
              {row.original.provider_name || t('notCalled')}
            </span>
            {row.original.upstream_model && (
              <code
                className="mt-1 block truncate text-[11px] text-muted-foreground"
                title={row.original.upstream_model}
              >
                {row.original.upstream_model}
              </code>
            )}
          </div>
        ),
      },
      {
        id: 'protocol',
        header: t('protocol'),
        size: 210,
        cell: ({ row }) => (
          <ProtocolFlow
            inbound={row.original.inbound_protocol}
            upstream={row.original.upstream_protocol}
          />
        ),
      },
      {
        accessorKey: 'status',
        header: t('status'),
        size: 100,
        cell: ({ row }) => <Status value={row.original.status} />,
      },
      {
        accessorKey: 'first_content_ms',
        header: t('firstContent'),
        size: 85,
        meta: { align: 'right' },
        cell: ({ row }) => formatDuration(row.original.first_content_ms),
      },
      {
        accessorKey: 'total_ms',
        header: t('totalTime'),
        size: 85,
        meta: { align: 'right' },
        cell: ({ row }) => formatDuration(row.original.total_ms),
      },
      {
        id: 'response',
        header: t('response'),
        size: 210,
        cell: ({ row }) => (
          <span
            title={row.original.error_message || undefined}
            className={`block max-w-52 truncate text-xs ${row.original.error_message ? 'text-destructive' : 'text-muted-foreground'}`}
          >
            {row.original.error_message ||
              (row.original.response_status
                ? `HTTP ${row.original.response_status}`
                : '—')}
          </span>
        ),
      },
    ],
    [t, location.pathname, location.search],
  )
  return (
    <>
      <PageHeader title={t('performance')}>
        <Button
          variant="outline"
          size="icon"
          aria-label={t('refreshPerformance')}
          disabled={performance.isFetching}
          onClick={() => performance.refetch()}
        >
          <RefreshCw className={performance.isFetching ? 'animate-spin' : ''} />
        </Button>
      </PageHeader>
      <div className="filter-bar">
        <DateRangePicker value={range} onChange={setRange} />
      </div>
      <ErrorNotice
        error={performance.error}
        retry={() => performance.refetch()}
      />
      <div className="metric-strip">
        <MetricCard
          label={t('requestCount')}
          value={formatCount(overview?.request_count)}
          loading={performance.isPending}
        />
        <MetricCard
          label={t('successRate')}
          value={formatPercent(overview?.success_rate)}
          loading={performance.isPending}
        />
        <MetricCard
          label={t('p95FirstContent')}
          value={formatDuration(overview?.first_content_latency.p95)}
          loading={performance.isPending}
        />
        <MetricCard
          label={t('p95TotalTime')}
          value={formatDuration(overview?.total_latency.p95)}
          loading={performance.isPending}
        />
      </div>
      <section>
        <h2 className="section-heading">{t('virtualModelPerformance')}</h2>
        <DataTable
          data={overview?.virtual_models ?? []}
          columns={modelColumns}
          rowID={(row) => row.virtual_model}
          loading={performance.isPending}
          fetching={performance.isFetching}
          empty={t('noRequestsInThisDateRange')}
          minWidth={980}
        />
      </section>
      <section>
        <h2 className="section-heading">{t('failedAndSlowRequests')}</h2>
        <DataTable
          data={overview?.attention_requests ?? []}
          columns={columns}
          rowID={(row) => row.id}
          loading={performance.isPending}
          fetching={performance.isFetching}
          empty={
            overview?.request_count
              ? t('noFailedOrSlowRequestsIn')
              : t('noRequestsInThisDateRange')
          }
          minWidth={1080}
        />
      </section>
      <section className="section">
        <h2 className="section-heading">{t('statusBreakdown')}</h2>
        <div className="flex h-1.5 overflow-hidden rounded-full bg-muted">
          {statuses.map((item) => (
            <div
              key={item.key}
              title={`${t(item.label)} ${overview?.status_counts[item.key] ?? 0}`}
              style={{
                width: overview?.request_count
                  ? `${(overview.status_counts[item.key] / overview.request_count) * 100}%`
                  : '0%',
                backgroundColor: item.color,
              }}
            />
          ))}
        </div>
        <div className="mt-3 flex flex-wrap gap-x-6 gap-y-2">
          {statuses.map((item) => (
            <div key={item.key} className="flex items-center gap-2">
              <Status value={item.key} />
              <span className="text-xs tabular-nums">
                {formatCount(overview?.status_counts[item.key])}
              </span>
            </div>
          ))}
        </div>
      </section>
    </>
  )
}
