import { ChevronRight, Network, RadioTower, Server } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { Card, CardHeader } from '@/components/ui/Card'

import type { QuickAction } from '../hooks/useQuickActions'

const ICONS: Record<QuickAction['key'], typeof Server> = {
  addServer: Server,
  enrollAgent: RadioTower,
  createSubnet: Network,
}

/** Shortcuts to the most common first steps (only the permitted ones are passed in). */
export function QuickActions({
  actions,
  className,
}: {
  actions: readonly QuickAction[]
  className?: string
}) {
  const { t } = useTranslation('dashboard')
  return (
    <Card className={className}>
      <CardHeader title={t('actions.title')} description={t('actions.description')} />
      <ul className="flex flex-col p-2">
        {actions.map((a) => {
          const Icon = ICONS[a.key]
          return (
            <li key={a.key}>
              <Link
                to={a.to}
                className="group flex items-center gap-3 rounded-md px-2.5 py-2.5 transition-colors hover:bg-surface-2"
              >
                <span className="grid size-8 shrink-0 place-items-center rounded-md border border-line bg-surface-2 text-fg-muted shadow-highlight transition-colors group-hover:border-accent-line group-hover:text-accent-ink">
                  <Icon aria-hidden className="size-4" />
                </span>
                <span className="flex min-w-0 flex-1 flex-col">
                  <span className="text-sm font-medium text-fg">{t(`actions.${a.key}.title`)}</span>
                  <span className="truncate text-xs text-fg-subtle">
                    {t(`actions.${a.key}.description`)}
                  </span>
                </span>
                <ChevronRight
                  aria-hidden
                  className="size-4 text-fg-faint transition-transform duration-150 group-hover:translate-x-0.5 group-hover:text-fg-muted motion-reduce:transition-none"
                />
              </Link>
            </li>
          )
        })}
      </ul>
    </Card>
  )
}
