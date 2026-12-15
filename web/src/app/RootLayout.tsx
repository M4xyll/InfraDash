import { useEffect } from 'react'
import { Outlet, ScrollRestoration, useLocation, useNavigation } from 'react-router'

import { cn } from '@/lib/cn'

import { leaveKioskMode } from './guards/kiosk'

/** Thin accent bar while a lazy route (code + loader) is loading. */
function NavigationProgress() {
  const busy = useNavigation().state === 'loading'
  return (
    <div
      aria-hidden
      className={cn(
        'fixed inset-x-0 top-0 z-tooltip h-0.5 origin-left bg-accent transition-[transform,opacity] ease-out',
        busy
          ? 'scale-x-75 opacity-100 delay-150 duration-[2400ms]'
          : 'scale-x-100 opacity-0 duration-300',
      )}
    />
  )
}

/** Root route: navigation progress, scroll restoration, kiosk mode exit. */
export function RootLayout() {
  const { pathname } = useLocation()
  useEffect(() => {
    leaveKioskMode(pathname)
  }, [pathname])
  return (
    <>
      <NavigationProgress />
      <Outlet />
      <ScrollRestoration />
    </>
  )
}
