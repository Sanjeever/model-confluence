import { Trans, useTranslation } from 'react-i18next'
import { useRef, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { ColumnDef } from '@tanstack/react-table'
import { Loader2, Trash2, Upload } from 'lucide-react'
import {
  api,
  errorMessage,
  type ErrorPayload,
  type Provider,
  type UpstreamKey,
} from '../api'
import DataTable from './DataTable'
import OAuthLoginButton from './OAuthLoginButton'
import UpstreamLimits from './UpstreamLimits'
import { Status } from './Status'
import { ConfirmButton, ErrorNotice, MetaGrid, displayDate } from './console'
import { Button } from './ui/button'
import { Switch } from './ui/switch'

type UploadError = { name: string; error: Error | ErrorPayload }

export default function OAuthAccounts({ provider }: { provider: Provider }) {
  const { t } = useTranslation()

  const antigravity = provider.kind === 'antigravity_oauth'
  const input = useRef<HTMLInputElement>(null)
  const [uploading, setUploading] = useState(false)
  const [uploadErrors, setUploadErrors] = useState<UploadError[]>([])
  const client = useQueryClient()
  async function refresh() {
    await Promise.all([
      client.invalidateQueries({ queryKey: ['providers'] }),
      client.invalidateQueries({ queryKey: ['setup'] }),
      client.invalidateQueries({ queryKey: ['health'] }),
    ])
  }
  async function upload(files: FileList | null) {
    if (!files) return
    setUploading(true)
    setUploadErrors([])
    const errors: UploadError[] = []
    for (const file of Array.from(files)) {
      const body = new FormData()
      body.append('file', file)
      try {
        if (antigravity) {
          const result = await api<{
            accounts: UpstreamKey[]
            errors: Array<{ email: string } & ErrorPayload>
          }>(`/api/admin/providers/${provider.id}/auth-files`, {
            method: 'POST',
            body,
          })
          errors.push(
            ...result.errors.map((item) => ({
              name: item.email || file.name,
              error: item,
            })),
          )
        } else
          await api<UpstreamKey>(
            `/api/admin/providers/${provider.id}/auth-files`,
            { method: 'POST', body },
          )
      } catch (error) {
        errors.push({ name: file.name, error: error as Error })
      }
    }
    setUploadErrors(errors)
    await refresh()
    setUploading(false)
    if (input.current) input.current.value = ''
  }
  const toggle = useMutation({
    mutationFn: ({ id, enabled }: { id: number; enabled: boolean }) =>
      api(`/api/admin/upstream-keys/${id}`, {
        method: 'PATCH',
        body: JSON.stringify({ enabled }),
      }),
    onSuccess: refresh,
  })
  const remove = useMutation({
    mutationFn: (id: number) =>
      api(`/api/admin/providers/${provider.id}/auth-files/${id}`, {
        method: 'DELETE',
      }),
    onSuccess: refresh,
  })
  const columns: ColumnDef<UpstreamKey>[] = [
    {
      accessorKey: 'file_name',
      header: t('source'),
      cell: ({ row }) => (
        <span
          className="block max-w-40 truncate text-xs"
          title={row.original.file_name}
        >
          {row.original.file_name}
        </span>
      ),
    },
    {
      id: 'email',
      header: t('email'),
      cell: ({ row }) => (
        <span
          className="block max-w-48 truncate text-xs"
          title={
            row.original.antigravity_identity?.email ??
            row.original.oauth_identity?.email
          }
        >
          {row.original.antigravity_identity?.email ??
            row.original.oauth_identity?.email ??
            '—'}
        </span>
      ),
    },
    {
      id: 'account',
      header: antigravity ? t('project') : t('workspace'),
      cell: ({ row }) => (
        <code
          className="block max-w-40 truncate text-xs"
          title={
            row.original.antigravity_identity?.project_id ??
            row.original.oauth_identity?.account_id
          }
        >
          {row.original.antigravity_identity?.project_id ??
            row.original.oauth_identity?.account_id ??
            '—'}
        </code>
      ),
    },
    {
      accessorKey: 'runtime_status',
      header: t('runtimeStatus'),
      cell: ({ row }) => (
        <Status
          value={row.original.runtime_status}
          label={
            row.original.runtime_status === 'auth_invalid'
              ? t('signInAgain')
              : undefined
          }
        />
      ),
    },
    {
      accessorKey: 'last_used_at',
      header: t('recentUse'),
      cell: ({ row }) => (
        <span className="text-xs tabular-nums text-muted-foreground">
          {displayDate(row.original.last_used_at)}
        </span>
      ),
    },
    {
      accessorKey: 'enabled',
      header: t('enable'),
      size: 60,
      cell: ({ row }) => (
        <Switch
          aria-label={t('enableName', { name: row.original.file_name })}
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
      size: 48,
      cell: ({ row }) => (
        <ConfirmButton
          title={t('deleteAccountCredentials')}
          pending={remove.isPending}
          onConfirm={() => remove.mutate(row.original.id)}
        >
          <Button
            size="icon-sm"
            variant="ghost"
            className="text-muted-foreground hover:text-destructive"
            aria-label={t('deleteName', { name: row.original.file_name })}
          >
            <Trash2 />
          </Button>
        </ConfirmButton>
      ),
    },
  ]
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-sm font-semibold">{t('oauthAccounts')}</h2>
        <div className="flex gap-2">
          <OAuthLoginButton provider={provider} />
          <Button
            variant="outline"
            disabled={uploading}
            onClick={() => input.current?.click()}
          >
            {uploading ? <Loader2 className="animate-spin" /> : <Upload />}
            {antigravity ? t('importAccountJson') : t('uploadAuthJson')}
          </Button>
        </div>
        <input
          ref={input}
          type="file"
          multiple
          accept=".json,application/json"
          className="hidden"
          aria-label={t('uploadOauthAccountFile')}
          onChange={(event) => upload(event.target.files)}
        />
      </div>
      {antigravity && (
        <p className="text-xs leading-5 text-muted-foreground">
          <Trans
            i18nKey="experimentalSubscription"
            components={{
              termsLink: (
                <a
                  className="text-link underline"
                  href="https://antigravity.google/terms"
                  target="_blank"
                  rel="noreferrer"
                />
              ),
              guideLink: (
                <a
                  className="text-link underline"
                  href={`https://github.com/Sanjeever/model-confluence/blob/main/docs/operations${document.documentElement.lang === 'zh-CN' ? '.zh-CN' : ''}.md#antigravity-oauth`}
                  target="_blank"
                  rel="noreferrer"
                />
              ),
            }}
          />
        </p>
      )}
      <ErrorNotice error={toggle.error ?? remove.error} />
      {uploadErrors.map((item, index) => (
        <p key={index} role="alert" className="text-xs text-destructive">
          {item.name} ·{' '}
          {item.error instanceof Error
            ? item.error.message
            : errorMessage(item.error)}
        </p>
      ))}
      <DataTable
        data={provider.keys}
        columns={columns}
        rowID={(row) => String(row.id)}
        empty={t('noAccounts')}
        minWidth={850}
        expanded={(key) => (
          <div className="space-y-4">
            <OAuthLoginButton provider={provider} keyID={key.id} />
            <MetaGrid
              items={[
                {
                  label: antigravity ? t('googleAccountId') : t('workspaceId'),
                  value: antigravity
                    ? key.antigravity_identity?.subject
                    : key.oauth_identity?.account_id,
                },
                {
                  label: antigravity ? t('projectId') : t('plan'),
                  value: antigravity
                    ? key.antigravity_identity?.project_id
                    : key.oauth_identity?.plan,
                },
                {
                  label: t('accessTokenExpires'),
                  value: displayDate(key.access_token_expires_at),
                },
                {
                  label: t('lastRefresh'),
                  value: displayDate(key.last_refresh),
                },
                {
                  label: t('recoveryTime'),
                  value: displayDate(key.recover_at),
                },
                { label: t('statusReason'), value: key.runtime_reason },
              ]}
            />
            <UpstreamLimits keyID={key.id} />
          </div>
        )}
      />
    </div>
  )
}
