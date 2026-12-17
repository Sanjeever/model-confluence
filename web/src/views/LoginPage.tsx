import { useTranslation } from 'react-i18next'
import { useMutation } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'
import { ArrowRight, Loader2 } from 'lucide-react'
import { api } from '../api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ErrorNotice } from '@/components/console'
import { NativeSelect } from '@/components/ui/native-select'
import { preferredLanguage, setLanguage, type Language } from '@/i18n'

export default function LoginPage({
  onAuthenticated,
}: {
  onAuthenticated: () => Promise<void>
}) {
  const { t } = useTranslation()

  const form = useForm<{ password: string }>()
  const login = useMutation({
    mutationFn: async (values: { password: string }) => {
      await api('/api/admin/login', {
        method: 'POST',
        body: JSON.stringify(values),
      })
      await onAuthenticated()
    },
  })
  return (
    <main className="flex min-h-dvh items-center justify-center px-6 py-16">
      <div className="absolute top-4 right-4">
        <NativeSelect
          aria-label={t('language')}
          value={preferredLanguage()}
          onChange={(e) => setLanguage(e.target.value as Language)}
        >
          <option value="system">{t('systemLanguage')}</option>
          <option value="en" lang="en">
            English
          </option>
          <option value="zh-CN" lang="zh-CN">
            简体中文
          </option>
        </NativeSelect>
      </div>
      <div className="w-full max-w-[340px]">
        <div className="mb-8 flex items-center gap-2.5">
          <img src="/model-confluence.svg" alt="" className="size-8" />
          <span className="text-xl font-semibold tracking-tight">
            {t('productName')}
          </span>
        </div>
        <h1 className="mb-6 text-base font-medium">
          {t('administratorSignIn')}
        </h1>
        <form
          onSubmit={form.handleSubmit((values) => login.mutate(values))}
          className="space-y-4"
        >
          <div className="field">
            <Label htmlFor="admin-password">{t('adminPassword')}</Label>
            <Input
              id="admin-password"
              type="password"
              autoComplete="current-password"
              autoFocus
              disabled={login.isPending}
              {...form.register('password', {
                required: 'enterYourAdminPassword',
              })}
              aria-invalid={!!form.formState.errors.password}
              className="h-9"
            />
            <p className="field__error">
              {form.formState.errors.password?.message &&
                t(form.formState.errors.password?.message)}
            </p>
          </div>
          <ErrorNotice error={login.error} />
          <Button
            type="submit"
            className="h-9 w-full justify-between"
            disabled={login.isPending}
          >
            {t('signIn')}
            {login.isPending ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <ArrowRight className="size-4" />
            )}
          </Button>
        </form>
      </div>
    </main>
  )
}
