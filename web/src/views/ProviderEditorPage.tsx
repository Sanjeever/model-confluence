import { useTranslation } from 'react-i18next'
import { useState } from 'react'
import { suggestEndpoints } from '../providerEndpoints'
import { CatalogResults, type ModelCatalog } from '../components/CatalogResults'
import { Controller, useFieldArray, useForm } from 'react-hook-form'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom'
import { ArrowLeft, Loader2, Plus, Trash2 } from 'lucide-react'
import dayjs from 'dayjs'
import { api, type Provider } from '../api'
import { providerTemplates } from '../providerTemplates'
import OAuthAccounts from '../components/OAuthAccounts'
import {
  CopyButton,
  ErrorNotice,
  Loading,
  PageHeader,
  localDateTime,
} from '../components/console'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Switch } from '@/components/ui/switch'
import { useUnsavedChanges } from '@/hooks/use-unsaved-changes'

type KeyForm = {
  id?: number
  name: string
  secret: string
  expires_at: string
  enabled: boolean
}
type ProviderForm = {
  kind: Provider['kind']
  name: string
  auth_type: Provider['auth_type']
  auth_header: string
  chat_completions: string
  responses: string
  messages: string
  static_headers: string
  quota_codes: string
  keys: KeyForm[]
}

export default function ProviderEditorPage() {
  const { providerID } = useParams()
  const query = useQuery({
    queryKey: ['providers', 'detail', providerID],
    queryFn: () => api<Provider>(`/api/admin/providers/${providerID}`),
    enabled: !!providerID,
  })
  if (providerID && query.isPending) return <Loading />
  if (query.error)
    return <ErrorNotice error={query.error} retry={() => query.refetch()} />
  return <ProviderEditor key={providerID ?? 'new'} provider={query.data} />
}

