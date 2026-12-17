import i18n from '@/i18n'
import { useTranslation } from 'react-i18next'
import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '../api'
import { Button } from './ui/button'
import { NativeSelect } from './ui/native-select'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from './ui/dialog'
import {
  ConfirmButton,
  DateRangePicker,
  ErrorNotice,
  MetaGrid,
  displayDate,
  rangeBounds,
  todayRange,
  type DateRangeValue,
} from './console'

type Cleanup = {
  mode: string
  count: number
  from: string
  to: string
  finished_at: string
  error?: string
}
type Stats = {
  database_bytes: number
  wal_bytes: number
  reusable_bytes: number
  request_count: number
  retention_days: number
  last_cleanup: Cleanup | null
}
const bytes = (value: number) =>
  `${(value / 1024 / 1024).toLocaleString(i18n.language, { maximumFractionDigits: 2 })} MiB`

export default function StorageManagement() {
  const { t } = useTranslation()

  const [open, setOpen] = useState(false)
  return (
    <>
      <Button variant="outline" onClick={() => setOpen(true)}>
        {t('storage')}
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="max-h-[85dvh] overflow-y-auto sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>{t('storage')}</DialogTitle>
            <DialogDescription className="sr-only">
              {t('inspectStorageAndRetentionSettingsAnd')}
            </DialogDescription>
          </DialogHeader>
          {open && <StorageContent />}
        </DialogContent>
      </Dialog>
    </>
  )
}

function StorageContent() {
  const { t } = useTranslation()

  const client = useQueryClient()
  const [range, setRange] = useState<DateRangeValue>(todayRange)
  const [mode, setMode] = useState('prune')
  const [from, to] = rangeBounds(range)
  const query = new URLSearchParams({
    created_from: from,
    created_to: to,
    mode,
  })
  const stats = useQuery({
    queryKey: ['storage'],
    queryFn: () => api<Stats>('/api/admin/storage'),
  })
  const preview = useQuery({
    queryKey: ['storage-preview', from, to, mode],
    queryFn: () =>
      api<{ count: number }>(`/api/admin/storage/cleanup?${query}`),
    enabled: false,
  })
  const cleanup = useMutation({
    mutationFn: () =>
      api<Cleanup>(`/api/admin/storage/cleanup?${query}`, { method: 'POST' }),
    onSuccess: () => {
      client.invalidateQueries({ queryKey: ['storage'] })
      client.invalidateQueries({ queryKey: ['requests'] })
      client.invalidateQueries({ queryKey: ['request-detail'] })
      client.invalidateQueries({ queryKey: ['performance'] })
      client.invalidateQueries({ queryKey: ['usage'] })
      client.invalidateQueries({ queryKey: ['health'] })
      client.removeQueries({ queryKey: ['storage-preview'] })
    },
  })
  return (
    <div className="space-y-5">
      <ErrorNotice error={stats.error ?? preview.error ?? cleanup.error} />
      {stats.data && (
        <>
          <MetaGrid
            items={[
              {
                label: t('databaseFile'),
                value: bytes(stats.data.database_bytes),
              },
              { label: t('walFile'), value: bytes(stats.data.wal_bytes) },
              {
                label: t('reusableSpace'),
                value: bytes(stats.data.reusable_bytes),
              },
              {
                label: t('requests'),
                value: stats.data.request_count.toLocaleString(i18n.language),
              },
              {
                label: t('payloadRetention'),
                value: stats.data.retention_days
                  ? t('retentionDays', { days: stats.data.retention_days })
                  : t('keepForever'),
              },
            ]}
          />
          <p className="text-xs text-muted-foreground">
            {t('sqliteReusesFreedSpaceFilesUsually')}
          </p>
        </>
      )}
      <fieldset
        className="space-y-3 border-t pt-4"
        disabled={cleanup.isPending}
      >
        <div className="flex flex-wrap gap-3">
          <DateRangePicker
            value={range}
            onChange={(value) => {
              setRange(value)
              cleanup.reset()
            }}
          />
          <NativeSelect
            aria-label={t('cleanupAction')}
            value={mode}
            onChange={(e) => {
              setMode(e.target.value)
              cleanup.reset()
            }}
          >
            <option value="prune">{t('clearPayloadsAndKeepStatistics')}</option>
            <option value="delete">{t('deleteRecordsAndAttempts')}</option>
          </NativeSelect>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <Button
            variant="outline"
            disabled={preview.isFetching || cleanup.isPending}
            onClick={() => preview.refetch()}
          >
            {t('previewRange')}
          </Button>
          {preview.data && (
            <span className="text-xs text-muted-foreground">
              {t('matches', {
                amount: preview.data.count.toLocaleString(i18n.language),
              })}
            </span>
          )}
          {preview.data && preview.data.count > 0 && (
            <ConfirmButton
              title={
                mode === 'delete'
                  ? t('permanentlyDeleteRecordsInThisRange')
                  : t('clearPayloadsInThisRange')
              }
              description={t('confirmCleanupRange', {
                from: range[0],
                to: range[1],
              })}
              pending={cleanup.isPending}
              onConfirm={() => cleanup.mutate()}
            >
              <Button variant="destructive" disabled={cleanup.isPending}>
                {t('runCleanup')}
              </Button>
            </ConfirmButton>
          )}
        </div>
      </fieldset>
      {stats.data?.last_cleanup && (
        <div className="space-y-1 border-t pt-3 text-xs text-muted-foreground">
          <p>
            {t('lastCleanup')}{' '}
            {displayDate(stats.data.last_cleanup.finished_at)}
          </p>
          <p>
            {stats.data.last_cleanup.mode === 'delete'
              ? t('deleteRecords')
              : stats.data.last_cleanup.mode === 'retention'
                ? t('retentionCleanup')
                : t('clearPayloads')}{' '}
            ·{' '}
            {t('records', {
              amount: stats.data.last_cleanup.count.toLocaleString(
                i18n.language,
              ),
            })}
          </p>
          {stats.data.last_cleanup.error && (
            <p role="alert" className="text-destructive">
              {stats.data.last_cleanup.error}
            </p>
          )}
        </div>
      )}
    </div>
  )
}
