import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useQueryClient, useMutation } from '@tanstack/react-query'
import { api, type ProviderOption, type CandidateProtocol } from '../api'
import { defaultProtocol } from '../modelDefaults'
import { CatalogResults, type ModelCatalog } from './CatalogResults'
import { protocolName } from './Status'
import { ErrorNotice } from './console'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { NativeSelect } from './ui/native-select'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogFooter,
} from './ui/dialog'

type Protocol = CandidateProtocol['protocol']
const protocols: Protocol[] = [
  'chat_completions',
  'responses',
  'messages',
  'antigravity',
]
type Row = {
  upstream: string
  name: string
  selected: boolean
  saved?: string
  error?: Error
}

export function BatchModels({ providers }: { providers: ProviderOption[] }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const available = providers.filter(
    (p) => p.kind !== 'codex_oauth' && p.enabled,
  )
  if (!available.length) return null
  return (
    <Dialog
      open={open}
      onOpenChange={(value) => {
        if (!busy) setOpen(value)
      }}
    >
      <Button variant="outline" onClick={() => setOpen(true)}>
        {t('fromCatalog')}
      </Button>
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{t('fromCatalog')}</DialogTitle>
          <DialogDescription>{t('batchHint')}</DialogDescription>
        </DialogHeader>
        <BatchForm providers={available} busy={busy} setBusy={setBusy} />
      </DialogContent>
    </Dialog>
  )
}

function BatchForm({
  providers,
  busy,
  setBusy,
}: {
  providers: ProviderOption[]
  busy: boolean
  setBusy: (busy: boolean) => void
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const [providerID, setID] = useState(0)
  const [protocol, setProtocol] = useState<Protocol>()
  const [prefix, setPrefix] = useState('')
  const [filter, setFilter] = useState('')
  const [rows, setRows] = useState<Row[]>([])
  const provider = providers.find((p) => p.id === providerID)
  const available = protocols.filter((p) => provider?.endpoints[p])
  const catalog = useMutation({
    mutationFn: (id: number) =>
      api<ModelCatalog>(`/api/admin/providers/${id}/models`),
    onSuccess: (result) => {
      const models =
        result.directories?.find(
          (d) => protocol && d.protocols.includes(protocol),
        )?.models ?? result.models
      setRows(
        Array.from(new Set(models), (upstream) => ({
          upstream,
          name: upstream,
          selected: false,
        })),
      )
    },
  })
  const pending = rows.filter((r) => r.selected && !r.saved)
  const nameOf = (r: Row) => r.saved ?? (prefix + r.name).trim()
  const names = pending.map(nameOf)
  const duplicate = new Set(names).size !== names.length
  const matches = (row: Row) =>
    row.upstream.toLowerCase().includes(filter.toLowerCase())
  const visible = rows.filter((r) => r.error || matches(r))
  function update(row: Row, patch: Partial<Row>) {
    setRows((current) =>
      current.map((r) =>
        r.upstream === row.upstream ? { ...r, ...patch } : r,
      ),
    )
  }
  async function create() {
    if (!protocol || !provider) return
    setBusy(true)
    try {
      for (const row of pending) {
        const name = nameOf(row)
        try {
          await api('/api/admin/models', {
            method: 'POST',
            body: JSON.stringify({
              name,
              candidates: [
                {
                  provider_id: provider.id,
                  upstream_model: row.upstream,
                  default_max_output_tokens: 16384,
                  max_output_tokens: 65536,
                  protocols: [defaultProtocol(protocol, 0)],
                },
              ],
            }),
          })
          update(row, { saved: name, selected: false, error: undefined })
        } catch (error) {
          if (!(error instanceof Error)) throw error
          update(row, { error })
        }
      }
    } finally {
      setBusy(false)
      for (const key of [
        'models',
        'model-names',
        'health',
        'connection',
        'setup',
      ])
        client.invalidateQueries({ queryKey: [key] })
    }
  }
  const locked = busy || catalog.isPending
  return (
    <>
      <fieldset disabled={locked} className="flex flex-wrap gap-2">
        <NativeSelect
          aria-label={t('providers')}
          value={providerID}
          disabled={!!rows.length}
          onChange={(e) => {
            setID(Number(e.target.value))
            setProtocol(undefined)
            catalog.reset()
          }}
        >
          <option value={0} disabled>
            {t('selectProvider')}
          </option>
          {providers.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </NativeSelect>
        <NativeSelect
          aria-label={t('upstreamProtocol')}
          value={protocol ?? ''}
          disabled={!!rows.length}
          onChange={(e) =>
            setProtocol(available.find((p) => p === e.target.value))
          }
        >
          <option value="" disabled>
            {t('upstreamProtocol')}
          </option>
          {available.map((p) => (
            <option key={p} value={p}>
              {protocolName(p)}
            </option>
          ))}
        </NativeSelect>
        {!rows.length && (
          <Button
            variant="outline"
            disabled={!protocol || !provider}
            onClick={() => catalog.mutate(providerID)}
          >
            {catalog.isPending ? t('loading') : t('fetchModels')}
          </Button>
        )}
      </fieldset>
      <ErrorNotice error={catalog.error} />
      {catalog.data && <CatalogResults catalog={catalog.data} />}
      {!!rows.length && (
        <fieldset disabled={busy} className="space-y-3">
          <div className="flex gap-2">
            <Input
              placeholder={t('upstreamModelName')}
              aria-label={t('upstreamModelName')}
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
            />
            <Input
              placeholder={t('modelPrefix')}
              aria-label={t('modelPrefix')}
              value={prefix}
              onChange={(e) => setPrefix(e.target.value)}
            />
          </div>
          <label className="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={
                visible.some((r) => !r.saved) &&
                visible.every((r) => r.saved || r.selected)
              }
              onChange={(e) =>
                setRows(
                  rows.map((r) =>
                    matches(r) && !r.saved
                      ? { ...r, selected: e.target.checked }
                      : r,
                  ),
                )
              }
            />
            {t('selectMatching')}
          </label>
          <div className="max-h-[40dvh] divide-y overflow-y-auto">
            {visible.map((row) => (
              <div
                key={row.upstream}
                className="grid grid-cols-2 items-center gap-2 py-2 text-sm"
              >
                <label className="flex min-w-0 items-center gap-2 break-all">
                  <input
                    type="checkbox"
                    checked={row.selected}
                    disabled={!!row.saved}
                    onChange={(e) =>
                      update(row, { selected: e.target.checked })
                    }
                  />
                  {row.upstream}
                </label>
                {row.saved ? (
                  <span className="break-all text-success">
                    {t('createdRoute', { name: row.saved })}
                  </span>
                ) : (
                  <div className="flex min-w-0 items-center gap-1">
                    <span className="max-w-1/3 truncate">{prefix}</span>
                    <Input
                      aria-label={t('routeFor', { name: row.upstream })}
                      value={row.name}
                      onChange={(e) =>
                        update(row, { name: e.target.value, error: undefined })
                      }
                    />
                  </div>
                )}
                {row.error && (
                  <span className="col-span-2 text-destructive">
                    {row.error.message}
                  </span>
                )}
              </div>
            ))}
          </div>
          {duplicate && (
            <p role="alert" className="text-sm text-destructive">
              {t('duplicateRoutes')}
            </p>
          )}
        </fieldset>
      )}
      <DialogFooter>
        <Button
          disabled={
            busy ||
            !pending.length ||
            !provider ||
            duplicate ||
            names.includes('')
          }
          onClick={create}
        >
          {t('createRoutes', { amount: pending.length })}
        </Button>
      </DialogFooter>
    </>
  )
}
