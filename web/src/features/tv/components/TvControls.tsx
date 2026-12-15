import { ArrowLeft, Maximize, Minimize } from 'lucide-react'
import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { cn } from '@/lib/cn'

import { useFullscreen } from '../hooks/useFullscreen'

const CONTROL =
  'inline-flex h-[2.8rem] items-center gap-[0.6rem] rounded-full border border-line-strong bg-surface-2/90 px-[1.1rem] text-[1.05rem] font-medium text-fg shadow-md backdrop-blur transition-colors hover:bg-surface-3 [&_svg]:size-[1.2rem]'

/**
 * Floating controls, shown only while the mouse moves (or a control has
 * focus): fullscreen toggle (also on the F key) and, for signed-in users,
 * the way back to the dashboard.
 */
export function TvControls({ visible, canExit }: { visible: boolean; canExit: boolean }) {
  const { t } = useTranslation('tv')
  const fullscreen = useFullscreen()
  const { toggle } = fullscreen

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() !== 'f' || e.ctrlKey || e.metaKey || e.altKey) return
      if (e.target instanceof HTMLElement && e.target.closest('input, textarea, [contenteditable]'))
        return
      toggle()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [toggle])

  return (
    <div
      className={cn(
        'fixed right-[1.6rem] bottom-[1.6rem] z-overlay flex items-center gap-[0.8rem] transition-opacity duration-300 focus-within:opacity-100',
        visible ? 'opacity-100' : 'pointer-events-none opacity-0',
      )}
    >
      {canExit ? (
        <Link to="/" className={CONTROL}>
          <ArrowLeft aria-hidden />
          {t('controls.exit')}
        </Link>
      ) : null}
      {fullscreen.supported ? (
        <button type="button" onClick={toggle} className={CONTROL} aria-keyshortcuts="F">
          {fullscreen.active ? <Minimize aria-hidden /> : <Maximize aria-hidden />}
          {t(fullscreen.active ? 'controls.exitFullscreen' : 'controls.fullscreen')}
        </button>
      ) : null}
    </div>
  )
}
