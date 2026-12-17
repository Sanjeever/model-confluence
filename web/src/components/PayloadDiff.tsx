import { useTranslation } from 'react-i18next'
import i18n from '@/i18n'
import { useMemo } from 'react'

type Difference = { path: string; before: string; after: string }
const show = (value: unknown) =>
  value === undefined ? i18n.t('fieldAbsent') : JSON.stringify(value)

export default function PayloadDiff({
  before,
  after,
}: {
  before: string
  after: string
}) {
  const { t } = useTranslation()

  const result = useMemo(() => {
    try {
      const differences: Difference[] = []
      function visit(a: unknown, b: unknown, path: string) {
        if (Object.is(a, b)) return
        if (
          a !== null &&
          b !== null &&
          typeof a === 'object' &&
          typeof b === 'object' &&
          Array.isArray(a) === Array.isArray(b)
        ) {
          const left = a as Record<string, unknown>,
            right = b as Record<string, unknown>
          for (const key of new Set([
            ...Object.keys(left),
            ...Object.keys(right),
          ]))
            visit(
              left[key],
              right[key],
              Array.isArray(a)
                ? `${path}[${key}]`
                : `${path}[${JSON.stringify(key)}]`,
            )
        } else differences.push({ path, before: show(a), after: show(b) })
      }
      visit(JSON.parse(before), JSON.parse(after), '$')
      return { differences }
    } catch {
      return { error: t('cannotCompareFieldsAPayloadIs') }
    }
  }, [before, after, t])
  if (result.error)
    return <p className="text-xs text-muted-foreground">{result.error}</p>
  return (
    <div className="space-y-3">
      {result.differences?.length ? (
        result.differences.map((d) => (
          <div
            key={d.path}
            className="overflow-hidden rounded-md border text-xs"
          >
            <code className="block break-all border-b bg-muted/30 px-3 py-2">
              {d.path}
            </code>
            <div className="grid divide-y sm:grid-cols-2 sm:divide-x sm:divide-y-0">
              <div className="min-w-0 p-3">
                <span className="text-muted-foreground">
                  {t('clientRequest')}
                </span>
                <pre className="mt-2 max-h-48 overflow-auto whitespace-pre-wrap break-all font-mono">
                  {d.before}
                </pre>
              </div>
              <div className="min-w-0 p-3">
                <span className="text-muted-foreground">
                  {t('upstreamRequest')}
                </span>
                <pre className="mt-2 max-h-48 overflow-auto whitespace-pre-wrap break-all font-mono">
                  {d.after}
                </pre>
              </div>
            </div>
          </div>
        ))
      ) : (
        <p className="text-xs text-muted-foreground">{t('jsonFieldsMatch')}</p>
      )}
    </div>
  )
}
