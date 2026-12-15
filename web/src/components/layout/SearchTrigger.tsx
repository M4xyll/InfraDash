import { Search } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Kbd } from '@/components/ui/Kbd'
import { cn } from '@/lib/cn'
import { modKeyLabel } from '@/lib/platform'

import { setCommandPaletteOpen } from './commandPaletteState'

/**
 * Opens the command palette; looks like a search field on wide screens. The
 * accessible name is the visible text (WCAG 2.5.3, label in name), so voice
 * control users can say what they see.
 */
export function SearchTrigger({ className }: { className?: string }) {
  const { t } = useTranslation()
  return (
    <button
      type="button"
      onClick={() => setCommandPaletteOpen(true)}
      aria-label={t('layout:palette.trigger')}
      aria-keyshortcuts="Control+K Meta+K"
      className={cn(
        'group inline-flex h-8 items-center gap-2 rounded-md border border-line bg-surface-1 px-2 text-sm text-fg-subtle',
        'transition-colors hover:border-line-strong hover:text-fg-muted md:w-64 md:px-2.5',
        className,
      )}
    >
      <Search className="size-4 shrink-0" aria-hidden />
      <span className="hidden flex-1 text-left md:inline">{t('layout:palette.trigger')}</span>
      <span className="hidden items-center gap-0.5 md:inline-flex" aria-hidden>
        <Kbd>{modKeyLabel()}</Kbd>
        <Kbd>K</Kbd>
      </span>
    </button>
  )
}
