import { useTranslation } from 'react-i18next'
import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { api, type RouteDecision } from '../api'
import { Button } from './ui/button'
import { Switch } from './ui/switch'
import { Label } from './ui/label'
import { NativeSelect } from './ui/native-select'
import { ErrorNotice, displayDate } from './console'

export function RouteDecisions({ decisions }: { decisions: RouteDecision[] }) {
  const { t } = useTranslation()

  return (
    <div className="divide-y rounded-md border">
      {decisions.length ? (
        decisions.map((d, index) => (
          <div key={index} className="grid gap-1 p-3 text-xs sm:grid-cols-2">
            <span className="font-medium">
              {d.candidate_id ? `#${d.candidate_id} · ` : ''}
              {d.provider || t('model')} · {d.model || '—'}
            </span>
            <span
              className={
                !d.reason_code || d.reason_code === 'available'
                  ? 'text-muted-foreground'
                  : 'text-warning'
              }
            >
              {d.reason_code
                ? t(`route_${d.reason_code}`, {
                    defaultValue: d.reason,
                    status: d.reason_status,
                  })
                : d.reason}
              {d.mismatches?.map((mismatch) => (
                <span key={mismatch.protocol} className="block">
                  {mismatch.protocol} ·{' '}
                  {mismatch.codes
                    .map((code) => t(`route_${code}`, { defaultValue: code }))
                    .join(' / ')}
                </span>
              ))}
            </span>
            <span className="font-mono text-muted-foreground">
              {d.protocol || '—'}
              {d.key_id
                ? ` · ${d.key_name || t('keyId', { id: d.key_id })}`
                : ''}
            </span>
            <span className="text-muted-foreground">
              {d.recover_at ? displayDate(d.recover_at) : ''}
            </span>
          </div>
        ))
      ) : (
        <p className="p-3 text-xs text-muted-foreground">
          {t('noCandidatesConfigured')}
        </p>
      )}
    </div>
  )
}

export default function RouteDiagnostics({
  model,
  initialProtocol = 'chat_completions',
}: {
  model: string
  initialProtocol?: string
}) {
  const { t } = useTranslation()

  const [protocol, setProtocol] = useState(initialProtocol)
  const [flags, setFlags] = useState({
    stream: false,
    tools: false,
    parallel_tools: false,
  })
  const explain = useMutation({
    mutationFn: () =>
      api<RouteDecision[]>('/api/admin/routes/explain', {
        method: 'POST',
        body: JSON.stringify({
          virtual_model: model,
          protocol,
          ...flags,
          tools: flags.tools || flags.parallel_tools,
        }),
      }),
  })
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-3">
        <NativeSelect
          aria-label={t('inboundProtocol')}
          value={protocol}
          onChange={(e) => {
            setProtocol(e.target.value)
            explain.reset()
          }}
        >
          {['chat_completions', 'responses', 'messages'].map((p) => (
            <option key={p}>{p}</option>
          ))}
        </NativeSelect>
        {(
          [
            ['stream', t('streaming')],
            ['tools', t('tools')],
            ['parallel_tools', t('parallelTools')],
          ] as const
        ).map(([key, text]) => (
          <Label key={key} className="flex items-center gap-2">
            <Switch
              checked={flags[key]}
              onCheckedChange={(checked) => {
                setFlags({ ...flags, [key]: checked })
                explain.reset()
              }}
            />
            {text}
          </Label>
        ))}
        <Button
          size="sm"
          variant="outline"
          disabled={explain.isPending}
          onClick={() => explain.mutate()}
        >
          {t('previewRoute')}
        </Button>
      </div>
      <ErrorNotice error={explain.error} />
      {explain.data && <RouteDecisions decisions={explain.data} />}
    </div>
  )
}
