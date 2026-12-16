import { ArrowUpRight, Download, RefreshCw, Rocket } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { TimeAgo } from '@/components/data/TimeAgo'
import { Button } from '@/components/ui/Button'
import { Spinner } from '@/components/ui/Spinner'
import { cn } from '@/lib/cn'

import { GITHUB_RELEASES_URL, useUpdateCheck, useUpdaterStatus } from '../api'
import { useInstallUpdate } from './InstallUpdateDialog'
import { SettingsSection } from '@/features/settings/components/SettingsSection'

function VersionValue({
  value,
  loading,
  fallback,
}: {
  value: string | null
  loading: boolean
  fallback: string
}) {
  if (loading) return <Spinner className="size-3.5" />
  return <span className="font-mono text-sm text-fg">{value ?? fallback}</span>
}

/**
 * Settings section: the version the server runs, the latest stable release
 * published on GitHub, and a manual "check now". When the updater sidecar is
 * configured, the latest release can be installed from here: one click pulls
 * the image and rolls the stack.
 */
export function AboutSection() {
  const { t } = useTranslation('updates')
  const update = useUpdateCheck()
  const updater = useUpdaterStatus()
  const install = useInstallUpdate()

  const checking = update.checking
  const canInstall = Boolean(updater.data?.enabled) && update.updateAvailable
  let status = <span className="text-sm text-fg-subtle">{t('about.upToDate')}</span>
  if (update.updateAvailable) {
    status = (
      <a
        href={update.releaseUrl}
        target="_blank"
        rel="noreferrer"
        className="inline-flex items-center gap-1 text-sm font-medium text-accent hover:underline"
      >
        {t('about.available', { version: update.latestVersion?.replace(/^v/, '') })}
        <ArrowUpRight className="size-3.5" aria-hidden />
      </a>
    )
  } else if (update.failed) {
    status = <span className="text-sm text-fg-subtle">{t('about.failed')}</span>
  } else if (update.pending) {
    status = (
      <span className="text-sm text-fg-faint">
        <Spinner className="size-3.5" />
      </span>
    )
  }

  return (
    <SettingsSection
      id="about"
      icon={<Rocket />}
      title={t('about.title')}
      description={t('about.description')}
    >
      <div className="flex flex-col gap-2 text-sm">
        <div className="flex items-center justify-between gap-3">
          <span className="text-fg-subtle">{t('about.current')}</span>
          <VersionValue
            value={update.currentVersion || null}
            loading={update.pending}
            fallback={t('about.unknown')}
          />
        </div>
        <div className="flex items-center justify-between gap-3">
          <span className="text-fg-subtle">{t('about.latest')}</span>
          <VersionValue
            value={update.latestVersion}
            loading={update.pending && !update.latestVersion}
            fallback={t('about.unknown')}
          />
        </div>
        <div className="flex items-center justify-between gap-3">
          <span className="text-fg-subtle">{t('about.status')}</span>
          {status}
        </div>
      </div>
      <div className="flex items-center justify-between gap-3">
        <span className="text-xs text-fg-faint">
          {update.checkedAt ? (
            <>
              {t('about.checkedAtPrefix')} <TimeAgo date={update.checkedAt} />
            </>
          ) : (
            t('about.neverChecked')
          )}
        </span>
        <div className="flex items-center gap-2">
          {canInstall && (
            <Button
              onClick={() => install.openDialog(update.latestVersion ?? '')}
              disabled={checking}
            >
              <Download aria-hidden />
              {t('about.install', { version: update.latestVersion?.replace(/^v/, '') })}
            </Button>
          )}
          <Button
            variant="outline"
            size="sm"
            onClick={() => void update.refetch()}
            disabled={checking}
          >
            <RefreshCw className={cn(checking && 'animate-spin')} aria-hidden />
            {checking ? t('about.checking') : t('about.checkNow')}
          </Button>
        </div>
      </div>
      <p className="text-xs text-fg-faint">
        {canInstall ? t('about.installHint') : `${t('about.manualHint')} `}
        {!canInstall && (
          <a
            href={GITHUB_RELEASES_URL}
            target="_blank"
            rel="noreferrer"
            className="text-fg-muted underline hover:text-fg"
          >
            {t('about.releasesPage')}
          </a>
        )}
      </p>
      {install.element}
    </SettingsSection>
  )
}
