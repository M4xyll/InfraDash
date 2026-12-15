import { Plus, RefreshCw, Webhook } from 'lucide-react'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import type { IntegrationType } from '@/api/types'
import { Badge } from '@/components/ui/Badge'
import { cn } from '@/lib/cn'

import { IntegrationTypeIcon } from './IntegrationTypeIcon'

export interface IntegrationTypeCardProps {
  type: IntegrationType
  /** Number of integrations already configured with this type. */
  configured: number
  /** Opens the create sheet; omitted when the user cannot write. */
  onSelect?: (type: IntegrationType) => void
  className?: string
}

/**
 * Catalogue entry: what the type does, its capabilities and an Add action.
 * As a button, its name is "Add <type>" and the badges and description are
 * its accessible description, so screen readers announce all of it.
 */
export function IntegrationTypeCard({
  type,
  configured,
  onSelect,
  className,
}: IntegrationTypeCardProps) {
  const { t } = useTranslation('integrations')
  const uid = useId()
  const badgesId = `${uid}-badges`
  const descriptionId = `${uid}-description`
  const body = (
    <>
      <div className="flex items-start gap-3">
        <IntegrationTypeIcon type={type} />
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          <span className="truncate text-sm font-semibold text-fg">{type.name}</span>
          <span id={badgesId} className="flex flex-wrap items-center gap-1">
            {type.supports_sync ? <Badge icon={<RefreshCw />}>{t('catalog.sync')}</Badge> : null}
            {type.supports_webhook ? (
              <Badge icon={<Webhook />}>{t('catalog.webhook')}</Badge>
            ) : null}
            {configured > 0 ? (
              <Badge tone="accent">{t('catalog.configured', { count: configured })}</Badge>
            ) : null}
          </span>
        </div>
        {onSelect ? (
          <span
            aria-hidden
            className="grid size-7 shrink-0 place-items-center rounded-md border border-line text-fg-subtle transition-colors group-hover:border-accent-line group-hover:bg-accent-soft group-hover:text-accent-ink"
          >
            <Plus className="size-4" />
          </span>
        ) : null}
      </div>
      <p id={descriptionId} className="line-clamp-3 text-xs leading-relaxed text-fg-subtle">
        {type.description}
      </p>
    </>
  )
  const classes = cn(
    'group flex h-full flex-col gap-3 rounded-lg border border-line bg-surface-1 p-4 text-left shadow-sm',
    className,
  )
  if (!onSelect) return <div className={classes}>{body}</div>
  return (
    <button
      type="button"
      onClick={() => onSelect(type)}
      aria-label={t('catalog.addType', { name: type.name })}
      aria-describedby={`${badgesId} ${descriptionId}`}
      className={cn(
        classes,
        'transition-[border-color,box-shadow,transform] duration-150 hover:border-line-strong hover:shadow-md active:scale-[0.99]',
      )}
    >
      {body}
    </button>
  )
}
