import { useTranslation } from 'react-i18next'
import { errorMessage, type ErrorPayload } from '../api'
import { protocolName } from './Status'

export type ModelCatalog = {
  models: string[]
  directories?: {
    protocols: string[]
    models: string[]
    failure?: ErrorPayload
  }[]
}

export function CatalogResults({ catalog }: { catalog: ModelCatalog }) {
  const { t } = useTranslation()
  return (
    <div role="status" className="space-y-1 text-xs text-muted-foreground">
      {catalog.directories?.map((d) => (
        <p key={d.protocols[0]} className={d.failure ? 'text-destructive' : ''}>
          {d.protocols.map((p) => protocolName(p)).join(' / ')} ·{' '}
          {d.failure
            ? errorMessage(d.failure)
            : t('catalogCount', { amount: d.models.length })}
        </p>
      )) ?? t('catalogCount', { amount: catalog.models.length })}
    </div>
  )
}
