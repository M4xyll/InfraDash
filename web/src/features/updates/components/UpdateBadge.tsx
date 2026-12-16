import { X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

import { DISMISS_KEY, useUpdateCheck } from '../api'

/**
 * Topbar pill shown when a newer stable release is published on GitHub.
 * Clicking it opens the release page; the cross hides it until the next
 * release (per-version dismissal, kept in localStorage).
 */
export function UpdateBadge({ className }: { className?: string }) {
  const { t } = useTranslation('updates')
  const { updateAvailable, latestVersion, releaseUrl } = useUpdateCheck()
  const [dismissed, setDismissed] = useState<string | null>(() => {
    try {
      return localStorage.getItem(DISMISS_KEY)
    } catch {
      return null
    }
  })

  // Comparing the dismissed version to the latest one means a brand-new
  // release re-shows the badge on its own, no state reset needed.
  if (!updateAvailable || !latestVersion || dismissed === latestVersion) return null

  const bare = latestVersion.replace(/^v/, '')
  return (
    <span
      className={cn(
        'inline-flex h-7 items-center gap-1 rounded-full border border-accent-line bg-accent-soft text-xs font-medium select-none',
        className,
      )}
    >
      <a
        href={releaseUrl}
        target="_blank"
        rel="noreferrer"
        className="inline-flex h-full items-center gap-1.5 rounded-full px-2.5 text-accent hover:underline"
        title={t('badge.title', { version: bare })}
      >
        <span className="relative flex size-1.5" aria-hidden>
          <span className="absolute inset-0 animate-ping rounded-full bg-accent opacity-50 [animation-duration:2.4s] motion-reduce:hidden" />
          <span className="relative size-1.5 rounded-full bg-accent" />
        </span>
        <span className="hidden md:inline">{t('badge.available', { version: bare })}</span>
        <span className="md:hidden">{bare}</span>
      </a>
      <button
        type="button"
        aria-label={t('badge.dismiss')}
        className="inline-flex h-full items-center rounded-full pr-2 pl-1 text-accent/70 hover:text-accent"
        onClick={() => {
          setDismissed(latestVersion)
          try {
            localStorage.setItem(DISMISS_KEY, latestVersion)
          } catch {
            // Storage unavailable: the badge comes back on the next reload.
          }
        }}
      >
        <X className="size-3.5" aria-hidden />
      </button>
    </span>
  )
}
