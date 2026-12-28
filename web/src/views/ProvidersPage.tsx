import { useTranslation } from 'react-i18next'
import UpstreamLimits from '../components/UpstreamLimits'
import { useState } from 'react'
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { Link, useLocation } from 'react-router-dom'
import type { ColumnDef } from '@tanstack/react-table'
import { Pencil, Plus, Trash2 } from 'lucide-react'
import { api, type DeleteResult, type Page, type Provider } from '../api'
import DataTable from '../components/DataTable'
import OAuthAccounts from '../components/OAuthAccounts'
import { Status, protocolName } from '../components/Status'
import {
  ConfirmButton,
  CopyButton,
  ErrorNotice,
  FilterSelect,
  PageHeader,
  SearchField,
} from '../components/console'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { useCatalogFilters } from '@/hooks/use-catalog-filters'

export default function ProvidersPage() {
  const { t } = useTranslation()

  const filters = useCatalogFilters()
  const client = useQueryClient()
  const location = useLocation()
  const providers = useQuery({
    queryKey: [
      'providers',
      filters.page,
      filters.pageSize,
      filters.name,
      filters.enabled,
      filters.authType,
    ],
    queryFn: () => {
      const query = new URLSearchParams({
        page: String(filters.page),
        page_size: String(filters.pageSize),
      })
      if (filters.name) query.set('name', filters.name)
      if (filters.enabled) query.set('enabled', filters.enabled)
      if (filters.authType) query.set('auth_type', filters.authType)
      return api<Page<Provider>>(`/api/admin/providers?${query}`)
    },
    placeholderData: keepPreviousData,
  })
  function refresh() {
    client.invalidateQueries({ queryKey: ['providers'] })
    client.invalidateQueries({ queryKey: ['setup'] })
    client.invalidateQueries({ queryKey: ['provider-options'] })
    client.invalidateQueries({ queryKey: ['health'] })
  }
  const toggle = useMutation({
    mutationFn: ({ id, enabled }: { id: number; enabled: boolean }) =>
      api(`/api/admin/providers/${id}`, {
        method: 'PATCH',
        body: JSON.stringify({ enabled }),
      }),
    onSuccess: refresh,
  })
  const remove = useMutation({
    mutationFn: (id: number) =>
      api<DeleteResult>(`/api/admin/providers/${id}`, { method: 'DELETE' }),
    onSuccess: refresh,
  })
  const editor = (id: number) => `/providers/${id}/edit${location.search}`
  const columns: ColumnDef<Provider>[] = [
    {
      accessorKey: 'name',
      header: t('providers'),
      cell: ({ row }) => (
        <Link className="text-link font-medium" to={editor(row.original.id)}>
          {row.original.name}
        </Link>
      ),
    },
    {
      accessorKey: 'auth_type',
      header: t('authentication'),
      size: 170,
      cell: ({ row }) => (
        <span className="text-xs text-muted-foreground">
          {row.original.kind === 'codex_oauth'
            ? 'Codex OAuth'
            : row.original.kind === 'antigravity_oauth'
              ? t('antigravityOauthExperimentalLabel')
              : row.original.auth_type === 'bearer'
                ? 'Bearer'
                : row.original.auth_type === 'custom'
                  ? row.original.auth_header
                  : 'x-api-key'}
        </span>
      ),
    },
    {
      accessorKey: 'endpoints',
      header: t('protocol'),
      size: 300,
      cell: ({ row }) => (
        <span className="text-xs text-muted-foreground">
          {Object.keys(row.original.endpoints).map(protocolName).join(' · ') ||
            '—'}
        </span>
      ),
    },
    {
      accessorKey: 'keys',
      header: t('credentialPool'),
      size: 110,
      cell: ({ row }) => (
        <span className="text-xs tabular-nums">
          {t(row.original.kind === 'generic' ? 'keys' : 'accounts', {
            amount: row.original.keys.length,
          })}
        </span>
      ),
    },
    {
      accessorKey: 'enabled',
      header: t('enable'),
      size: 70,
      cell: ({ row }) => (
        <Switch
          aria-label={t('enableName', { name: row.original.name })}
          checked={row.original.enabled}
          disabled={
            toggle.isPending && toggle.variables?.id === row.original.id
          }
          onCheckedChange={(enabled) =>
            toggle.mutate({ id: row.original.id, enabled })
          }
        />
      ),
    },
    {
      id: 'actions',
      header: '',
      size: 85,
      cell: ({ row }) => (
        <div className="flex justify-end gap-1">
          <Button variant="ghost" size="icon-sm" asChild>
            <Link
              to={editor(row.original.id)}
              aria-label={t('editName', { name: row.original.name })}
            >
              <Pencil />
            </Link>
          </Button>
          <ConfirmButton
            title={t('deleteProvider')}
            description={t('providersUsedByModelRoutesCannot')}
            pending={remove.isPending}
            onConfirm={() => remove.mutate(row.original.id)}
          >
            <Button
              variant="ghost"
              size="icon-sm"
              className="text-muted-foreground hover:text-destructive"
              aria-label={t('deleteName', { name: row.original.name })}
            >
              <Trash2 />
            </Button>
          </ConfirmButton>
        </div>
      ),
    },
  ]
  return (
    <>
      <PageHeader title={t('providers')}>
        <Button asChild>
          <Link to={`/providers/new${location.search}`}>
            <Plus />
            {t('addProvider')}
          </Link>
        </Button>
      </PageHeader>
      <div className="filter-bar">
        <SearchField
          key={filters.name}
          value={filters.name}
          placeholder={t('searchByName')}
          onChange={(name) => filters.update({ name })}
        />
        <FilterSelect
          value={filters.enabled}
          placeholder={t('status')}
          options={[
            { value: 'true', label: t('enabled') },
            { value: 'false', label: t('disabled') },
          ]}
          onChange={(enabled) => filters.update({ enabled })}
        />
        <FilterSelect
          value={filters.authType}
          placeholder={t('authMethod')}
          options={[
            { value: 'bearer', label: 'Bearer' },
            { value: 'x-api-key', label: 'x-api-key' },
            { value: 'custom', label: t('customHeader') },
            { value: 'oauth', label: 'OAuth' },
          ]}
          onChange={(auth_type) => filters.update({ auth_type })}
        />
      </div>
      <ErrorNotice error={providers.error} retry={() => providers.refetch()} />
      <ErrorNotice error={toggle.error ?? remove.error} />
      <DataTable
        data={providers.data?.items ?? []}
        columns={columns}
        rowID={(row) => String(row.id)}
        loading={providers.isPending}
        fetching={providers.isFetching}
        total={providers.data?.total ?? 0}
        pagination={filters.pagination}
        onPaginationChange={filters.onPaginationChange}
        empty={
          filters.name || filters.enabled || filters.authType
            ? t('noMatchingProviders')
            : t('noProviders')
        }
        minWidth={920}
        expanded={(record) =>
          record.kind !== 'generic' ? (
            <OAuthAccounts provider={record} />
          ) : (
            <ProviderDetails provider={record} />
          )
        }
      />
    </>
  )
}
function ProviderDetails({ provider }: { provider: Provider }) {
  const { t } = useTranslation()

  return (
    <div className="grid gap-6 lg:grid-cols-2">
      <section className="min-w-0">
        <h2 className="section-heading">{t('protocolEndpoints')}</h2>
        <div className="space-y-3">
          {Object.entries(provider.endpoints).map(([key, value]) => (
            <div key={key}>
              <span className="block text-xs text-muted-foreground">
                {protocolName(key)}
              </span>
              <code className="mt-1 block break-all text-xs">{value}</code>
            </div>
          ))}
        </div>
      </section>
      <section className="min-w-0">
        <h2 className="section-heading">{t('upstreamKeyPool')}</h2>
        <div className="divide-y">
          {provider.keys.map((key) => (
            <div key={key.id} className="space-y-2 py-2 first:pt-0">
              <div className="flex items-center justify-between gap-2">
                <span className="text-xs font-medium">
                  {key.name || t('keyId', { id: key.position + 1 })}
                </span>
                <div className="flex items-center gap-3">
                  <span className="text-xs text-muted-foreground">
                    {key.enabled ? t('enabled') : t('disabled')}
                  </span>
                  <Status value={key.runtime_status} />
                </div>
              </div>
              <div className="flex items-center gap-1">
                <code
                  className="min-w-0 flex-1 truncate text-xs"
                  title={key.secret}
                >
                  {key.secret || '—'}
                </code>
                <CopyButton
                  value={key.secret ?? ''}
                  label={t('copyUpstreamKey')}
                />
              </div>
              <KeyLimits id={key.id} />
            </div>
          ))}
        </div>
      </section>
    </div>
  )
}

function KeyLimits({ id }: { id: number }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  return (
    <details onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary className="cursor-pointer text-xs text-muted-foreground">
        {t('upstreamLimitsAndQuotas')}
      </summary>
      {open && <UpstreamLimits keyID={id} showTitle={false} />}
    </details>
  )
}
