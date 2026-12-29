import { useTranslation } from 'react-i18next'
import i18n from '@/i18n'
import { useEffect, useState } from 'react'
import {
  ChevronDown,
  ArrowDownLeft,
  ArrowUpRight,
  Eye,
  EyeOff,
} from 'lucide-react'
import type { RequestDetail, AttemptDetail, StreamSummary } from '../api'
import { formatCount, formatDuration, formatTPS, requestTPS } from '../format'
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from './ui/sheet'
import { Button } from './ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from './ui/tabs'
import {
  CopyButton,
  EmptyState,
  ErrorNotice,
  Loading,
  MetaGrid,
  displayDate,
} from './console'
import { ProtocolFlow, Status, protocolName, statusName } from './Status'
import JsonPayload from './JsonPayload'
import StreamResponseViewer from './StreamResponseViewer'
import { RouteDecisions } from './RouteDiagnostics'
import PayloadDiff from './PayloadDiff'
import RequestReplay from './RequestReplay'
import { Link } from 'react-router-dom'
import { cn } from '@/lib/utils'
import { diagnosticSummary } from '../diagnosticSummary'

export { protocolName, statusName }
export default function RequestDrawer({
  detail,
  loading,
  open,
  onClose,
  error,
  onRetry,
}: {
  detail?: RequestDetail
  loading: boolean
  open: boolean
  onClose: () => void
  error?: Error | null
  onRetry?: () => void
}) {
  const { t } = useTranslation()

  const [reveal, setReveal] = useState(false)
  const [selected, setSelected] = useState('inbound')
  useEffect(() => {
    setReveal(false)
    const failed =
      detail?.status === 'failed'
        ? [...detail.attempts]
            .reverse()
            .find((attempt) => attempt.status === 'failed')
        : undefined
    setSelected(failed ? `attempt:${failed.id}` : 'inbound')
  }, [detail?.id])
  const attempt = detail?.attempts.find(
    (item) => `attempt:${item.id}` === selected,
  )
  const tps = detail ? requestTPS(detail) : null
  return (
    <Sheet
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose()
      }}
    >
      <SheetContent className="gap-0 p-0 data-[side=right]:w-full data-[side=right]:sm:max-w-[min(1200px,100vw)]">
        <SheetHeader className="shrink-0 border-b px-5 py-4 pr-14">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <SheetTitle>{t('requestDetails')}</SheetTitle>
            {detail && (
              <div className="flex min-w-0 items-center gap-1">
                <code className="truncate text-xs text-muted-foreground">
                  {detail.id}
                </code>
                <CopyButton value={detail.id} label={t('copyRequestId')} />
              </div>
            )}
            {detail?.session_ref && (
              <Link
                className="text-link text-xs"
                to={`/requests?view=sessions&session_ref=${detail.session_ref}`}
              >
                {t('viewSession')}
              </Link>
            )}
            {detail && (
              <CopyButton
                key={detail.id}
                className="ml-auto"
                showLabel
                label={t('copyDiagnosticSummary')}
                value={diagnosticSummary(detail)}
              />
            )}
          </div>
          <SheetDescription className="sr-only">
            {t('summaryUpstreamAttemptsAndProtocolPayloads')}
          </SheetDescription>
        </SheetHeader>
        {error ? (
          <div className="p-5">
            <ErrorNotice error={error} retry={onRetry} />
          </div>
        ) : loading || !detail ? (
          <Loading />
        ) : (
          <>
            <div className="shrink-0 border-b px-5 py-4">
              <div className="flex flex-wrap items-center gap-x-5 gap-y-2">
                <Status value={detail.status} />
                {detail.replay_of && (
                  <Link
                    className="text-link text-xs"
                    to={`/requests/${detail.replay_of}`}
                  >
                    {t('originalRequest')}
                  </Link>
                )}
                <code className="text-sm font-medium">
                  {detail.virtual_model || t('noModelSpecified')}
                </code>
                <ProtocolFlow
                  inbound={detail.inbound_protocol}
                  upstream={detail.upstream_protocol}
                />
                <span className="ml-auto text-xs text-muted-foreground">
                  {t('firstContent')}{' '}
                  <span className="ml-1 tabular-nums text-foreground">
                    {formatDuration(detail.first_content_ms)}
                  </span>
                </span>
                <span className="text-xs text-muted-foreground">
                  {t('totalTime')}{' '}
                  <span className="ml-1 tabular-nums text-foreground">
                    {formatDuration(detail.total_ms)}
                  </span>
                </span>
                {tps != null && (
                  <span
                    className="text-xs text-muted-foreground"
                    title={t('tpsHint')}
                  >
                    {t('tps')}{' '}
                    <span className="ml-1 tabular-nums text-foreground">
                      {formatTPS(tps)}
                    </span>
                  </span>
                )}
              </div>
              {detail.error_message && (
                <div
                  role="alert"
                  className="mt-3 break-words text-xs leading-5 text-destructive"
                >
                  {detail.error_message}
                </div>
              )}
              {!!detail.route_decisions?.length && (
                <details className="mt-3 text-xs">
                  <summary className="w-fit cursor-pointer text-muted-foreground">
                    {t('routingDecisions')}
                  </summary>
                  <div className="mt-3 space-y-2">
                    <RouteDecisions decisions={detail.route_decisions} />
                    {detail.routing_events?.map((event, index) => (
                      <p key={index} className="text-muted-foreground">
                        {t('candidate')} {event.candidate_id} {t('key')}{' '}
                        {event.key_id} ·{' '}
                        {event.action_code
                          ? t(`route_${event.action_code}`, {
                              defaultValue: event.action,
                            })
                          : event.action}
                      </p>
                    ))}
                  </div>
                </details>
              )}
              <details className="group mt-4">
                <summary className="flex w-fit cursor-pointer list-none items-center gap-1 text-xs text-muted-foreground">
                  {t('requestInformation')}
                  <ChevronDown className="size-3 transition-transform group-open:rotate-180" />
                </summary>
                <div className="pt-4">
                  <MetaGrid
                    items={[
                      {
                        label: t('requestTime'),
                        value: displayDate(detail.created_at),
                      },
                      { label: t('accessKey'), value: detail.access_key_name },
                      {
                        label: t('mode'),
                        value: detail.stream
                          ? t('streaming')
                          : t('nonStreaming'),
                      },
                      {
                        label: t('inputTokens'),
                        value: formatCount(detail.input_tokens),
                      },
                      {
                        label: t('cacheReadWrite'),
                        value: `${formatCount(detail.cache_read_tokens)} / ${formatCount(detail.cache_write_tokens)}`,
                      },
                      {
                        label: t('outputReasoningTokens'),
                        value: `${formatCount(detail.output_tokens)} / ${formatCount(detail.reasoning_tokens)}`,
                      },
                    ]}
                  />
                </div>
              </details>
            </div>
            <div className="grid min-h-0 flex-1 grid-rows-[auto_minmax(0,1fr)] md:grid-cols-[210px_minmax(0,1fr)] md:grid-rows-1">
              <nav
                aria-label={t('requestTimeline')}
                className="flex gap-1 overflow-x-auto border-b bg-muted/20 p-3 md:flex-col md:overflow-y-auto md:border-r md:border-b-0"
              >
                <Node
                  label={t('inboundRequest')}
                  selected={selected === 'inbound'}
                  onClick={() => setSelected('inbound')}
                  icon="in"
                />
                <div className="hidden px-3 pt-4 pb-2 text-[11px] text-muted-foreground md:block">
                  {t('upstreamAttempts')} {detail.attempts.length}
                </div>
                {detail.attempts.map((item) => (
                  <Node
                    key={item.id}
                    label={item.provider_name}
                    sublabel={item.upstream_model}
                    selected={selected === `attempt:${item.id}`}
                    onClick={() => setSelected(`attempt:${item.id}`)}
                    status={item.status}
                    position={item.position + 1}
                  />
                ))}
                {!detail.attempts.length && (
                  <span className="hidden px-3 py-2 text-xs text-muted-foreground md:block">
                    {t('noUpstreamCallsYet')}
                  </span>
                )}
                <div className="hidden h-3 md:block" />
                <Node
                  label={t('clientResponse')}
                  selected={selected === 'response'}
                  onClick={() => setSelected('response')}
                  icon="out"
                />
                <Node
                  label={t('conversionDiff')}
                  selected={selected === 'diff'}
                  onClick={() => setSelected('diff')}
                />
                {!detail.payload_pruned && detail.status !== 'in_progress' && (
                  <Node
                    label={t('replay')}
                    selected={selected === 'replay'}
                    onClick={() => setSelected('replay')}
                  />
                )}
              </nav>
              <div className="min-w-0 overflow-y-auto p-4 sm:p-5">
                <div className="mb-4 flex items-center justify-between gap-3">
                  <h2 className="text-sm font-semibold">
                    {selected === 'diff'
                      ? t('requestConversionDiff')
                      : selected === 'replay'
                        ? t('replay')
                        : attempt
                          ? t('attemptNumber', {
                              position: attempt.position + 1,
                            })
                          : selected === 'response'
                            ? t('clientResponse')
                            : t('inboundRequest')}
                  </h2>
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => setReveal(!reveal)}
                  >
                    {reveal ? <EyeOff /> : <Eye />}
                    {reveal ? t('maskCredentials') : t('showCredentials')}
                  </Button>
                </div>
                {selected === 'diff' ? (
                  <div className="space-y-5">
                    {detail.attempts.map((a) => (
                      <section key={a.id}>
                        <h3 className="mb-3 text-xs font-medium">
                          {t('attempt')} {a.position + 1} · {a.provider_name} /{' '}
                          {a.upstream_model}
                        </h3>
                        <PayloadDiff
                          before={detail.request_body}
                          after={a.request_body}
                        />
                      </section>
                    ))}
                  </div>
                ) : selected === 'replay' ? (
                  <RequestReplay key={detail.id} detail={detail} />
                ) : attempt ? (
                  <AttemptPayload
                    key={attempt.id}
                    attempt={attempt}
                    reveal={reveal}
                  />
                ) : (
                  <PayloadPair
                    headers={
                      selected === 'response'
                        ? detail.response_headers
                        : detail.request_headers
                    }
                    body={
                      selected === 'response'
                        ? detail.response_body
                        : detail.request_body
                    }
                    reveal={reveal}
                    headerLabel={
                      selected === 'response'
                        ? t('responseHeaders')
                        : t('requestHeaders')
                    }
                    stream={selected === 'response' && detail.stream}
                    summary={detail.response_summary}
                    pruned={detail.payload_pruned}
                    pending={
                      detail.status === 'in_progress' && selected === 'response'
                    }
                  />
                )}
              </div>
            </div>
          </>
        )}
      </SheetContent>
    </Sheet>
  )
}
function Node({
  label,
  sublabel,
  selected,
  onClick,
  status,
  position,
  icon,
}: {
  label: string
  sublabel?: string
  selected: boolean
  onClick: () => void
  status?: string
  position?: number
  icon?: string
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-current={selected ? 'step' : undefined}
      className={cn(
        'flex shrink-0 items-start gap-2 rounded-md px-3 py-2.5 text-left transition-colors hover:bg-accent md:w-full',
        selected ? 'bg-accent' : '',
      )}
    >
      <span className="mt-0.5 w-4 shrink-0 text-xs text-muted-foreground">
        {position ??
          (icon === 'in' ? (
            <ArrowDownLeft className="size-4" />
          ) : (
            <ArrowUpRight className="size-4" />
          ))}
      </span>
      <span className="min-w-0">
        <span className="block truncate text-xs font-medium">{label}</span>
        {sublabel && (
          <code
            className="mt-1 hidden truncate text-[11px] text-muted-foreground md:block"
            title={sublabel}
          >
            {sublabel}
          </code>
        )}
        {status && (
          <span className="mt-1 hidden md:block">
            <Status value={status} />
          </span>
        )}
      </span>
    </button>
  )
}
function NetworkDetails({ attempt }: { attempt: AttemptDetail }) {
  const { t } = useTranslation()
  const d = attempt.diagnostics
  if (!d) return null
  const times = [
    { label: t('phase_dns'), ms: d.dns_ms },
    { label: t('phase_connect'), ms: d.connect_ms },
    { label: t('phase_tls'), ms: d.tls_ms },
    { label: t('phase_write_request'), ms: d.write_ms },
    { label: t('phase_wait_headers'), ms: d.wait_ms },
  ].filter((item) => item.ms != null)
  if (!times.length && !d.reused) return null
  return (
    <details className="text-sm">
      <summary className="cursor-pointer text-muted-foreground">
        {t('networkTiming')}
        {d.reused && ' · ' + t('connectionReused')}
      </summary>
      <div className="mt-3">
        <MetaGrid
          items={times.map((item) => ({
            label: item.label,
            value: formatDuration(item.ms),
          }))}
        />
      </div>
    </details>
  )
}
function AttemptPayload({
  attempt,
  reveal,
}: {
  attempt: AttemptDetail
  reveal: boolean
}) {
  const { t } = useTranslation()

  return (
    <div className="space-y-5">
      <MetaGrid
        items={[
          { label: t('status'), value: <Status value={attempt.status} /> },
          {
            label: t('upstreamProtocolTransport'),
            value: `${protocolName(attempt.upstream_protocol)} / ${attempt.upstream_stream ? 'SSE' : 'JSON'}`,
          },
          { label: t('httpStatus'), value: attempt.response_status ?? '—' },
          {
            label: t('upstreamModel'),
            value: <code className="text-xs">{attempt.upstream_model}</code>,
          },
          {
            label: t('upstreamCredentials'),
            value: attempt.upstream_key_name || t('unnamed'),
          },
          { label: t('totalTime'), value: formatDuration(attempt.total_ms) },
          {
            label: t('firstByte'),
            value: formatDuration(attempt.first_byte_ms),
          },
          {
            label: t('firstContent'),
            value: formatDuration(attempt.first_content_ms),
          },
          ...(attempt.diagnostics?.usage_status
            ? [
                {
                  label: t('usageStatus'),
                  value: t('usage_' + attempt.diagnostics.usage_status),
                },
              ]
            : []),
          ...(attempt.diagnostics?.terminal_event
            ? [
                {
                  label: t('terminalEvent'),
                  value: (
                    <code className="text-xs">
                      {attempt.diagnostics.terminal_event}
                    </code>
                  ),
                },
              ]
            : []),
          ...(attempt.diagnostics?.finish_reason
            ? [
                {
                  label: t('finishReason'),
                  value: (
                    <code className="text-xs">
                      {attempt.diagnostics.finish_reason}
                    </code>
                  ),
                },
              ]
            : []),
          ...(attempt.diagnostics?.failure_stage
            ? [
                {
                  label: t('failureStage'),
                  value: t('phase_' + attempt.diagnostics.failure_stage),
                },
              ]
            : []),
          {
            label: t('upstreamEndpoint'),
            value: (
              <code className="break-all text-xs">
                {attempt.upstream_endpoint}
              </code>
            ),
          },
          {
            label: t('ignoredParameters'),
            value: attempt.ignored_parameters.length
              ? attempt.ignored_parameters.join('、')
              : '—',
          },
        ]}
      />
      <NetworkDetails attempt={attempt} />
      {attempt.error_message && (
        <p
          role="alert"
          className="break-words text-xs leading-5 text-destructive"
        >
          {attempt.error_message}
        </p>
      )}
      <Tabs defaultValue="response">
        <TabsList>
          <TabsTrigger value="request">{t('sentUpstream')}</TabsTrigger>
          <TabsTrigger value="response">{t('upstreamResponse')}</TabsTrigger>
          {attempt.raw_usage_json && (
            <TabsTrigger value="usage">{t('rawUsage')}</TabsTrigger>
          )}
        </TabsList>
        <TabsContent value="request" className="pt-3">
          <PayloadPair
            headers={attempt.request_headers}
            body={attempt.request_body}
            reveal={reveal}
            pruned={attempt.payload_pruned}
          />
        </TabsContent>
        <TabsContent value="response" className="pt-3">
          <PayloadPair
            headerLabel={t('responseHeaders')}
            headers={attempt.response_headers}
            body={attempt.response_body}
            reveal={reveal}
            stream={attempt.upstream_stream}
            summary={attempt.response_summary}
            pruned={attempt.payload_pruned}
            pending={attempt.status === 'in_progress'}
          />
        </TabsContent>
        <TabsContent value="usage" className="pt-3">
          <JsonPayload value={attempt.raw_usage_json} />
        </TabsContent>
      </Tabs>
    </div>
  )
}
function PayloadPair({
  headers,
  body,
  reveal,
  headerLabel = i18n.t('requestHeaders'),
  stream,
  summary,
  pruned,
  pending,
}: {
  headers: string
  body: string
  reveal: boolean
  headerLabel?: string
  stream?: boolean
  summary?: StreamSummary
  pruned?: boolean
  pending?: boolean
}) {
  const { t } = useTranslation()

  if (pruned)
    return <EmptyState>{t('payloadPrunedByTheRetentionPolicy')}</EmptyState>
  return (
    <div className="space-y-4">
      <details className="group">
        <summary className="mb-2 flex w-fit cursor-pointer list-none items-center gap-1 text-xs text-muted-foreground">
          {headerLabel}
          <ChevronDown className="size-3 transition-transform group-open:rotate-180" />
        </summary>
        <JsonPayload value={reveal ? headers : maskHeaders(headers)} />
      </details>
      {pending && !body ? (
        <EmptyState>{t('requestInProgressPayloadsAppearWhen')}</EmptyState>
      ) : stream ? (
        <StreamResponseViewer body={body} summary={summary} />
      ) : (
        <JsonPayload value={body} />
      )}
    </div>
  )
}
function maskHeaders(value: string): string {
  if (!value) return ''
  try {
    const headers = JSON.parse(value) as Record<string, unknown>
    for (const name of Object.keys(headers)) {
      if (
        [
          'authorization',
          'x-api-key',
          'cookie',
          'set-cookie',
          'api-key',
        ].includes(name.toLowerCase())
      )
        headers[name] = ['••••••••']
    }
    return JSON.stringify(headers)
  } catch {
    return value
  }
}
