import { Globe, History, Plus, ReceiptText } from 'lucide-react'
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { EnergyTariff } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'
import { Skeleton } from '@/components/ui/Skeleton'
import { usePermission } from '@/lib/hooks/usePermission'
import { useNow } from '@/lib/hooks/useNow'
import { PERMISSIONS } from '@/lib/permissions'

import { useEnergyTariffs } from '../api'
import { EnergyPageHeader } from '../components/EnergyPageHeader'
import { DeleteTariffDialog } from '../components/tariffs/DeleteTariffDialog'
import { TariffFormSheet } from '../components/tariffs/TariffFormSheet'
import { TariffGroupCard } from '../components/tariffs/TariffGroupCard'
import { currencySuggestions, suggestedCurrency } from '../lib/money'
import { utcDayOf } from '../lib/months'
import type { TariffPreset } from '../lib/tariffForm'
import { groupTariffs, type TariffGroup } from '../lib/tariffs'

interface DialogState {
  kind: 'form' | 'delete' | null
  tariff: EnergyTariff | null
  location: TariffPreset['location']
}

/** /energy/tariffs: price per kWh of the default tariff and of each location, with history. */
export function EnergyTariffsPage() {
  const { t } = useTranslation('energy')
  const canWrite = usePermission(PERMISSIONS.energyWrite)
  const tariffs = useEnergyTariffs()
  const today = utcDayOf(useNow(60 * 60_000))
  const items = useMemo(() => tariffs.data ?? [], [tariffs.data])
  const groups = useMemo(() => groupTariffs(items), [items])
  const hasDefault = groups.some((g) => g.location === null)
  const [dialog, setDialog] = useState<DialogState>({ kind: null, tariff: null, location: null })
  const close = (open: boolean) => {
    if (!open) setDialog((d) => ({ ...d, kind: null }))
  }
  const openCreate = useCallback(
    (location: TariffPreset['location'] = null) =>
      setDialog({ kind: 'form', tariff: null, location }),
    [],
  )
  const onAdd = useCallback((g: TariffGroup) => openCreate(g.location), [openCreate])
  const onEdit = useCallback(
    (tariff: EnergyTariff) => setDialog({ kind: 'form', tariff, location: tariff.location }),
    [],
  )
  const onDelete = useCallback(
    (tariff: EnergyTariff) => setDialog({ kind: 'delete', tariff, location: tariff.location }),
    [],
  )

  let body
  if (tariffs.isError && !tariffs.data) {
    body = (
      <div className="panel">
        <ErrorState error={tariffs.error} onRetry={() => void tariffs.refetch()} />
      </div>
    )
  } else if (!tariffs.data) {
    body = (
      <div className="flex flex-col gap-4">
        <Skeleton className="h-32 w-full rounded-lg" />
        <Skeleton className="h-32 w-full rounded-lg" />
      </div>
    )
  } else if (groups.length === 0) {
    body = (
      <div className="panel">
        <EmptyState
          icon={<ReceiptText />}
          title={t('tariffs.emptyTitle')}
          description={t('tariffs.emptyDescription')}
          action={
            canWrite ? (
              <Button variant="primary" icon={<Plus />} onClick={() => openCreate(null)}>
                {t('tariffs.addDefault')}
              </Button>
            ) : undefined
          }
        />
      </div>
    )
  } else {
    body = (
      <div className="flex flex-col gap-4">
        {!hasDefault ? (
          <div className="panel">
            <EmptyState
              size="compact"
              icon={<Globe />}
              title={t('tariffs.noDefaultTitle')}
              description={t('tariffs.noDefaultDescription')}
              action={
                canWrite ? (
                  <Button size="sm" icon={<Plus />} onClick={() => openCreate(null)}>
                    {t('tariffs.addDefault')}
                  </Button>
                ) : undefined
              }
            />
          </div>
        ) : null}
        {groups.map((group) => (
          <TariffGroupCard
            key={group.key}
            group={group}
            today={today}
            canWrite={canWrite}
            onAdd={onAdd}
            onEdit={onEdit}
            onDelete={onDelete}
          />
        ))}
      </div>
    )
  }

  return (
    <>
      <EnergyPageHeader
        page={t('tariffs.title')}
        description={t('tariffs.description')}
        actions={
          canWrite ? (
            <Button variant="primary" icon={<Plus />} onClick={() => openCreate(null)}>
              {t('tariffs.add')}
            </Button>
          ) : null
        }
      />
      <p className="mb-4 flex items-start gap-2 text-xs text-fg-subtle">
        <History aria-hidden className="mt-px size-3.5 shrink-0" />
        {t('tariffs.howItWorks')}
      </p>
      {body}
      <TariffFormSheet
        open={dialog.kind === 'form'}
        onOpenChange={close}
        tariff={dialog.tariff}
        preset={{ location: dialog.location, currency: suggestedCurrency(items), today }}
        currencies={currencySuggestions(items)}
      />
      <DeleteTariffDialog
        open={dialog.kind === 'delete'}
        onOpenChange={close}
        tariff={dialog.tariff}
      />
    </>
  )
}
