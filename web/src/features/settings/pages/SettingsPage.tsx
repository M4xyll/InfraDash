import { Lock } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/ui/ErrorState'
import { PageHeader } from '@/components/ui/PageHeader'
import { Skeleton } from '@/components/ui/Skeleton'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useSettings } from '../api'
import { SettingsForm } from '../components/SettingsForm'
import { AboutSection } from '@/features/updates/components/AboutSection'

/** /settings: instance-wide configuration. */
export function SettingsPage() {
  const { t } = useTranslation('settings')
  const canWrite = usePermission(PERMISSIONS.settingsWrite)
  const settings = useSettings()
  return (
    <div className="mx-auto w-full max-w-6xl">
      <PageHeader
        title={t('title')}
        description={t('description')}
        meta={
          canWrite ? null : (
            <span className="inline-flex items-center gap-1 rounded-sm bg-surface-2 px-1.5 py-0.5 text-2xs font-medium text-fg-muted">
              <Lock className="size-3" aria-hidden />
              {t('readOnly.badge')}
            </span>
          )
        }
      />
      {!canWrite ? (
        <p className="-mt-2 mb-4 text-sm text-fg-subtle">{t('readOnly.description')}</p>
      ) : null}
      <AboutSection />
      {settings.data ? (
        <SettingsForm settings={settings.data} readOnly={!canWrite} />
      ) : settings.error ? (
        <ErrorState error={settings.error} onRetry={() => void settings.refetch()} />
      ) : (
        <div aria-busy className="flex flex-col gap-8 pt-2">
          {[0, 1, 2].map((i) => (
            <div key={i} className="grid gap-4 lg:grid-cols-[17rem_1fr] lg:gap-10">
              <div className="flex flex-col gap-2">
                <Skeleton className="h-4 w-32" />
                <Skeleton className="h-3 w-56" />
              </div>
              <Skeleton className="h-40 rounded-lg" />
            </div>
          ))}
        </div>
      )}
    </div>
  )
}