function ProviderEditor({ provider }: { provider?: Provider }) {
  const { t } = useTranslation()

  const location = useLocation()
  const navigate = useNavigate()
  const client = useQueryClient()
  const form = useForm<ProviderForm>({
    defaultValues: {
      kind: provider?.kind ?? 'generic',
      name: provider?.name ?? '',
      auth_type: provider?.auth_type ?? 'bearer',
      auth_header: provider?.auth_header ?? '',
      chat_completions: provider?.endpoints.chat_completions ?? '',
      responses: provider?.endpoints.responses ?? '',
      messages: provider?.endpoints.messages ?? '',
      static_headers:
        provider && Object.keys(provider.static_headers).length
          ? JSON.stringify(provider.static_headers, null, 2)
          : '',
      quota_codes: provider?.quota_codes.join('\n') ?? '',
      keys: provider?.keys.map((key) => ({
        id: key.id,
        name: key.name,
        secret: key.secret ?? '',
        expires_at: localDateTime(key.expires_at),
        enabled: key.enabled,
      })) ?? [{ name: '', secret: '', expires_at: '', enabled: true }],
    },
  })
  const keys = useFieldArray({
    control: form.control,
    name: 'keys',
    keyName: 'formKey',
  })
  const kind = form.watch('kind')
  const authType = form.watch('auth_type')
  const oauth = kind !== 'generic'
  const guard = useUnsavedChanges(form.formState.isDirty)
  const returnTo = `/providers${location.search}`
  const [base, setBase] = useState('')
  const [invalid, setInvalid] = useState(false)
  function providerBody(values: ProviderForm) {
    return values.kind !== 'generic'
      ? { name: values.name, kind: values.kind }
      : {
          kind: values.kind,
          name: values.name,
          auth_type: values.auth_type,
          auth_header: values.auth_header,
          endpoints: Object.fromEntries(
            (
              [
                ['chat_completions', values.chat_completions],
                ['responses', values.responses],
                ['messages', values.messages],
              ] as const
            ).filter((entry) => !!entry[1]),
          ),
          static_headers: values.static_headers.trim()
            ? JSON.parse(values.static_headers)
            : {},
          quota_codes: values.quota_codes
            .split('\n')
            .map((value) => value.trim())
            .filter(Boolean),
          keys: values.keys.map((key) => ({
            id: key.id ?? 0,
            name: key.name,
            secret:
              key.id &&
              provider?.keys.find((item) => item.id === key.id)?.secret ===
                key.secret
                ? ''
                : key.secret,
            enabled: key.enabled,
            expires_at: key.expires_at
              ? dayjs(key.expires_at).toISOString()
              : null,
          })),
        }
  }
  const probe = useMutation({
    mutationFn: (values: ProviderForm) =>
      api<ModelCatalog>('/api/admin/providers/probe', {
        method: 'POST',
        body: JSON.stringify(providerBody(values)),
      }),
  })
  function fillEndpoints() {
    const suggestion = suggestEndpoints(base)
    setInvalid(!suggestion)
    if (!suggestion) return
    probe.reset()
    if (!form.getValues('name'))
      form.setValue('name', suggestion.host, {
        shouldDirty: true,
        shouldValidate: true,
      })
    for (const name of ['chat_completions', 'responses', 'messages'] as const) {
      form.setValue(name, suggestion[name], { shouldDirty: true })
    }
  }
  const save = useMutation({
    mutationFn: (values: ProviderForm) => {
      return api<Provider | undefined>(
        provider
          ? `/api/admin/providers/${provider.id}`
          : '/api/admin/providers',
        {
          method: provider ? 'PUT' : 'POST',
          body: JSON.stringify(providerBody(values)),
        },
      )
    },
    onSuccess: (result) => {
      guard.allowNavigation()
      client.invalidateQueries({ queryKey: ['providers'] })
      client.invalidateQueries({ queryKey: ['provider-options'] })
      client.removeQueries({ queryKey: ['provider-models'] })
      client.invalidateQueries({ queryKey: ['health'] })
      if (!provider && oauth && result) {
        client.setQueryData(['providers', 'detail', String(result.id)], result)
        navigate(`/providers/${result.id}/edit${location.search}`, {
          replace: true,
        })
      } else navigate(returnTo)
    },
  })
  function template(index: string) {
    if (!index) return
    const values = providerTemplates[Number(index) - 1]
    form.setValue('name', values.name, { shouldDirty: true })
    form.setValue('chat_completions', values.chat_completions, {
      shouldDirty: true,
    })
    form.setValue('responses', values.responses, { shouldDirty: true })
    form.setValue('messages', values.messages, { shouldDirty: true })
  }
  return (
    <div className="mx-auto max-w-5xl">
      {guard.dialog}
      <div className="sticky -top-6 z-20 -mx-1 bg-background px-1 pt-1 pb-2">
        <PageHeader
          title={provider ? provider.name : t('addProvider')}
          back={
            <Button variant="ghost" size="icon-sm" asChild>
              <Link to={returnTo} aria-label={t('backToProviders')}>
                <ArrowLeft />
              </Link>
            </Button>
          }
        >
          <Button variant="outline" asChild>
            <Link to={returnTo}>{t('cancel')}</Link>
          </Button>
          <Button
            type="submit"
            form="provider-editor"
            disabled={save.isPending || probe.isPending}
          >
            {save.isPending && <Loader2 className="animate-spin" />}
            {!provider && oauth ? t('createAndAddAccount') : t('save')}
          </Button>
        </PageHeader>
      </div>
      <ErrorNotice error={save.error} />
      <form
        id="provider-editor"
        onChange={() => probe.reset()}
        onSubmit={form.handleSubmit((values) => save.mutate(values))}
        noValidate
      >
        <fieldset disabled={save.isPending || probe.isPending}>
          {!provider && !oauth && (
            <section className="editor-section">
              <h2 className="section-heading">{t('quickProvider')}</h2>
              <div className="flex max-w-3xl flex-wrap gap-2">
                <Input
                  value={base}
                  className="min-w-48 flex-1 font-mono text-xs"
                  placeholder="https://api.example.com/v1"
                  aria-label="Base URL"
                  aria-invalid={invalid}
                  onChange={(e) => {
                    setBase(e.target.value)
                    setInvalid(false)
                  }}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') {
                      e.preventDefault()
                      fillEndpoints()
                    }
                  }}
                />
                <Button variant="outline" onClick={fillEndpoints}>
                  {t('fillEndpoints')}
                </Button>
              </div>
              {invalid && <p className="field__error">{t('invalidBaseURL')}</p>}
              <p className="mt-2 text-xs text-muted-foreground">
                {t('quickProviderHelp')}
              </p>
            </section>
          )}
          <section className="editor-section">
            <h2 className="section-heading">{t('basicSettings')}</h2>
            <div className="grid gap-5 sm:max-w-2xl sm:grid-cols-2">
              <div className="field">
                <Label htmlFor="provider-kind">{t('providerType')}</Label>
                <NativeSelect
                  id="provider-kind"
                  className="w-full"
                  disabled={!!provider}
                  {...form.register('kind')}
                >
                  <NativeSelectOption value="generic">
                    API Key
                  </NativeSelectOption>
                  <NativeSelectOption value="codex_oauth">
                    Codex OAuth
                  </NativeSelectOption>
                  <NativeSelectOption value="antigravity_oauth">
                    {t('antigravityOauthExperimental')}
                  </NativeSelectOption>
                </NativeSelect>
              </div>
              <div className="field">
                <Label htmlFor="provider-name">{t('providerName')}</Label>
                <Input
                  id="provider-name"
                  {...form.register('name', {
                    required: 'enterAProviderName',
                  })}
                  aria-invalid={!!form.formState.errors.name}
                />
                <p className="field__error">
                  {form.formState.errors.name?.message &&
                    t(form.formState.errors.name?.message)}
                </p>
              </div>
              {!oauth && (
                <>
                  <div className="field">
                    <Label htmlFor="provider-auth">
                      {t('upstreamAuthentication')}
                    </Label>
                    <NativeSelect
                      id="provider-auth"
                      className="w-full"
                      {...form.register('auth_type')}
                    >
                      <NativeSelectOption value="bearer">
                        Authorization: Bearer
                      </NativeSelectOption>
                      <NativeSelectOption value="x-api-key">
                        x-api-key
                      </NativeSelectOption>
                      <NativeSelectOption value="custom">
                        {t('customHeader')}
                      </NativeSelectOption>
                    </NativeSelect>
                  </div>
                  {authType === 'custom' && (
                    <div className="field">
                      <Label htmlFor="provider-auth-header">
                        {t('customAuthHeader')}
                      </Label>
                      <Input
                        id="provider-auth-header"
                        {...form.register('auth_header', {
                          required: 'enterTheAuthHeaderName',
                        })}
                        aria-invalid={!!form.formState.errors.auth_header}
                      />
                      <p className="field__error">
                        {form.formState.errors.auth_header?.message &&
                          t(form.formState.errors.auth_header?.message)}
                      </p>
                    </div>
                  )}
                </>
              )}
            </div>
          </section>
          {!oauth && (
            <>
              <section className="editor-section">
                <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
                  <h2 className="text-sm font-semibold">
                    {t('protocolEndpoints')}
                  </h2>
                  <NativeSelect
                    aria-label={t('applyProviderTemplate')}
                    value=""
                    onChange={(event) => template(event.target.value)}
                  >
                    <NativeSelectOption value="">
                      {t('applyTemplate')}
                    </NativeSelectOption>
                    {providerTemplates.map((item, index) => (
                      <NativeSelectOption
                        key={item.name}
                        value={String(index + 1)}
                      >
                        {item.name}
                      </NativeSelectOption>
                    ))}
                  </NativeSelect>
                </div>
                <div className="max-w-3xl space-y-4">
                  {(
                    [
                      { name: 'chat_completions', label: 'Chat Completions' },
                      { name: 'responses', label: 'Responses' },
                      { name: 'messages', label: 'Messages' },
                    ] as const
                  ).map((item) => (
                    <div key={item.name} className="field">
                      <Label htmlFor={`endpoint-${item.name}`}>
                        {item.label}
                      </Label>
                      <Input
                        id={`endpoint-${item.name}`}
                        placeholder={t('fullUrl')}
                        className="font-mono text-xs"
                        {...form.register(item.name)}
                      />
                    </div>
                  ))}
                </div>
              </section>
              <section className="editor-section">
                <div className="mb-4 flex items-center justify-between">
                  <h2 className="text-sm font-semibold">
                    {t('upstreamKeyPool')}
                  </h2>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() =>
                      keys.append({
                        name: '',
                        secret: '',
                        enabled: true,
                        expires_at: '',
                      })
                    }
                  >
                    <Plus />
                    {t('addKey')}
                  </Button>
                </div>
                <div className="space-y-4">
                  {keys.fields.map((field, index) => (
                    <div
                      key={field.formKey}
                      className="grid items-start gap-3 rounded-md border bg-surface p-4 sm:grid-cols-[minmax(100px,1fr)_minmax(140px,2fr)_minmax(150px,1.4fr)_auto_auto]"
                    >
                      <div className="field">
                        <Label
                          htmlFor={`upstream-name-${index}`}
                          className="text-xs"
                        >
                          {t('note')}
                        </Label>
                        <Input
                          id={`upstream-name-${index}`}
                          {...form.register(`keys.${index}.name`)}
                        />
                      </div>
                      <div className="field">
                        <Label
                          htmlFor={`upstream-secret-${index}`}
                          className="text-xs"
                        >
                          {t('keyLabel')}
                        </Label>
                        <div className="flex items-center gap-1">
                          <Input
                            id={`upstream-secret-${index}`}
                            autoComplete="off"
                            className="font-mono text-xs"
                            {...form.register(`keys.${index}.secret`, {
                              validate: (value) =>
                                !!field.id || !!value || 'enterAKey',
                            })}
                            aria-invalid={
                              !!form.formState.errors.keys?.[index]?.secret
                            }
                          />
                          <CopyButton
                            value={form.watch(`keys.${index}.secret`)}
                            label={t('copyUpstreamKey')}
                          />
                        </div>
                        <p className="field__error">
                          {form.formState.errors.keys?.[index]?.secret
                            ?.message &&
                            t(
                              form.formState.errors.keys?.[index]?.secret
                                ?.message,
                            )}
                        </p>
                      </div>
                      <div className="field">
                        <Label
                          htmlFor={`upstream-expiry-${index}`}
                          className="text-xs"
                        >
                          {t('expirationOptional')}
                        </Label>
                        <Input
                          id={`upstream-expiry-${index}`}
                          type="datetime-local"
                          step="1"
                          {...form.register(`keys.${index}.expires_at`)}
                        />
                      </div>
                      <div className="field">
                        <Label
                          htmlFor={`upstream-enabled-${index}`}
                          className="text-xs"
                        >
                          {t('enable')}
                        </Label>
                        <div className="flex h-8 items-center">
                          <Controller
                            control={form.control}
                            name={`keys.${index}.enabled`}
                            render={({ field: control }) => (
                              <Switch
                                id={`upstream-enabled-${index}`}
                                checked={control.value}
                                onCheckedChange={control.onChange}
                              />
                            )}
                          />
                        </div>
                      </div>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        className="mt-6 text-muted-foreground hover:text-destructive"
                        disabled={keys.fields.length === 1}
                        onClick={() => keys.remove(index)}
                        aria-label={t('removeKeyPosition', {
                          position: index + 1,
                        })}
                      >
                        <Trash2 />
                      </Button>
                    </div>
                  ))}
                </div>
                {!provider && (
                  <div className="mt-4 space-y-2">
                    <Button
                      variant="outline"
                      onClick={form.handleSubmit((v) => probe.mutate(v))}
                    >
                      {probe.isPending && <Loader2 className="animate-spin" />}
                      {t('probeCatalog')}
                    </Button>
                    <ErrorNotice error={probe.error} />
                    {probe.data && <CatalogResults catalog={probe.data} />}
                  </div>
                )}
              </section>
              <section className="editor-section">
                <details open={!!form.formState.errors.static_headers}>
                  <summary className="w-fit cursor-pointer text-sm font-semibold">
                    {t('advancedSettings')}
                  </summary>
                  <div className="mt-5 grid gap-5 sm:grid-cols-2">
                    <div className="field">
                      <Label htmlFor="provider-quota-codes">
                        {t('quotaErrorCodesOnePerLine')}
                      </Label>
                      <Textarea
                        id="provider-quota-codes"
                        rows={4}
                        className="font-mono text-xs"
                        {...form.register('quota_codes')}
                      />
                    </div>
                    <div className="field">
                      <Label htmlFor="provider-static-headers">
                        {t('staticHeadersJsonObject')}
                      </Label>
                      <Textarea
                        id="provider-static-headers"
                        rows={4}
                        className="font-mono text-xs"
                        {...form.register('static_headers', {
                          validate: validateStaticHeaders,
                        })}
                        aria-invalid={!!form.formState.errors.static_headers}
                      />
                      <p className="field__error">
                        {form.formState.errors.static_headers?.message &&
                          t(form.formState.errors.static_headers?.message)}
                      </p>
                    </div>
                  </div>
                </details>
              </section>
            </>
          )}
        </fieldset>
      </form>
      {oauth && provider && (
        <section className="py-6">
          <OAuthAccounts provider={provider} />
        </section>
      )}
    </div>
  )
}
function validateStaticHeaders(value: string) {
  if (!value.trim()) return true
  try {
    const parsed: unknown = JSON.parse(value)
    return (
      (parsed !== null &&
        !Array.isArray(parsed) &&
        typeof parsed === 'object' &&
        Object.values(parsed).every((item) => typeof item === 'string')) ||
      'staticHeadersMustBeAJson'
    )
  } catch {
    return 'staticHeadersMustBeAValid'
  }
}
