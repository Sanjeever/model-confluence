import { useTranslation } from 'react-i18next'
import { preferredLanguage, setLanguage, type Language } from '@/i18n'
import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'
import { NavLink, Outlet, useLocation } from 'react-router-dom'
import { SetupSteps } from '../components/Setup'
import {
  Activity,
  ArrowRightLeft,
  ChevronDown,
  Database,
  HeartPulse,
  KeyRound,
  LockKeyhole,
  LogOut,
  Menu,
  Moon,
  Monitor,
  Network,
  Plug,
  Server,
  Settings2,
  Sun,
  Loader2,
} from 'lucide-react'
import { api } from '../api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from '@/components/ui/sheet'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogFooter,
  DialogDescription,
} from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { ErrorNotice } from '@/components/console'
import { useTheme, type ThemeMode } from '@/hooks/use-theme'
import { cn } from '@/lib/utils'

type PasswordForm = {
  current_password: string
  new_password: string
  confirm_password: string
}
const navigation = [
  [
    {
      path: '/performance',
      label: 'performance',
      icon: Activity,
    },
    { path: '/live-routing', label: 'liveRouting', icon: Network },
    {
      path: '/requests',
      label: 'requestLog',
      icon: Database,
    },
    {
      path: '/usage',
      label: 'usage',
      icon: ArrowRightLeft,
    },
    {
      path: '/health',
      label: 'upstreamHealth',
      icon: HeartPulse,
    },
  ],
  [
    { path: '/connect', label: 'connectClients', icon: Plug },
    {
      path: '/providers',
      label: 'providers',
      icon: Server,
    },
    {
      path: '/models',
      label: 'modelRoutes',
      icon: Settings2,
    },
    {
      path: '/access-keys',
      label: 'accessKeys',
      icon: KeyRound,
    },
  ],
]

