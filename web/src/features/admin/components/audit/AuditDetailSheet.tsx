import { Filter, ScrollText } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { AuditEntry } from '@/api/types'
import { IPAddress } from '@/components/data/IPAddress'
import { KeyValueGrid } from '@/components/data/KeyValueGrid'
import { Button } from '@/components/ui/Button'
import { Sheet, SheetContent } from '@/components/ui/Sheet'
import { formatDate, formatTime } from '@/lib/format'

import { ActorLabel } from './ActorLabel'
import { AuditResultBadge } from './AuditResultBadge'
import { JsonView } from './JsonView'
import { useAuditActionLabel } from './useAuditActionLabel'

export interface AuditDetailSheetProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  entry: AuditEntry | null
  onFilterActor: (entry: AuditEntry) => void
  onFilterTarget: (entry: AuditEntry) => void
}

/** Full audit entry: who, what, on what, from where, and its metadata. */
export function AuditDetailSheet({
  open,
  onOpenChange,
  entry,
  onFilterActor,
  onFilterTarget,
}: AuditDetailSheetProps) {
  const { t } = useTranslation('admin')
  const actionLabel = useAuditActionLabel()
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      {entry ? (
        <SheetContent
          size="md"
          icon={<ScrollText />}
          title={actionLabel(entry.action) || entry.action}
          description={`${formatDate(entry.occurred_at)}, ${formatTime(entry.occurred_at)}`}
        >
          <div className="flex flex-col gap-5">
            <KeyValueGrid
              items={[
                {
                  label: t('audit.columns.result'),
                  value: <AuditResultBadge success={entry.success} />,
                },
                {
                  label: t('audit.columns.action'),
                  value: entry.action,
                  mono: true,
                  copy: entry.action,
                },
                {
                  label: t('audit.columns.actor'),
                  value: <ActorLabel type={entry.actor_type} label={entry.actor_label} />,
                  wide: true,
                },
                {
                  label: t('audit.detail.actorId'),
                  value: entry.actor_id,
                  mono: true,
                  copy: entry.actor_id || undefined,
                },
                {
                  label: t('audit.columns.ip'),
                  value: entry.ip ? <IPAddress value={entry.ip} /> : null,
                },
                {
                  label: t('audit.columns.target'),
                  value: entry.target_type
                    ? t(`audit.targetTypes.${entry.target_type}`, {
                        defaultValue: entry.target_type,
                      })
                    : null,
                },
                {
                  label: t('audit.detail.targetId'),
                  value: entry.target_id,
                  mono: true,
                  copy: entry.target_id || undefined,
                },
                { label: t('audit.detail.entryId'), value: `#${entry.id}`, mono: true },
              ]}
            />
            <div className="flex flex-wrap gap-2">
              {entry.actor_id ? (
                <Button size="sm" icon={<Filter />} onClick={() => onFilterActor(entry)}>
                  {t('audit.detail.byActor')}
                </Button>
              ) : null}
              {entry.target_id ? (
                <Button size="sm" icon={<Filter />} onClick={() => onFilterTarget(entry)}>
                  {t('audit.detail.forTarget')}
                </Button>
              ) : null}
            </div>
            <section className="flex flex-col gap-2">
              <h3 className="text-sm font-medium text-fg">{t('audit.detail.metadata')}</h3>
              {Object.keys(entry.metadata ?? {}).length > 0 ? (
                <JsonView value={entry.metadata} label={t('audit.detail.metadata')} />
              ) : (
                <p className="text-sm text-fg-subtle">{t('audit.detail.noMetadata')}</p>
              )}
            </section>
          </div>
        </SheetContent>
      ) : null}
    </Sheet>
  )
}
