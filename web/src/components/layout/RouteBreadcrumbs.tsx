import { ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link, useMatches } from 'react-router'

import { cn } from '@/lib/cn'
import { isRouteHandle } from '@/lib/routing'

import { useDynamicCrumbs } from './crumbStore'
import { mergeCrumbs } from './crumbTrail'

/** Breadcrumb trail built from route `handle.crumb` (+ the page's dynamic crumbs). */
export function RouteBreadcrumbs({ className }: { className?: string }) {
  const { t } = useTranslation()
  const matches = useMatches()
  const dynamic = useDynamicCrumbs()
  const crumbs = mergeCrumbs(
    matches
      .filter((m) => isRouteHandle(m.handle) && m.handle.crumb)
      .map((m) => ({ id: m.id, to: m.pathname, label: t((m.handle as { crumb: string }).crumb) })),
    dynamic,
  )
  if (crumbs.length === 0) return null
  return (
    <nav aria-label={t('layout:breadcrumbs')} className={cn('min-w-0', className)}>
      <ol className="flex min-w-0 items-center gap-1.5 text-sm">
        {crumbs.map((c, i) => {
          const last = i === crumbs.length - 1
          // Below sm only the last crumb shows: each separator lives in the
          // crumb it precedes so it hides with it, and the last one's goes too.
          return (
            <li
              key={c.id}
              className={cn('flex min-w-0 items-center gap-1.5', !last && 'hidden sm:flex')}
            >
              {i > 0 ? (
                <ChevronRight
                  aria-hidden
                  className="hidden size-3.5 shrink-0 text-fg-faint sm:block"
                />
              ) : null}
              {last || !c.to ? (
                <span aria-current="page" className="block min-w-0 truncate font-medium text-fg">
                  {c.label}
                </span>
              ) : (
                <Link
                  to={c.to}
                  className="block min-w-0 truncate text-fg-subtle transition-colors hover:text-fg"
                >
                  {c.label}
                </Link>
              )}
            </li>
          )
        })}
      </ol>
    </nav>
  )
}
