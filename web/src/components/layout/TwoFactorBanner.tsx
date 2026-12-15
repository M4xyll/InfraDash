import { ShieldAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation } from 'react-router'

import { useMe } from '@/features/auth/api'

/**
 * Shown while `must_setup_2fa` is set: the server rejects most requests
 * until TOTP is enabled, so the user is kept on /profile (AuthGuard).
 */
export function TwoFactorBanner() {
  const { t } = useTranslation()
  const { data: me } = useMe()
  const { pathname } = useLocation()
  if (!me?.must_setup_2fa) return null
  return (
    <div
      role="status"
      className="flex items-center gap-3 border-b border-degraded/30 bg-degraded-soft px-4 py-2.5 text-sm text-fg lg:px-6"
    >
      <ShieldAlert className="size-4 shrink-0 text-degraded" aria-hidden />
      <p className="min-w-0 flex-1">
        <strong className="font-medium">{t('layout:twoFactorBanner.title')}</strong>{' '}
        <span className="text-fg-muted">{t('layout:twoFactorBanner.description')}</span>
      </p>
      {pathname !== '/profile' ? (
        <Link
          to="/profile"
          className="shrink-0 font-medium text-fg underline underline-offset-2 hover:text-accent-ink"
        >
          {t('layout:twoFactorBanner.action')}
        </Link>
      ) : null}
    </div>
  )
}
