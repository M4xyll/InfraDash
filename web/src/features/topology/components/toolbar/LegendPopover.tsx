import { Archive, Container, Database, Globe, Info, MapPin, Monitor, Server } from 'lucide-react'
import type { ReactNode } from 'react'
import { Trans, useTranslation } from 'react-i18next'

import { StatusDot } from '@/components/data/StatusDot'
import { Button } from '@/components/ui/Button'
import { Kbd } from '@/components/ui/Kbd'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/Popover'
import { ASSET_STATUSES } from '@/lib/status'

const NODE_ITEMS: { key: string; icon: ReactNode }[] = [
  { key: 'internet', icon: <Globe /> },
  { key: 'location', icon: <MapPin /> },
  { key: 'server', icon: <Server /> },
  { key: 'vm', icon: <Monitor /> },
  { key: 'container', icon: <Container /> },
  { key: 'backup_target', icon: <Archive /> },
  { key: 'storage_pool', icon: <Database /> },
]

const EDGE_ITEMS: { key: string; stroke: string; dash?: string; width: number }[] = [
  { key: 'uplink', stroke: 'var(--c-accent)', dash: '3 5', width: 3 },
  { key: 'hosts', stroke: 'var(--c-line-strong)', width: 1.5 },
  { key: 'backup', stroke: 'var(--c-chart-7)', dash: '6 4', width: 1.5 },
  { key: 'storage', stroke: 'var(--c-chart-3)', dash: '0.1 4', width: 2 },
]

/** What shapes, lines and colours mean, plus the canvas shortcuts. */
export function LegendPopover() {
  const { t } = useTranslation('topology')
  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button size="sm" variant="ghost" icon={<Info />}>
          <span className="max-lg:sr-only">{t('legend.title')}</span>
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-[min(22rem,calc(100vw-1rem))] p-4">
        <h2 className="text-sm font-semibold text-fg">{t('legend.title')}</h2>
        <div className="mt-3 grid grid-cols-2 gap-x-4 gap-y-1.5">
          {NODE_ITEMS.map((item) => (
            <div key={item.key} className="flex items-center gap-2 text-xs text-fg-muted">
              <span aria-hidden className="text-fg-subtle [&_svg]:size-3.5">
                {item.icon}
              </span>
              {t(`nodeType.${item.key}`)}
            </div>
          ))}
        </div>
        <h3 className="mt-4 text-xs font-medium text-fg-subtle">{t('legend.links')}</h3>
        <ul className="mt-1.5 flex flex-col gap-1.5">
          {EDGE_ITEMS.map((item) => (
            <li key={item.key} className="flex items-center gap-2.5 text-xs text-fg-muted">
              <svg aria-hidden width="36" height="8" className="shrink-0">
                <line
                  x1="2"
                  y1="4"
                  x2="34"
                  y2="4"
                  stroke={item.stroke}
                  strokeWidth={item.width}
                  strokeDasharray={item.dash}
                  strokeLinecap="round"
                />
              </svg>
              {t(`legend.edge.${item.key}`)}
            </li>
          ))}
        </ul>
        <h3 className="mt-4 text-xs font-medium text-fg-subtle">{t('legend.statuses')}</h3>
        <div className="mt-1.5 flex flex-wrap gap-x-3 gap-y-1.5">
          {ASSET_STATUSES.map((status) => (
            <span key={status} className="inline-flex items-center gap-1.5 text-xs text-fg-muted">
              <StatusDot status={status} size="md" />
              {t(`common:status.asset.${status}`)}
            </span>
          ))}
        </div>
        <h3 className="mt-4 text-xs font-medium text-fg-subtle">{t('legend.shortcuts')}</h3>
        <ul className="mt-1.5 flex flex-col gap-1 text-xs text-fg-muted">
          {(['search', 'select', 'focus', 'pan'] as const).map((key) => (
            <li key={key} className="flex flex-wrap items-center gap-1">
              <Trans t={t} i18nKey={`legend.shortcut.${key}`} components={{ kbd: <Kbd /> }} />
            </li>
          ))}
        </ul>
      </PopoverContent>
    </Popover>
  )
}
