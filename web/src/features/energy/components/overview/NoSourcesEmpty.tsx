import { createElement } from 'react'
import { Server, Zap } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { cn } from '@/lib/cn'

import { SOURCE_TYPES } from '../../lib/sourceForm'
import { SOURCE_TYPE_ICONS } from '../../lib/sourceTypes'

/**
 * No server has a power source yet. Sources are configured per server (its
 * Energy tab), so the call to action leads to the server list; the four
 * kinds of source are explained so users know what they need first.
 * `compact`: shown above past consumption that is still reported.
 */
export function NoSourcesEmpty({ compact = false }: { compact?: boolean }) {
  const { t } = useTranslation('energy')
  return (
    <div className="panel">
      <EmptyState
        size={compact ? 'compact' : 'default'}
        icon={<Zap />}
        title={t('empty.title')}
        description={t('empty.description')}
        action={
          <Button asChild variant="primary" icon={<Server />}>
            <Link to="/servers">{t('empty.servers')}</Link>
          </Button>
        }
      />
      <ul
        className={cn(
          'mx-auto grid max-w-4xl gap-3 px-6 text-sm sm:grid-cols-2 xl:grid-cols-4',
          compact ? 'pb-6' : 'pb-10',
        )}
      >
        {SOURCE_TYPES.map((type) => (
          <li
            key={type}
            className="flex flex-col gap-1 rounded-lg border border-line-subtle bg-surface-2/50 p-3"
          >
            <span className="flex items-center gap-1.5 font-medium text-fg">
              {createElement(SOURCE_TYPE_ICONS[type], {
                className: 'size-4 text-fg-subtle',
                'aria-hidden': true,
              })}
              {t(`sourceTypes.${type}.label`)}
            </span>
            <span className="text-xs text-fg-subtle">{t(`sourceTypes.${type}.description`)}</span>
          </li>
        ))}
      </ul>
    </div>
  )
}
