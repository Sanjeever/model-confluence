import { useTranslation } from 'react-i18next'
import { useMemo, useState } from 'react'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import type { ColumnDef } from '@tanstack/react-table'
import { RefreshCw } from 'lucide-react'
import { api, type UsagePage, type UsageGroup } from '../api'
import { formatCount, formatPercent } from '../format'
import MetricCard from '../components/MetricCard'
import DataTable from '../components/DataTable'
import {
  DateRangePicker,
  ErrorNotice,
  FilterSelect,
  PageHeader,
  includesToday,
  rangeBounds,
  todayRange,
} from '../components/console'
import { Button } from '@/components/ui/button'

export default function CostsPage() {
  const { t } = useTranslation()

  const [range, setRange] = useState(() => todayRange(7))
  const [model, setModel] = useState('')
  const [from, to] = rangeBounds(range)
  const usage = useQuery({
    queryKey: ['usage', from, to, model],
    queryFn: ({ signal }) => {
      const query = new URLSearchParams({ created_from: from, created_to: to })
      if (model) query.set('virtual_model', model)
      return api<UsagePage>(`/api/admin/costs?${query}`, { signal })
    },
    placeholderData: keepPreviousData,
    refetchInterval: includesToday(range) ? 10000 : false,
  })
  const models = useQuery({
    queryKey: ['model-names'],
    queryFn: () => api<string[]>('/api/admin/model-names'),
  })
  const summary = usage.data?.summary
  const columns = useMemo<ColumnDef<UsageGroup>[]>(
    () => [
      {
        accessorKey: 'date',
        header: t('date'),
        size: 110,
        cell: ({ row }) => (
          <span className="text-xs tabular-nums">{row.original.date}</span>
        ),
      },
      {
        accessorKey: 'virtual_model',
        header: t('virtualModel'),
        cell: ({ row }) => (
          <code
            className="block max-w-40 truncate text-xs"
            title={row.original.virtual_model}
          >
            {row.original.virtual_model || '—'}
          </code>
        ),
      },
      {
        id: 'upstream',
        header: t('upstreamModelProvider'),
        size: 180,
        cell: ({ row }) => (
          <div className="max-w-44">
            <code
              className="block truncate text-xs"
              title={row.original.upstream_model}
            >
              {row.original.upstream_model || '—'}
            </code>
            <span className="mt-1 block truncate text-[11px] text-muted-foreground">
              {row.original.provider_name || '—'}
            </span>
          </div>
        ),
      },
      {
        accessorKey: 'request_count',
        header: t('requestCount'),
        size: 75,
        meta: { align: 'right' },
        cell: ({ row }) => formatCount(row.original.request_count),
      },
      ...(
        [
          { key: 'input_tokens', label: t('input') },
          { key: 'cache_read_tokens', label: t('cacheRead') },
          { key: 'cache_write_tokens', label: t('cacheWrite') },
          { key: 'output_tokens', label: t('output') },
          { key: 'reasoning_tokens', label: t('reasoning') },
          { key: 'total_tokens', label: t('tokenTotal') },
        ] as const
      ).map((item): ColumnDef<UsageGroup> => ({
        id: item.key,
        header: item.label,
        size: 90,
        meta: { align: 'right' },
        cell: ({ row }) => (
          <span className={item.key === 'total_tokens' ? 'font-medium' : ''}>
            {formatCount(row.original.usage[item.key])}
          </span>
        ),
      })),
      {
        id: 'cache_share',
        header: t('cacheRatio'),
        size: 85,
        meta: { align: 'right' },
        cell: ({ row }) =>
          formatPercent(
            row.original.usage.input_tokens
              ? row.original.usage.input_cached_tokens /
                  row.original.usage.input_tokens
              : 0,
          ),
      },
    ],
    [t],
  )
  return (
    <>
      <PageHeader title={t('usage')}>
        <Button
          variant="outline"
          size="icon"
          aria-label={t('refreshUsage')}
          disabled={usage.isFetching}
          onClick={() => usage.refetch()}
        >
          <RefreshCw className={usage.isFetching ? 'animate-spin' : ''} />
        </Button>
      </PageHeader>
      <div className="filter-bar">
        <DateRangePicker value={range} onChange={setRange} />
        <FilterSelect
          value={model}
          placeholder={t('virtualModel')}
          onChange={setModel}
          searchable
          options={
            models.data?.map((name) => ({ value: name, label: name })) ?? []
          }
        />
      </div>
      <ErrorNotice error={usage.error} retry={() => usage.refetch()} />
      <ErrorNotice error={models.error} retry={() => models.refetch()} />
      <div className="metric-strip">
        <MetricCard
          label={t('requestCount')}
          value={formatCount(summary?.request_count)}
          loading={usage.isPending}
        />
        <MetricCard
          label={t('totalTokens')}
          value={formatCount(summary?.usage.total_tokens)}
          loading={usage.isPending}
        />
        <MetricCard
          label={t('inputTokens')}
          value={formatCount(summary?.usage.input_tokens)}
          loading={usage.isPending}
        />
        <MetricCard
          label={t('outputTokens')}
          value={formatCount(summary?.usage.output_tokens)}
          loading={usage.isPending}
        />
      </div>
      <div className="mb-6 flex flex-wrap items-center gap-x-6 gap-y-3 border-b pb-5 text-xs">
        <div className="flex items-center gap-3">
          <span className="text-muted-foreground">{t('cachedInputRatio')}</span>
          <span className="font-medium tabular-nums">
            {formatPercent(
              summary
                ? summary.usage.input_tokens
                  ? summary.usage.input_cached_tokens /
                    summary.usage.input_tokens
                  : 0
                : undefined,
            )}
          </span>
        </div>
        <CacheItem
          label={t('cacheRead')}
          value={summary?.usage.cache_read_tokens}
        />
        <CacheItem
          label={t('cacheWrite')}
          value={summary?.usage.cache_write_tokens}
        />
        <CacheItem
          label={t('reasoningOutput')}
          value={summary?.usage.reasoning_tokens}
        />
        <CacheItem
          label={t('uncachedInput')}
          value={
            summary
              ? Math.max(
                  0,
                  summary.usage.input_tokens -
                    summary.usage.input_cached_tokens,
                )
              : undefined
          }
        />
      </div>
      <DataTable
        data={usage.data?.groups ?? []}
        columns={columns}
        rowID={(row) =>
          JSON.stringify([
            row.date,
            row.virtual_model,
            row.provider_name,
            row.upstream_model,
          ])
        }
        loading={usage.isPending}
        fetching={usage.isFetching}
        empty={t('noCompletedUsageRecordsMatchThese')}
        minWidth={1120}
      />
    </>
  )
}
function CacheItem({ label, value }: { label: string; value?: number }) {
  return (
    <div className="flex items-center gap-2">
      <span className="text-muted-foreground">{label}</span>
      <span className="tabular-nums">{formatCount(value)}</span>
    </div>
  )
}
