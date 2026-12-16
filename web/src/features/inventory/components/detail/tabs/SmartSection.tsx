import { Disc3 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { AssetSmartDisk, AssetSmartTest } from '@/api/types'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Badge, type BadgeTone } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { EmptyState } from '@/components/ui/EmptyState'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { EMPTY_VALUE, formatNumber } from '@/lib/format'

import { useAssetSmart, useRequestSmartTest } from '../../../relatedApi'

const healthTone: Record<AssetSmartDisk['health'], BadgeTone> = {
  passed: 'up',
  failed: 'down',
  unknown: 'unknown',
}

const testStatusTone: Record<AssetSmartTest['status'], BadgeTone> = {
  requested: 'accent',
  done: 'up',
  failed: 'down',
  expired: 'unknown',
}

/** One self-test waiting to start. */
interface PendingTest {
  device: string
  type: 'short' | 'long'
}

/** SMART disks of the asset and its self-test history (docs/api.md §3). */
export function SmartSection({ assetId }: { assetId: string }) {
  const { t } = useTranslation('inventory')
  const smart = useAssetSmart(assetId, { enabled: true })
  const requestTest = useRequestSmartTest(assetId)
  const [pending, setPending] = useState<PendingTest | null>(null)

  const diskColumns: DataTableColumn<AssetSmartDisk>[] = [
    {
      id: 'device',
      header: t('smart.device'),
      sortValue: (d) => d.device,
      cell: (d) => <span className="font-mono text-[0.8rem]">{d.device}</span>,
    },
    {
      id: 'model',
      header: t('smart.model'),
      hideBelow: 'md',
      cell: (d) => (
        <span className="min-w-0 truncate text-sm text-fg-muted">
          {d.model || EMPTY_VALUE}
        </span>
      ),
    },
    {
      id: 'serial',
      header: t('smart.serial'),
      hideBelow: 'lg',
      cell: (d) => <span className="font-mono text-[0.8rem] text-fg-muted">{d.serial || EMPTY_VALUE}</span>,
    },
    {
      id: 'health',
      header: t('smart.health'),
      sortValue: (d) => d.health,
      cell: (d) => (
        <Badge tone={healthTone[d.health]} dot>
          {t(`smart.healthValues.${d.health}`)}
        </Badge>
      ),
    },
    {
      id: 'temperature',
      header: t('smart.temperature'),
      align: 'right',
      sortValue: (d) => d.temperature_c ?? -1,
      cell: (d) =>
        d.temperature_c === null || d.temperature_c === undefined ? (
          <span className="text-fg-faint">{EMPTY_VALUE}</span>
        ) : (
          <span className="tabular-nums">{t('smart.temperatureValue', { value: d.temperature_c })}</span>
        ),
    },
    {
      id: 'hours',
      header: t('smart.powerOnHours'),
      align: 'right',
      hideBelow: 'md',
      sortValue: (d) => d.power_on_hours ?? -1,
      cell: (d) =>
        d.power_on_hours === null || d.power_on_hours === undefined ? (
          <span className="text-fg-faint">{EMPTY_VALUE}</span>
        ) : (
          <span className="tabular-nums">{formatNumber(d.power_on_hours)}</span>
        ),
    },
    {
      id: 'actions',
      header: '',
      align: 'right',
      cell: (d) => (
        <span className="flex justify-end gap-1">
          <Button
            size="sm"
            variant="ghost"
            disabled={requestTest.isPending}
            onClick={() => setPending({ device: d.device, type: 'short' })}
          >
            {t('smart.runShort')}
          </Button>
          <Button
            size="sm"
            variant="ghost"
            disabled={requestTest.isPending}
            onClick={() => setPending({ device: d.device, type: 'long' })}
          >
            {t('smart.runLong')}
          </Button>
        </span>
      ),
    },
  ]

  const testColumns: DataTableColumn<AssetSmartTest>[] = [
    {
      id: 'device',
      header: t('smart.device'),
      sortValue: (x) => x.device,
      cell: (x) => <span className="font-mono text-[0.8rem]">{x.device}</span>,
    },
    {
      id: 'type',
      header: t('smart.type'),
      cell: (x) => t(`smart.typeValues.${x.type}`),
    },
    {
      id: 'status',
      header: t('smart.status'),
      sortValue: (x) => x.status,
      cell: (x) => (
        <Badge tone={testStatusTone[x.status]} dot>
          {t(`smart.statusValues.${x.status}`)}
        </Badge>
      ),
    },
    {
      id: 'result',
      header: t('smart.result'),
      hideBelow: 'md',
      cell: (x) => (
        <span className="text-sm text-fg-muted">{x.result_status || EMPTY_VALUE}</span>
      ),
    },
    {
      id: 'requested',
      header: t('smart.requested'),
      hideBelow: 'md',
      sortValue: (x) => x.requested_at,
      cell: (x) => <TimeAgo date={x.requested_at} />,
    },
    {
      id: 'resultAt',
      header: t('smart.resultAt'),
      sortValue: (x) => x.result_at ?? '',
      cell: (x) => <TimeAgo date={x.result_at ?? null} />,
    },
  ]

  return (
    <section>
      <SectionHeader title={t('smart.title')} description={t('smart.description')} />
      <DataTable<AssetSmartDisk>
        caption={t('smart.title')}
        columns={diskColumns}
        rows={smart.data?.disks}
        getRowId={(d) => d.device}
        loading={smart.isPending}
        error={smart.error}
        onRetry={() => void smart.refetch()}
        clientSort
        defaultClientSort="device"
        density="compact"
        skeletonRows={2}
        empty={
          <EmptyState size="compact" icon={<Disc3 />} title={t('smart.noDisks')} />
        }
      />
      {(smart.data?.tests.length ?? 0) > 0 && (
        <div className="mt-4">
          <h3 className="mb-2 text-sm font-medium text-fg-muted">{t('smart.history')}</h3>
          <DataTable<AssetSmartTest>
            caption={t('smart.history')}
            columns={testColumns}
            rows={smart.data?.tests}
            getRowId={(x) => x.id}
            loading={smart.isPending}
            error={smart.error}
            onRetry={() => void smart.refetch()}
            clientSort
            defaultClientSort="-requested"
            density="compact"
            skeletonRows={2}
          />
        </div>
      )}
      <ConfirmDialog
        open={pending !== null}
        onOpenChange={(open) => {
          if (!open) setPending(null)
        }}
        title={t('smart.confirmTitle', { device: pending?.device ?? '' })}
        description={t('smart.confirmDescription', {
          type: pending ? t(`smart.typeValues.${pending.type}`) : '',
          device: pending?.device ?? '',
        })}
        confirmLabel={t('smart.confirmRun')}
        tone="default"
        loading={requestTest.isPending}
        onConfirm={() => {
          if (!pending) return
          requestTest.mutate(
            { device: pending.device, type: pending.type },
            {
              onSuccess: () => {
                setPending(null)
              },
            },
          )
        }}
      />
    </section>
  )
}
