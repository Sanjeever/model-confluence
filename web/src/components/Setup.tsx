import { useTranslation } from 'react-i18next'
import { Link, Navigate } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { CheckCircle2, Circle } from 'lucide-react'
import { api, type Overview } from '../api'
import { ErrorNotice, Loading } from './console'

function useSetup() {
  return useQuery({
    queryKey: ['setup'],
    queryFn: () => api<Overview>('/api/admin/overview'),
  })
}
function configured(data: Overview) {
  return data.has_access && data.has_provider && data.has_route
}

export function SetupLanding() {
  const setup = useSetup()
  if (setup.isFetching) return <Loading />
  if (setup.error)
    return <ErrorNotice error={setup.error} retry={() => setup.refetch()} />
  return (
    <Navigate
      replace
      to={setup.data && configured(setup.data) ? '/performance' : '/connect'}
    />
  )
}

export function SetupSteps() {
  const { t } = useTranslation()
  const { data, error } = useSetup()
  if (error) return <ErrorNotice error={error} />
  if (!data || configured(data)) return null
  const steps = [
    { label: 'accessKeys', done: data.has_access, path: '/access-keys' },
    {
      label: 'setupProvider',
      done: data.has_provider,
      path: data.providers ? '/providers' : '/providers/new',
    },
    {
      label: 'virtualModel',
      done: data.has_route,
      path: data.virtual_models ? '/models' : '/models/new',
    },
  ]
  return (
    <nav
      aria-label={t('firstSetup')}
      className="mb-5 flex flex-wrap items-center gap-x-5 gap-y-2 border-b py-3 text-sm"
    >
      {steps.map(({ label, done, path }) => (
        <Link
          key={path}
          to={path}
          className="inline-flex items-center gap-1.5 hover:underline"
        >
          {done ? (
            <CheckCircle2
              aria-label={t('completed')}
              className="size-4 text-success"
            />
          ) : (
            <Circle className="size-4 text-muted-foreground" />
          )}
          {t(label)}
        </Link>
      ))}
      <Link className="text-link" to="/connect">
        {t('checkAndConnect')}
      </Link>
    </nav>
  )
}
