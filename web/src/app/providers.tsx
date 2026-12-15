import { QueryClientProvider } from '@tanstack/react-query'
import { MotionConfig } from 'motion/react'
import { lazy, Suspense, type ReactNode } from 'react'

import { Toaster } from '@/components/ui/Toaster'
import { TooltipProvider } from '@/components/ui/Tooltip'

import { queryClient } from './queryClient'
import { LocaleSync } from './sync/LocaleSync'
import { RealtimeLifecycle } from './sync/RealtimeLifecycle'
import { SessionSync } from './sync/SessionSync'

/**
 * The query inspector is opt-in (localStorage "infradash.devtools" = "1") so
 * its floating button never covers the UI during reviews and screenshots.
 */
function devToolsRequested(): boolean {
  try {
    return localStorage.getItem('infradash.devtools') === '1'
  } catch {
    return false
  }
}

/** Dev-only query inspector (removed from production builds). */
const DevTools =
  import.meta.env.DEV && devToolsRequested() ? lazy(() => import('./DevTools')) : null

/**
 * Global providers: data cache, motion preferences, tooltips, toasts and the
 * session/realtime/locale synchronisers. i18n is initialised by '@/i18n'
 * and the theme by initTheme() (main.tsx).
 */
export function AppProviders({ children }: { children: ReactNode }) {
  return (
    <QueryClientProvider client={queryClient}>
      <MotionConfig reducedMotion="user">
        <TooltipProvider>
          {children}
          <Toaster />
        </TooltipProvider>
      </MotionConfig>
      <SessionSync />
      <RealtimeLifecycle />
      <LocaleSync />
      {DevTools ? (
        <Suspense fallback={null}>
          <DevTools />
        </Suspense>
      ) : null}
    </QueryClientProvider>
  )
}
