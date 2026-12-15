import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMatches } from 'react-router'

import { cn } from '@/lib/cn'
import { useRealtimeInvalidation } from '@/lib/realtime/invalidation'
import { isRouteHandle } from '@/lib/routing'

import { CommandPalette } from './CommandPalette'
import { MobileNav } from './MobileNav'
import { PermissionOutlet } from './PermissionOutlet'
import { Sidebar } from './Sidebar'
import { Topbar } from './Topbar'
import { TwoFactorBanner } from './TwoFactorBanner'

/** Authenticated application frame: sidebar, top bar, content, palette. */
export function AppShell() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  useRealtimeInvalidation(queryClient)
  const [navOpen, setNavOpen] = useState(false)
  const matches = useMatches()
  const fullBleed = matches.some((m) => isRouteHandle(m.handle) && m.handle.fullBleed)

  return (
    <div className="flex min-h-dvh bg-bg">
      <a
        href="#main"
        className="sr-only z-tooltip rounded-md bg-accent px-3 py-2 text-sm font-medium text-accent-fg focus:not-sr-only focus:fixed focus:top-2 focus:left-2"
      >
        {t('layout:skipToContent')}
      </a>
      <Sidebar />
      <MobileNav open={navOpen} onOpenChange={setNavOpen} />
      <div className="flex min-w-0 flex-1 flex-col">
        <Topbar onOpenNav={() => setNavOpen(true)} />
        <TwoFactorBanner />
        <main
          id="main"
          tabIndex={-1}
          className="relative flex min-h-0 flex-1 flex-col focus:outline-none"
        >
          {fullBleed ? null : (
            <div
              aria-hidden
              className="pointer-events-none absolute inset-x-0 top-0 h-64 bg-graticule mask-fade-down opacity-50"
            />
          )}
          <div
            className={cn(
              'relative flex min-h-0 flex-1 flex-col',
              !fullBleed && 'mx-auto w-full max-w-[1600px] px-4 py-6 sm:px-6 lg:px-8 lg:py-8',
            )}
          >
            <PermissionOutlet />
          </div>
        </main>
      </div>
      <CommandPalette />
    </div>
  )
}
