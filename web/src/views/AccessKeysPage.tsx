import { useTranslation } from 'react-i18next'
import { useState } from 'react'
import {
  useMutation,
  useQuery,
  useQueryClient,
  keepPreviousData,
} from '@tanstack/react-query'
import { useForm } from 'react-hook-form'
import type { ColumnDef } from '@tanstack/react-table'
import { Pencil, Plus, Trash2, Loader2 } from 'lucide-react'
import dayjs from 'dayjs'
import { api, type AccessKey, type DeleteResult, type Page } from '../api'
import DataTable from '../components/DataTable'
import {
  ConfirmButton,
  CopyButton,
  ErrorNotice,
  FilterSelect,
  PageHeader,
  SearchField,
  displayDate,
  localDateTime,
} from '../components/console'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { useCatalogFilters } from '@/hooks/use-catalog-filters'

type KeyForm = { name: string; expires_at: string }
export default function AccessKeysPage() {
  const { t } = useTranslation()

  const filters = useCatalogFilters()
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState<AccessKey | null>(null)
  const form = useForm<KeyForm>({ defaultValues: { name: '', expires_at: '' } })
  const client = useQueryClient()
  const keys = useQuery({
    queryKey: [
      'access-keys',
      filters.page,
      filters.pageSize,
      filters.name,
      filters.enabled,
    ],
    queryFn: () => {
      const query = new URLSearchParams({
        page: String(filters.page),
        page_size: String(filters.pageSize),
      })
      if (filters.name) query.set('name', filters.name)
      if (filters.enabled) query.set('enabled', filters.enabled)
      return api<Page<AccessKey>>(`/api/admin/access-keys?${query}`)
    },
    placeholderData: keepPreviousData,
  })
  function refresh() {
    client.invalidateQueries({ queryKey: ['access-keys'] })
    client.invalidateQueries({ queryKey: ['setup'] })
    client.invalidateQueries({ queryKey: ['access-key-options'] })
  }
  const save = useMutation({
    mutationFn: (values: KeyForm) =>
      api(
        editing
          ? `/api/admin/access-keys/${editing.id}`
          : '/api/admin/access-keys',
        {
          method: editing ? 'PUT' : 'POST',
          body: JSON.stringify({
            name: values.name,
            expires_at: values.expires_at
              ? dayjs(values.expires_at).toISOString()
              : null,
            ...(editing ? { enabled: editing.enabled } : {}),
          }),
        },
      ),
    onSuccess: () => {
      if (!editing) filters.update({ name: '', enabled: '', page: '1' })
      setOpen(false)
      setEditing(null)
      form.reset()
      refresh()
    },
  })
  const toggle = useMutation({
    mutationFn: ({ id, enabled }: { id: number; enabled: boolean }) =>
      api(`/api/admin/access-keys/${id}`, {
        method: 'PATCH',
        body: JSON.stringify({ enabled }),
      }),
    onSuccess: refresh,
  })
  const remove = useMutation({
    mutationFn: (id: number) =>
      api<DeleteResult>(`/api/admin/access-keys/${id}`, { method: 'DELETE' }),
    onSuccess: refresh,
  })
  function edit(key: AccessKey | null) {
    setEditing(key)
    form.reset({
      name: key?.name ?? '',
      expires_at: localDateTime(key?.expires_at),
    })
    save.reset()
    setOpen(true)
  }
  const columns: ColumnDef<AccessKey>[] = [
    {
      accessorKey: 'name',
      header: t('name'),
      cell: ({ row }) => (
        <span className="font-medium">{row.original.name}</span>
      ),
    },
    {
      accessorKey: 'secret',
      header: t('keyLabel'),
      size: 320,
      cell: ({ row }) => (
        <div className="flex max-w-80 items-center gap-1">
          <code className="truncate text-xs" title={row.original.secret}>
            {row.original.secret || '—'}
          </code>
          <CopyButton
            value={row.original.secret ?? ''}
            label={t('copyKeyForName', { name: row.original.name })}
          />
        </div>
      ),
    },
    {
      accessorKey: 'last_used_at',
      header: t('lastUsed'),
      size: 165,
      cell: ({ row }) => (
        <span className="text-xs tabular-nums text-muted-foreground">
          {row.original.last_used_at
            ? displayDate(row.original.last_used_at)
            : t('neverUsed')}
        </span>
      ),
    },
    {
      accessorKey: 'expires_at',
      header: t('expires'),
      size: 165,
      cell: ({ row }) => (
        <span className="text-xs tabular-nums">
          {row.original.expires_at
            ? displayDate(row.original.expires_at)
            : t('neverExpires')}
        </span>
      ),
    },
    {
      accessorKey: 'enabled',
      header: t('enable'),
      size: 75,
      cell: ({ row }) => (
        <Switch
          aria-label={t('enableName', { name: row.original.name })}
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
      size: 85,
      cell: ({ row }) => (
        <div className="flex justify-end gap-1">
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t('editName', { name: row.original.name })}
            onClick={() => edit(row.original)}
          >
            <Pencil />
          </Button>
          <ConfirmButton
            title={t('deleteAccessKey')}
            description={t('keysWithRequestHistoryWillBe')}
            pending={remove.isPending}
            onConfirm={() => remove.mutate(row.original.id)}
          >
            <Button
              variant="ghost"
              size="icon-sm"
              className="text-muted-foreground hover:text-destructive"
              aria-label={t('deleteName', { name: row.original.name })}
            >
              <Trash2 />
            </Button>
          </ConfirmButton>
        </div>
      ),
    },
  ]
  return (
    <>
      <PageHeader title={t('accessKeys')}>
        <Button onClick={() => edit(null)}>
          <Plus />
          {t('createKey')}
        </Button>
      </PageHeader>
      <div className="filter-bar">
        <SearchField
          key={filters.name}
          value={filters.name}
          placeholder={t('searchByName')}
          onChange={(name) => filters.update({ name })}
        />
        <FilterSelect
          value={filters.enabled}
          placeholder={t('status')}
          options={[
            { value: 'true', label: t('enabled') },
            { value: 'false', label: t('disabled') },
          ]}
          onChange={(enabled) => filters.update({ enabled })}
        />
      </div>
      <ErrorNotice error={keys.error} retry={() => keys.refetch()} />
      <ErrorNotice error={toggle.error ?? remove.error} />
      <DataTable
        data={keys.data?.items ?? []}
        columns={columns}
        rowID={(row) => String(row.id)}
        loading={keys.isPending}
        fetching={keys.isFetching}
        total={keys.data?.total ?? 0}
        pagination={filters.pagination}
        onPaginationChange={filters.onPaginationChange}
        empty={
          filters.name || filters.enabled
            ? t('noMatchingAccessKeys')
            : t('noAccessKeys')
        }
        minWidth={1000}
      />
      <Dialog
        open={open}
        onOpenChange={(next) => {
          if (!save.isPending) setOpen(next)
        }}
      >
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>
              {editing ? t('editAccessKey') : t('createAccessKey')}
            </DialogTitle>
            <DialogDescription className="sr-only">
              {t('setAKeyNameAndOptional')}
            </DialogDescription>
          </DialogHeader>
          <form
            id="access-key-form"
            className="space-y-4"
            onSubmit={form.handleSubmit((values) => save.mutate(values))}
          >
            <div className="field">
              <Label htmlFor="key-name">{t('name')}</Label>
              <Input
                id="key-name"
                autoFocus
                {...form.register('name', { required: 'enterAName' })}
                aria-invalid={!!form.formState.errors.name}
              />
              <p className="field__error">
                {form.formState.errors.name?.message &&
                  t(form.formState.errors.name?.message)}
              </p>
            </div>
            <div className="field">
              <Label htmlFor="key-expiry">{t('expirationOptional')}</Label>
              <Input
                id="key-expiry"
                type="datetime-local"
                step="1"
                {...form.register('expires_at')}
              />
            </div>
            <ErrorNotice error={save.error} />
          </form>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => setOpen(false)}
              disabled={save.isPending}
            >
              {t('cancel')}
            </Button>
            <Button
              type="submit"
              form="access-key-form"
              disabled={save.isPending}
            >
              {save.isPending && <Loader2 className="animate-spin" />}
              {editing ? t('save') : t('createKey')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
