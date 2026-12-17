import { useTranslation } from 'react-i18next'
import { useMemo } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ColumnDef } from '@tanstack/react-table'
import { RefreshCw } from 'lucide-react'
import { Link } from 'react-router-dom'
import {
  api,
  type CandidateHealth,
  type HealthOverview,
  type UpstreamKeyHealth,
} from '../api'
import { formatCount } from '../format'
import DataTable from '../components/DataTable'
import MetricCard from '../components/MetricCard'
import { Status } from '../components/Status'
import {
  ConfirmButton,
  ErrorNotice,
  PageHeader,
  displayDate,
} from '../components/console'
import { Button } from '@/components/ui/button'

type ModelCooldown = HealthOverview['model_cooldowns'][number]
export default function HealthPage() {
  const { t } = useTranslation()

  const client = useQueryClient()
  const health = useQuery({
    queryKey: ['health'],
    queryFn: () => api<HealthOverview>('/api/admin/health'),
    refetchInterval: 10000,
  })
  const reset = useMutation({
    mutationFn: (id: number) =>
      api(`/api/admin/upstream-keys/${id}/reset-runtime`, { method: 'POST' }),
    onSuccess: () => {
      client.invalidateQueries({ queryKey: ['health'] })
      client.invalidateQueries({ queryKey: ['providers'] })
    },
  })
  const keys = useMemo<ColumnDef<UpstreamKeyHealth>[]>(
    () => [
      {
        accessorKey: 'provider_name',
        header: t('providers'),
        cell: ({ row }) => (
          <span className="font-medium">{row.original.provider_name}</span>
        ),
      },
      {
        accessorKey: 'name',
        header: t('keyAccount'),
        cell: ({ row }) => (
          <span className="block max-w-44 truncate" title={row.original.name}>
            {row.original.name || t('keyId', { id: row.original.position + 1 })}
          </span>
        ),
      },
      {
        accessorKey: 'enabled',
        header: t('adminStatus'),
        size: 100,
        cell: ({ row }) => (
          <span className="text-xs text-muted-foreground">
            {row.original.enabled ? t('enabled') : t('disabled')}
          </span>
        ),
      },
      {
        accessorKey: 'runtime_status',
        header: t('runtimeStatus'),
        size: 110,
        cell: ({ row }) => <Status value={row.original.runtime_status} />,
      },
      {
        accessorKey: 'recover_at',
        header: t('recoveryTime'),
        size: 160,
        cell: ({ row }) => (
          <span className="text-xs tabular-nums">
            {displayDate(row.original.recover_at)}
          </span>
        ),
      },
      {
        id: 'expires',
        header: t('expiration'),
        size: 165,
        cell: ({ row }) => (
          <div className="text-xs tabular-nums">
            {displayDate(
              row.original.provider_kind === 'generic'
                ? row.original.expires_at
                : row.original.access_token_expires_at,
            )}
            {row.original.provider_kind !== 'generic' && (
              <span className="mt-1 block text-[11px] text-muted-foreground">
                {t('accessToken')}
              </span>
            )}
          </div>
        ),
      },
      {
        accessorKey: 'last_used_at',
        header: t('lastUsed'),
        size: 160,
        cell: ({ row }) => (
          <span className="text-xs tabular-nums">
            {displayDate(row.original.last_used_at)}
          </span>
        ),
      },
      {
        accessorKey: 'runtime_reason',
        header: t('reason'),
        cell: ({ row }) => (
          <code
            title={row.original.runtime_reason}
            className="block max-w-44 truncate text-xs text-muted-foreground"
          >
            {row.original.runtime_reason || '—'}
          </code>
        ),
      },
      {
        id: 'action',
        header: '',
        size: 100,
        cell: ({ row }) =>
          row.original.provider_kind !== 'generic' &&
          row.original.runtime_status === 'auth_invalid' ? (
            <span className="text-xs text-muted-foreground">
              {t('reimportRequired')}
            </span>
          ) : row.original.enabled &&
            row.original.runtime_status !== 'available' ? (
            <ConfirmButton
              title={t('resetKeyRuntimeStatus')}
              description={t('confirmThatTheProviderHasRestored')}
              destructive={false}
              pending={reset.isPending}
              onConfirm={() => reset.mutate(row.original.id)}
            >
              <Button
                variant="ghost"
                size="sm"
                disabled={
                  reset.isPending && reset.variables === row.original.id
                }
              >
                {t('resetStatus')}
              </Button>
            </ConfirmButton>
          ) : null,
      },
    ],
    [t, reset.isPending, reset.variables],
  )
  const candidates = useMemo<ColumnDef<CandidateHealth>[]>(
    () => [
      {
        accessorKey: 'virtual_model',
        header: t('virtualModel'),
        cell: ({ row }) => (
          <code className="text-xs">{row.original.virtual_model || '—'}</code>
        ),
      },
      {
        accessorKey: 'upstream_model',
        header: t('upstreamModel'),
        cell: ({ row }) => (
          <code
            className="block max-w-48 truncate text-xs"
            title={row.original.upstream_model}
          >
            {row.original.upstream_model || '—'}
          </code>
        ),
      },
      { accessorKey: 'provider_name', header: t('providers') },
      {
        accessorKey: 'failed_count',
        header: t('failureCount'),
        size: 90,
        meta: { align: 'right' },
      },
      {
        accessorKey: 'last_failed_at',
        header: t('lastFailure'),
        size: 160,
        cell: ({ row }) => (
          <span className="text-xs tabular-nums">
            {displayDate(row.original.last_failed_at)}
          </span>
        ),
      },
      {
        accessorKey: 'last_failure',
        header: t('lastFailureReason'),
        size: 240,
        cell: ({ row }) => (
          <code
            title={row.original.last_failure}
            className="block max-w-64 truncate text-xs text-muted-foreground"
          >
            {row.original.last_failure}
          </code>
        ),
      },
    ],
    [t],
  )
  const cooldowns = useMemo<ColumnDef<ModelCooldown>[]>(
    () => [
      { accessorKey: 'provider_name', header: t('providers') },
      { accessorKey: 'account_name', header: t('account') },
      {
        accessorKey: 'upstream_model',
        header: t('upstreamModel'),
        cell: ({ row }) => (
          <code className="text-xs">{row.original.upstream_model}</code>
        ),
      },
      { accessorKey: 'reason', header: t('reason') },
      {
        accessorKey: 'recover_at',
        header: t('recoveryTime'),
        cell: ({ row }) => (
          <span className="text-xs tabular-nums">
            {displayDate(row.original.recover_at)}
          </span>
        ),
      },
      {
        id: 'actions',
        header: '',
        size: 100,
        cell: ({ row }) => (
          <ConfirmButton
            title={t('clearModelCooldownsForThisAccount')}
            description={t('thisResetsTheAccountsRuntimeStatus')}
            destructive={false}
            pending={reset.isPending}
            onConfirm={() => reset.mutate(row.original.upstream_key_id)}
          >
            <Button size="sm" variant="ghost" disabled={reset.isPending}>
              {t('resetStatus')}
            </Button>
          </ConfirmButton>
        ),
      },
    ],
    [t, reset.isPending],
  )
  return (
    <>
      <PageHeader title={t('upstreamHealth')}>
        <Button
          variant="outline"
          size="icon"
          aria-label={t('refreshHealth')}
          disabled={health.isFetching}
          onClick={() => health.refetch()}
        >
          <RefreshCw className={health.isFetching ? 'animate-spin' : ''} />
        </Button>
      </PageHeader>
      <ErrorNotice error={health.error} retry={() => health.refetch()} />
      <ErrorNotice error={reset.error} />
      {!!health.data?.candidate_cooldowns?.length && (
        <section className="mb-5 rounded-md border p-4">
          <h2 className="mb-3 text-sm font-medium">
            {t('liveCandidateCooldowns')}
          </h2>
          <div className="divide-y">
            {health.data.candidate_cooldowns.map((item) => (
              <div
                key={item.candidate_id}
                className="flex flex-wrap gap-4 py-2 text-xs"
              >
                <span>
                  {t('candidate')} {item.candidate_id}
                </span>
                <span>
                  {t('consecutiveFailures', { amount: item.failures })}
                </span>
                <span>
                  {item.probing
                    ? t('probing')
                    : new Date(item.recover_at) > new Date()
                      ? t('cooldownUntil', {
                          time: displayDate(item.recover_at),
                        })
                      : t('waitingForTheNextRequestTo')}
                </span>
              </div>
            ))}
          </div>
        </section>
      )}
      <div className="metric-strip lg:grid-cols-3">
        <MetricCard
          label={t('unhealthyKeys')}
          value={formatCount(health.data?.abnormal_key_count)}
          loading={health.isPending}
        />
        <MetricCard
          label={t('recentCandidateFailures')}
          value={formatCount(health.data?.failed_candidates)}
          loading={health.isPending}
        />
        <MetricCard
          label={t('modelsWithoutRoutes')}
          value={formatCount(health.data?.unrouted_models.length)}
          loading={health.isPending}
        />
      </div>
      {!!health.data?.unrouted_models.length && (
        <section className="mb-6 rounded-md border border-destructive/25 bg-destructive/5 px-4 py-3">
          <h2 className="mb-2 text-xs font-medium text-destructive">
            {t('noAvailableRoute')}
          </h2>
          <div className="flex flex-wrap gap-x-4 gap-y-2">
            {health.data.unrouted_models.map((name) => (
              <Link
                key={name}
                to={`/models?name=${encodeURIComponent(name)}`}
                className="text-link font-mono text-xs"
              >
                {name}
              </Link>
            ))}
          </div>
        </section>
      )}
      <section>
        <h2 className="section-heading">{t('keyPoolStatus')}</h2>
        <DataTable
          data={health.data?.keys ?? []}
          columns={keys}
          rowID={(row) => String(row.id)}
          loading={health.isPending}
          fetching={health.isFetching}
          empty={t('noUpstreamKeys')}
          minWidth={1140}
        />
      </section>
      {!!health.data?.model_cooldowns.length && (
        <section className="section">
          <h2 className="section-heading">{t('modelCooldowns')}</h2>
          <DataTable
            data={health.data.model_cooldowns}
            columns={cooldowns}
            rowID={(row) => `${row.upstream_key_id}:${row.upstream_model}`}
          />
        </section>
      )}
      <section className="section">
        <h2 className="section-heading">{t('recentCandidateFailures')}</h2>
        <DataTable
          data={health.data?.candidates ?? []}
          columns={candidates}
          rowID={(row) => String(row.candidate_id)}
          loading={health.isPending}
          empty={t('noRecentCandidateFailures')}
          minWidth={960}
        />
      </section>
    </>
  )
}
