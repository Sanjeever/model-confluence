import { useTranslation } from 'react-i18next'
import i18n from '@/i18n'
import { useMemo, useState } from 'react'
import { JsonView, collapseAllNested } from 'react-json-view-lite'
import { CopyButton } from './console'
import { Tabs, TabsList, TabsTrigger } from './ui/tabs'

const jsonStyles = {
  container: 'json-tree',
  basicChildStyle: 'json-tree__child',
  childFieldsContainer: 'json-tree__children',
  label: 'json-tree__label',
  clickableLabel: 'json-tree__label json-tree__clickable',
  nullValue: 'json-tree__null',
  undefinedValue: 'json-tree__null',
  stringValue: 'json-tree__string',
  booleanValue: 'json-tree__boolean',
  numberValue: 'json-tree__number',
  otherValue: 'json-tree__value',
  punctuation: 'json-tree__punctuation',
  collapseIcon: 'json-tree__expander json-tree__expander--expanded',
  expandIcon: 'json-tree__expander json-tree__expander--collapsed',
  collapsedContent: 'json-tree__placeholder',
  ariaLables: {
    get collapseJson() {
      return i18n.t('collapseJsonNode')
    },
    get expandJson() {
      return i18n.t('expandJsonNode')
    },
  },
  stringifyStringValues: true,
}

export default function JsonPayload({ value }: { value: string }) {
  const { t } = useTranslation()

  const [mode, setMode] = useState('tree')
  const parsed = useMemo(() => parseJSON(value), [value])
  const formatted = useMemo(() => {
    try {
      return JSON.stringify(JSON.parse(value), null, 2)
    } catch {
      return value
    }
  }, [value])
  return (
    <div className="overflow-hidden rounded-md border bg-background">
      <div className="flex items-center justify-between gap-2 border-b px-3 py-1.5">
        {parsed ? (
          <Tabs value={mode} onValueChange={setMode}>
            <TabsList className="h-7">
              <TabsTrigger value="tree" className="text-xs">
                {t('tree')}
              </TabsTrigger>
              <TabsTrigger value="formatted" className="text-xs">
                {t('formatted')}
              </TabsTrigger>
              <TabsTrigger value="raw" className="text-xs">
                {t('raw')}
              </TabsTrigger>
            </TabsList>
          </Tabs>
        ) : (
          <span className="text-xs text-muted-foreground">{t('raw')}</span>
        )}
        <CopyButton value={value} label={t('copyContent')} />
      </div>
      <div className="max-h-[60dvh] overflow-auto p-4 font-mono text-xs leading-5">
        {parsed && mode === 'tree' ? (
          <JsonView
            data={parsed}
            style={jsonStyles}
            shouldExpandNode={collapseAllNested}
            clickToExpandNode
          />
        ) : (
          <pre className="m-0 whitespace-pre-wrap break-all font-inherit">
            {(mode === 'formatted' ? formatted : value) || '—'}
          </pre>
        )}
      </div>
    </div>
  )
}
function parseJSON(value: string): object | null {
  if (!value) return null
  try {
    const parsed: unknown = JSON.parse(value)
    return typeof parsed === 'object' && parsed !== null ? parsed : null
  } catch {
    return null
  }
}