export default function ConsoleLayout({
  onSignedOut,
}: {
  onSignedOut: () => void
}) {
  const { t } = useTranslation()

  const [mobileOpen, setMobileOpen] = useState(false)
  const location = useLocation()
  const [passwordOpen, setPasswordOpen] = useState(false)
  const { mode, setMode } = useTheme()
  const form = useForm<PasswordForm>()
  const logout = useMutation({
    mutationFn: () => api('/api/admin/logout', { method: 'POST' }),
    onSuccess: onSignedOut,
  })
  const changePassword = useMutation({
    mutationFn: (values: PasswordForm) =>
      api('/api/admin/change-password', {
        method: 'POST',
        body: JSON.stringify({
          current_password: values.current_password,
          new_password: values.new_password,
        }),
      }),
    onSuccess: () => {
      form.reset()
      setPasswordOpen(false)
      onSignedOut()
    },
  })
  const links = (
    <nav
      aria-label={t('mainNavigation')}
      className="flex-1 space-y-6 px-3 py-5"
    >
      {navigation.map((group, index) => (
        <div key={index} className="space-y-1">
          {group.map(({ path, label, icon: Icon }) => (
            <NavLink
              key={path}
              to={path}
              onClick={() => setMobileOpen(false)}
              className={({ isActive }) =>
                cn(
                  'flex h-9 items-center gap-2.5 rounded-md px-3 text-[13px] transition-colors hover:bg-sidebar-accent hover:text-sidebar-accent-foreground',
                  isActive
                    ? 'bg-sidebar-accent font-medium text-sidebar-accent-foreground'
                    : 'text-sidebar-foreground',
                )
              }
            >
              <Icon className="size-4" strokeWidth={1.7} />
              {t(label)}
            </NavLink>
          ))}
        </div>
      ))}
    </nav>
  )
  const account = (
    <div className="border-t border-sidebar-border p-3">
      <ErrorNotice error={logout.error} />
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            variant="ghost"
            className="w-full justify-between px-3 font-normal"
          >
            <span className="flex items-center gap-2.5">
              <span className="flex size-6 items-center justify-center rounded-full border bg-surface text-[11px] font-medium">
                {t('avatar')}
              </span>
              {t('administrator')}
            </span>
            <ChevronDown className="size-3.5 text-muted-foreground" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" side="top" className="w-48">
          <DropdownMenuLabel className="text-xs font-normal text-muted-foreground">
            {t('appearance')}
          </DropdownMenuLabel>
          <DropdownMenuRadioGroup
            value={mode}
            onValueChange={(value) => setMode(value as ThemeMode)}
          >
            <DropdownMenuRadioItem value="system">
              <Monitor className="size-4" />
              {t('system')}
            </DropdownMenuRadioItem>
            <DropdownMenuRadioItem value="light">
              <Sun className="size-4" />
              {t('light')}
            </DropdownMenuRadioItem>
            <DropdownMenuRadioItem value="dark">
              <Moon className="size-4" />
              {t('dark')}
            </DropdownMenuRadioItem>
          </DropdownMenuRadioGroup>
          <DropdownMenuSeparator />
          <DropdownMenuLabel className="text-xs font-normal text-muted-foreground">
            {t('language')}
          </DropdownMenuLabel>
          <DropdownMenuRadioGroup
            value={preferredLanguage()}
            onValueChange={(value) => setLanguage(value as Language)}
          >
            <DropdownMenuRadioItem value="system">
              {t('systemLanguage')}
            </DropdownMenuRadioItem>
            <DropdownMenuRadioItem value="en" lang="en">
              English
            </DropdownMenuRadioItem>
            <DropdownMenuRadioItem value="zh-CN" lang="zh-CN">
              简体中文
            </DropdownMenuRadioItem>
          </DropdownMenuRadioGroup>
          <DropdownMenuSeparator />
          <DropdownMenuItem
            onSelect={() => {
              setMobileOpen(false)
              setPasswordOpen(true)
              changePassword.reset()
            }}
          >
            <LockKeyhole />
            {t('changePassword')}
          </DropdownMenuItem>
          <DropdownMenuItem
            disabled={logout.isPending}
            onSelect={() => logout.mutate()}
          >
            <LogOut />
            {t('signOut')}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  )
  return (
    <div className="min-h-dvh lg:flex lg:h-dvh lg:overflow-hidden">
      <aside className="hidden w-60 shrink-0 flex-col border-r border-sidebar-border bg-sidebar lg:flex">
        <div className="flex h-16 shrink-0 items-center gap-2.5 px-6">
          <img src="/model-confluence.svg" alt="" className="size-7" />
          <span className="text-base font-semibold tracking-tight">
            {t('productName')}
          </span>
        </div>
        {links}
        {account}
      </aside>
      <div className="min-w-0 flex-1 lg:flex lg:flex-col">
        <header className="sticky top-0 z-30 flex h-14 items-center justify-between border-b bg-background px-4 lg:hidden">
          <div className="flex items-center gap-2">
            <img src="/model-confluence.svg" alt="" className="size-6" />
            <span className="font-semibold">{t('productName')}</span>
          </div>
          <Button
            variant="ghost"
            size="icon"
            aria-label={t('openNavigation')}
            onClick={() => setMobileOpen(true)}
          >
            <Menu />
          </Button>
        </header>
        <main
          id="main-content"
          className="min-w-0 flex-1 p-4 sm:p-6 lg:overflow-y-auto"
        >
          {['/access-keys', '/providers', '/models'].includes(
            location.pathname,
          ) && <SetupSteps key={location.pathname} />}
          <Outlet />
        </main>
      </div>
      <Sheet open={mobileOpen} onOpenChange={setMobileOpen}>
        <SheetContent
          side="left"
          className="gap-0 bg-sidebar p-0 data-[side=left]:w-64 data-[side=left]:sm:max-w-64"
        >
          <SheetHeader className="h-16 justify-center border-b px-6">
            <SheetTitle>{t('productName')}</SheetTitle>
            <SheetDescription className="sr-only">
              {t('navigationAndAdministratorSettings')}
            </SheetDescription>
          </SheetHeader>
          {links}
          {account}
        </SheetContent>
      </Sheet>
      <Dialog
        open={passwordOpen}
        onOpenChange={(open) => {
          if (!changePassword.isPending) {
            setPasswordOpen(open)
            form.reset()
          }
        }}
      >
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{t('changeAdministratorPassword')}</DialogTitle>
            <DialogDescription className="sr-only">
              {t('signInAgainAfterChangingYour')}
            </DialogDescription>
          </DialogHeader>
          <form
            id="password-form"
            onSubmit={form.handleSubmit((values) =>
              changePassword.mutate(values),
            )}
            className="space-y-4"
          >
            <div className="field">
              <Label htmlFor="current-password">{t('currentPassword')}</Label>
              <Input
                id="current-password"
                type="password"
                autoComplete="current-password"
                {...form.register('current_password', {
                  required: 'enterYourCurrentPassword',
                })}
                aria-invalid={!!form.formState.errors.current_password}
              />
              <p className="field__error">
                {form.formState.errors.current_password?.message &&
                  t(form.formState.errors.current_password?.message)}
              </p>
            </div>
            <div className="field">
              <Label htmlFor="new-password">{t('newPassword')}</Label>
              <Input
                id="new-password"
                type="password"
                autoComplete="new-password"
                {...form.register('new_password', {
                  required: 'enterANewPassword',
                  minLength: {
                    value: 12,
                    message: 'useAtLeast12Characters',
                  },
                })}
                aria-invalid={!!form.formState.errors.new_password}
              />
              <p className="field__error">
                {form.formState.errors.new_password?.message &&
                  t(form.formState.errors.new_password?.message)}
              </p>
            </div>
            <div className="field">
              <Label htmlFor="confirm-password">
                {t('confirmNewPassword')}
              </Label>
              <Input
                id="confirm-password"
                type="password"
                autoComplete="new-password"
                {...form.register('confirm_password', {
                  validate: (value) =>
                    value === form.getValues('new_password') ||
                    'passwordsDoNotMatch',
                })}
                aria-invalid={!!form.formState.errors.confirm_password}
              />
              <p className="field__error">
                {form.formState.errors.confirm_password?.message &&
                  t(form.formState.errors.confirm_password?.message)}
              </p>
            </div>
            <ErrorNotice error={changePassword.error} />
          </form>
          <DialogFooter>
            <Button
              variant="outline"
              disabled={changePassword.isPending}
              onClick={() => setPasswordOpen(false)}
            >
              {t('cancel')}
            </Button>
            <Button
              type="submit"
              form="password-form"
              disabled={changePassword.isPending}
            >
              {changePassword.isPending && <Loader2 className="animate-spin" />}
              {t('changePassword')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}
