import { Globe, MapPin, MoreHorizontal, Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { EnergyTariff } from '@/api/types'
import { formatDateFnsLocalized } from '@/components/data/charts/timeFormat'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { Card, CardHeader } from '@/components/ui/Card'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'
import { IconButton } from '@/components/ui/IconButton'
import { cn } from '@/lib/cn'

import { formatPrice } from '../../lib/money'
import { dayAsLocalDate, previousDay } from '../../lib/months'
import { tariffPeriod, type TariffGroup } from '../../lib/tariffs'

const fmtDay = (day: string) => formatDateFnsLocalized(dayAsLocalDate(day), 'PP')

export interface TariffGroupCardProps {
  group: TariffGroup
  /** "YYYY-MM-DD" (UTC). */
  today: string
  canWrite: boolean
  onAdd: (group: TariffGroup) => void
  onEdit: (tariff: EnergyTariff) => void
  onDelete: (tariff: EnergyTariff) => void
}

/** Price history of one scope (default tariff or a location), newest first. */
export function TariffGroupCard({
  group,
  today,
  canWrite,
  onAdd,
  onEdit,
  onDelete,
}: TariffGroupCardProps) {
  const { t } = useTranslation('energy')
  const isDefault = group.location === null
  const title = isDefault ? t('tariffs.default.title') : (group.location?.name ?? '')
  return (
    <Card>
      <CardHeader
        icon={isDefault ? <Globe /> : <MapPin />}
        title={title}
        description={isDefault ? t('tariffs.default.description') : undefined}
        actions={
          canWrite ? (
            <Button size="sm" icon={<Plus />} onClick={() => onAdd(group)}>
              {t('tariffs.addPrice')}
            </Button>
          ) : undefined
        }
      />
      <ul className="divide-y divide-line-subtle">
        {group.tariffs.map((tariff) => {
          const period = tariffPeriod(tariff, today)
          // `effective_to` is the next tariff's start, exclusive: show the last day it applies.
          const range = tariff.effective_to
            ? t('tariffs.range', {
                from: fmtDay(tariff.effective_from),
                to: fmtDay(previousDay(tariff.effective_to)),
              })
            : t('tariffs.since', { from: fmtDay(tariff.effective_from) })
          return (
            <li
              key={tariff.id}
              className={cn(
                'flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-2.5',
                period === 'past' && 'text-fg-muted',
              )}
            >
              <span className="min-w-36 numeric text-md font-semibold text-fg">
                {t('units.perKwh', { price: formatPrice(tariff.price_per_kwh, tariff.currency) })}
              </span>
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="flex flex-wrap items-center gap-2 text-sm">
                  {range}
                  {period === 'current' ? (
                    <Badge tone="up" dot>
                      {t('tariffs.current')}
                    </Badge>
                  ) : period === 'upcoming' ? (
                    <Badge tone="accent">{t('tariffs.upcoming')}</Badge>
                  ) : null}
                </span>
                {tariff.notes ? (
                  <span className="truncate text-xs text-fg-subtle">{tariff.notes}</span>
                ) : null}
              </span>
              <Badge mono className="shrink-0">
                {tariff.currency}
              </Badge>
              {canWrite ? (
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <IconButton
                      label={t('tariffs.actions', { range })}
                      icon={<MoreHorizontal />}
                      size="sm"
                      tooltip={false}
                    />
                  </DropdownMenuTrigger>
                  <DropdownMenuContent>
                    <DropdownMenuItem icon={<Pencil />} onSelect={() => onEdit(tariff)}>
                      {t('tariffs.edit')}
                    </DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem
                      icon={<Trash2 />}
                      tone="danger"
                      onSelect={() => onDelete(tariff)}
                    >
                      {t('tariffs.delete')}
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              ) : null}
            </li>
          )
        })}
      </ul>
    </Card>
  )
}
