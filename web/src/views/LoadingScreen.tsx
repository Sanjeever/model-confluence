import { useTranslation } from 'react-i18next'
import { Loading } from '@/components/console'
export default function LoadingScreen() {
  const { t } = useTranslation()

  return (
    <main className="flex min-h-dvh items-center justify-center">
      <Loading label={t('connectingToTheAdminService')} />
    </main>
  )
}
