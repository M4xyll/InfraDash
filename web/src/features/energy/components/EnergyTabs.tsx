import { Gauge, PlugZap, ReceiptText } from 'lucide-react'
import { motion } from 'motion/react'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import { NavLink } from 'react-router'

import { cn } from '@/lib/cn'

const TABS = [
  { to: '/energy', end: true, labelKey: 'tabs.overview', icon: Gauge },
  { to: '/energy/pdus', end: false, labelKey: 'tabs.pdus', icon: PlugZap },
  { to: '/energy/tariffs', end: false, labelKey: 'tabs.tariffs', icon: ReceiptText },
] as const

/** Sub-navigation of the energy module (overview, PDUs, tariffs): real links, one URL each. */
export function EnergyTabs({ className }: { className?: string }) {
  const { t } = useTranslation('energy')
  const layoutId = useId()
  return (
    <nav
      aria-label={t('tabs.label')}
      className={cn(
        'mb-5 scrollbar-none flex items-center gap-1 overflow-x-auto border-b border-line',
        className,
      )}
    >
      {TABS.map(({ to, end, labelKey, icon: Icon }) => (
        <NavLink
          key={to}
          to={to}
          end={end}
          className={({ isActive }) =>
            cn(
              'relative -mb-px inline-flex h-9 shrink-0 items-center gap-1.5 rounded-t-sm px-2.5 text-sm font-medium',
              'transition-colors duration-150 hover:text-fg focus-visible:outline-offset-[-2px]',
              isActive ? 'text-fg' : 'text-fg-subtle',
            )
          }
        >
          {({ isActive }) => (
            <>
              <Icon className="size-4" aria-hidden />
              {t(labelKey)}
              {isActive ? (
                <motion.span
                  layoutId={layoutId}
                  className="absolute inset-x-1.5 -bottom-px h-0.5 rounded-full bg-accent"
                  transition={{ type: 'spring', stiffness: 520, damping: 40 }}
                />
              ) : null}
            </>
          )}
        </NavLink>
      ))}
    </nav>
  )
}
