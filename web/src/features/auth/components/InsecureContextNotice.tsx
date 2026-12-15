import { ShieldAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

/**
 * Warns when the page is served over plain HTTP from a non-local host:
 * passwords would travel in clear text and the session cookie is exposed.
 */
export function InsecureContextNotice({ className }: { className?: string }) {
  const { t } = useTranslation()
  if (typeof window === 'undefined' || window.isSecureContext) return null
  return (
    <div
      role="note"
      className={cn(
        'flex items-start gap-2.5 rounded-lg border border-degraded/30 bg-degraded-soft px-3.5 py-2.5 text-sm text-fg',
        className,
      )}
    >
      <ShieldAlert className="mt-0.5 size-4 shrink-0 text-degraded" aria-hidden />
      <span>
        <strong className="font-medium">{t('auth:insecure.title')}</strong>{' '}
        {t('auth:insecure.description')}
      </span>
    </div>
  )
}
