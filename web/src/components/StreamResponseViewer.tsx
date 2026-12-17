import { useTranslation } from 'react-i18next'
import { useEffect, useState } from 'react'
import { ChevronDown, Wrench } from 'lucide-react'
import type { StreamSummary, StreamSummaryBlock } from '../api'
import JsonPayload from './JsonPayload'
import { CopyButton, EmptyState } from './console'
import { Tabs, TabsContent, TabsList, TabsTrigger } from './ui/tabs'
import { Status } from './Status'

export default function StreamResponseViewer({
  body,
  summary,
}: {
  body: string
  summary?: StreamSummary
}) {
  const { t } = useTranslation()

  const [mode, setMode] = useState(() =>
    !summary || summary.parse_status === 'unavailable' ? 'raw' : 'aggregate',
  )
  useEffect(() => {
    setMode(
      !summary || summary.parse_status === 'unavailable' ? 'raw' : 'aggregate',
    )
  }, [body, summary?.parse_status])
  const partial = summary?.parse_status === 'partial'
  return (
    <div className="overflow-hidden rounded-md border bg-background">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b px-3 py-2">
        <div className="flex items-center gap-3 text-xs">
          <span className="text-muted-foreground">SSE</span>
          <Status
            value={
              !summary || summary.parse_status === 'unavailable'
                ? 'disabled'
                : partial
                  ? 'rate_limited'
                  : 'completed'
            }
            label={
              !summary || summary.parse_status === 'unavailable'
                ? t('aggregationFailed')
                : partial
                  ? summary.completed
                    ? t('partialResult')
                    : t('incomplete')
                  : t('completed')
            }
          />
          {summary?.stop_reason && (
            <span className="text-muted-foreground">{summary.stop_reason}</span>
          )}
        </div>
        <CopyButton value={body} label={t('copyRawStream')} />
      </div>
      {!!summary?.warnings.length && (
        <div
          role="status"
          className="border-b bg-warning/5 px-3 py-2 text-xs text-warning"
        >
          {summary.warnings.join('；')}
        </div>
      )}
      <Tabs value={mode} onValueChange={setMode}>
        <TabsList className="m-3 h-7">
          <TabsTrigger value="aggregate" className="text-xs">
            {t('aggregatedContent')}
          </TabsTrigger>
          <TabsTrigger value="raw" className="text-xs">
            {t('raw')}
          </TabsTrigger>
        </TabsList>
        <TabsContent value="aggregate" className="m-0 px-4 pb-4">
          {!summary || summary.parse_status === 'unavailable' ? (
            <EmptyState>{t('cannotAggregateThisStreamSeeThe')}</EmptyState>
          ) : !summary.blocks.length ? (
            <EmptyState>{t('noAggregatedContent')}</EmptyState>
          ) : (
            <div className="space-y-4">
              {summary.blocks.map((block, index) => (
                <SummaryBlock
                  key={`${block.type}-${block.index}-${index}`}
                  block={block}
                />
              ))}
            </div>
          )}
        </TabsContent>
        <TabsContent value="raw" className="m-0 px-4 pb-4">
          <pre className="payload-pre break-all">{body || '—'}</pre>
        </TabsContent>
      </Tabs>
    </div>
  )
}
function SummaryBlock({ block }: { block: StreamSummaryBlock }) {
  const { t } = useTranslation()

  if (block.type === 'tool_call')
    return (
      <section className="rounded-md border">
        <header className="flex flex-wrap items-center gap-2 border-b px-3 py-2 text-xs">
          <Wrench className="size-3.5 text-muted-foreground" />
          <code className="font-medium">{block.name || t('unnamedTool')}</code>
          <span className="ml-auto">
            <Status
              value={block.complete ? 'completed' : 'rate_limited'}
              label={block.complete ? t('completed') : t('incomplete')}
            />
          </span>
        </header>
        <div className="space-y-2 p-3">
          {block.call_id && (
            <code className="block break-all text-xs text-muted-foreground">
              {block.call_id}
            </code>
          )}
          {block.arguments ? (
            block.arguments_valid ? (
              <JsonPayload value={block.arguments} />
            ) : (
              <pre className="payload-pre">{block.arguments}</pre>
            )
          ) : (
            <span className="text-xs text-muted-foreground">
              {t('noArgumentsReturned')}
            </span>
          )}
          {!block.arguments_valid && block.arguments && (
            <p className="text-xs text-warning">
              {t('argumentsAreIncompleteJsonRawDeltas')}
            </p>
          )}
        </div>
      </section>
    )
  if (block.type === 'reasoning')
    return (
      <details className="group rounded-md border">
        <summary className="flex cursor-pointer list-none items-center justify-between px-3 py-2 text-xs text-muted-foreground">
          {t('reasoningThinking')}
          <ChevronDown className="size-3.5 transition-transform group-open:rotate-180" />
        </summary>
        <pre className="payload-pre border-t p-3 font-sans text-sm leading-6">
          {block.content || '—'}
        </pre>
      </details>
    )
  return (
    <section>
      <pre className="payload-pre font-sans text-sm leading-6">
        {block.content || '—'}
      </pre>
    </section>
  )
}
