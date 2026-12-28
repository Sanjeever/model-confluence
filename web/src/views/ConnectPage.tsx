import { useState } from 'react'
import { SetupSteps } from '../components/Setup'
import { useTranslation } from 'react-i18next'
import { useQuery } from '@tanstack/react-query'
import { Link, useSearchParams } from 'react-router-dom'
import {
  api,
  type LiveRoutingCatalogNode,
  type AccessKey,
  type VirtualModel,
} from '../api'
import {
  clients,
  clientExample,
  clientProtocol,
  exportKey,
  gatewayRoot,
  type Client,
  type Wire,
} from '../clientExamples'
import {
  CopyButton,
  PageHeader,
  Loading,
  ErrorNotice,
} from '../components/console'
import CompatibilityChecks from '../components/CompatibilityChecks'
import RouteDiagnostics from '../components/RouteDiagnostics'
import { protocolName } from '../components/Status'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import { Tabs, TabsList, TabsTrigger, TabsContent } from '@/components/ui/tabs'

export default function ConnectPage() {
  const { t } = useTranslation()
  const [address, setAddress] = useState(window.location.origin)
  const [keyID, setKeyID] = useState(0)
  const [params, setParams] = useSearchParams()
  const modelID = Number(params.get('model_id'))
  const [client, setClient] = useState<Client>('Codex')
  const [curl, setCurl] = useState<Wire>('chat_completions')
  const catalog = useQuery({
    queryKey: ['connection'],
    queryFn: () =>
      api<LiveRoutingCatalogNode[]>('/api/admin/live-routing/catalog'),
  })
  const keys = catalog.data?.filter((n) => n.kind === 'access_key') ?? []
  const models = catalog.data?.filter((n) => n.kind === 'virtual_model') ?? []
  const selected = keys.find((k) => k.id === keyID)
  const model = models.find((m) => m.id === modelID)
  const access = useQuery({
    queryKey: ['access-keys', 'active', selected?.id],
    queryFn: () => api<AccessKey>(`/api/admin/access-keys/${keyID}`),
    enabled: !!selected,
    gcTime: 0,
    refetchOnWindowFocus: true,
  })
  const detail = useQuery({
    queryKey: ['models', 'detail', String(modelID)],
    queryFn: () => api<VirtualModel>(`/api/admin/models/${modelID}`),
    enabled: !!model,
  })
  const root = gatewayRoot(address)
  const secret = selected && !access.error ? access.data?.secret : undefined
  const wire = client === 'cURL' ? curl : clientProtocol(client)
  const baseURL = root && (wire === 'messages' ? root : root + '/v1')
  function chooseClient(value: string) {
    const next = clients.find((c) => c === value)
    if (next) setClient(next)
  }
  if (catalog.isPending) return <Loading />
  if (catalog.error)
    return <ErrorNotice error={catalog.error} retry={() => catalog.refetch()} />
  return (
    <div className="mx-auto max-w-5xl">
      <PageHeader title={t('connectClients')}>
        <Link className="text-link text-sm" to="/requests">
          {t('requestLog')}
        </Link>
      </PageHeader>
      <SetupSteps />
      <section className="editor-section">
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-[2fr_1fr_1fr]">
          <div className="field sm:col-span-2 lg:col-span-1">
            <Label htmlFor="gateway-address">{t('gatewayAddress')}</Label>
            <Input
              id="gateway-address"
              value={address}
              onChange={(e) => setAddress(e.target.value)}
              aria-invalid={!root}
            />
            {!root && (
              <span className="field__error">{t('invalidBaseURL')}</span>
            )}
          </div>
          {[
            {
              id: 'key',
              label: 'accessKey',
              items: keys,
              value: selected?.id,
              set: setKeyID,
              path: '/access-keys',
            },
            {
              id: 'model',
              label: 'virtualModel',
              items: models,
              value: model?.id,
              set: (id: number) =>
                setParams({ model_id: String(id) }, { replace: true }),
              path: '/models',
            },
          ].map((field) => (
            <div key={field.id} className="field min-w-0">
              <Label htmlFor={field.id}>{t(field.label)}</Label>
              <div className="flex items-center gap-1">
                <NativeSelect
                  id={field.id}
                  className="min-w-0 flex-1"
                  value={field.value ?? 0}
                  onChange={(e) => field.set(Number(e.target.value))}
                >
                  <option value={0} disabled>
                    {t('chooseOption')}
                  </option>
                  {field.items.map((item) => (
                    <option key={item.id} value={item.id}>
                      {item.name}
                    </option>
                  ))}
                </NativeSelect>
                {field.id === 'key' && selected && secret && (
                  <CopyButton
                    label={t('copyKeyForName', { name: selected.name })}
                    value={secret}
                  />
                )}
              </div>
              {!field.items.length && (
                <Link className="text-link text-xs" to={field.path}>
                  {t(
                    field.id === 'key' ? 'createAccessKey' : 'addVirtualModel',
                  )}
                </Link>
              )}
            </div>
          ))}
        </div>
        <ErrorNotice error={access.error ?? detail.error} />
        {baseURL && (
          <div className="mt-3 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
            <span>Base URL · {protocolName(wire)}</span>
            <code className="break-all">{baseURL}</code>
            <CopyButton label={t('copyBaseURL')} value={baseURL} />
          </div>
        )}
      </section>
      <Tabs value={client} onValueChange={chooseClient}>
        <div className="sm:hidden">
          <NativeSelect
            className="w-full"
            aria-label={t('connectClients')}
            value={client}
            onChange={(e) => chooseClient(e.target.value)}
          >
            {clients.map((c) => (
              <option key={c}>{c}</option>
            ))}
          </NativeSelect>
        </div>
        <div className="hidden overflow-x-auto pb-2 sm:block">
          <TabsList variant="line" aria-label={t('connectClients')}>
            {clients.map((c) => (
              <TabsTrigger value={c} key={c}>
                {c}
              </TabsTrigger>
            ))}
          </TabsList>
        </div>
        <TabsContent value={client} className="space-y-4">
          {client === 'cURL' && (
            <NativeSelect
              aria-label={t('inboundProtocol')}
              value={curl}
              onChange={(e) => setCurl(e.target.value as Wire)}
            >
              {['chat_completions', 'responses', 'messages'].map((p) => (
                <option key={p} value={p}>
                  {protocolName(p)}
                </option>
              ))}
            </NativeSelect>
          )}
          {root && secret && model ? (
            <Examples
              key={keyID}
              client={client}
              root={root}
              model={model.name}
              wire={wire}
              secret={secret}
            />
          ) : (
            <p className="py-4 text-muted-foreground">
              {t('chooseConnection')}
            </p>
          )}
        </TabsContent>
      </Tabs>
      {model && detail.data && (
        <section
          className="editor-section mt-6 space-y-4"
          key={model.id + wire}
        >
          <h2 className="section-heading">{t('instanceChecks')}</h2>
          <RouteDiagnostics model={model.name} initialProtocol={wire} />
          <CompatibilityChecks model={detail.data} initialProtocol={wire} />
        </section>
      )}
    </div>
  )
}

function Examples({
  client,
  root,
  model,
  wire,
  secret,
}: {
  client: Client
  root: string
  model: string
  wire: Wire
  secret: string
}) {
  const { t } = useTranslation()
  const snippets = (key: string) => [
    ...(client === '.env'
      ? []
      : [{ title: t('environmentExport'), code: exportKey(key) }]),
    ...clientExample(client, root, model, wire, key),
  ]
  const actual = snippets(secret)
  return (
    <>
      {snippets('••••••••').map(({ title, code }, i) => (
        <div key={title} className="overflow-hidden rounded-lg border">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b px-3 py-1 text-xs">
            <span className="font-medium">{title}</span>
            <CopyButton
              showLabel
              value={actual[i].code}
              label={code === actual[i].code ? t('copy') : t('copyWithKey')}
            />
          </div>
          <pre className="overflow-x-auto bg-muted/40 p-4 font-mono text-xs leading-5">
            {code}
          </pre>
        </div>
      ))}
      <p className="text-xs text-muted-foreground">{t('snippetHelp')}</p>
    </>
  )
}
