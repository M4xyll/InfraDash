import { Network } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { AssetInterface } from '@/api/types'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import { StatusDot } from '@/components/data/StatusDot'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Bitrate } from '@/components/data/Units'
import { Badge } from '@/components/ui/Badge'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { EMPTY_VALUE } from '@/lib/format'

import { sortInterfaces } from '../../../lib/interfaces'

/** Network interfaces reported by the agent: uplinks first, with their last rates. */
export function InterfacesCard({ interfaces }: { interfaces: readonly AssetInterface[] }) {
  const { t } = useTranslation('inventory')
  const rows = useMemo(() => sortInterfaces(interfaces), [interfaces])
  const updatedAt = rows.reduce<string | null>(
    (latest, i) => (latest === null || i.updated_at > latest ? i.updated_at : latest),
    null,
  )
  const columns = useMemo<DataTableColumn<AssetInterface>[]>(
    () => [
      {
        id: 'name',
        header: t('interfaces.name'),
        cell: (i) => (
          <span className="flex flex-wrap items-center gap-1.5">
            <span className="font-mono text-[0.8rem] text-fg">{i.name}</span>
            {i.is_uplink ? <Badge tone="accent">{t('interfaces.uplink')}</Badge> : null}
            {i.is_virtual ? <Badge>{t('interfaces.virtual')}</Badge> : null}
          </span>
        ),
      },
      {
        id: 'state',
        header: t('interfaces.state'),
        cell: (i) => (
          <span className="inline-flex items-center gap-1.5 text-sm text-fg-muted">
            <StatusDot tone={i.is_up ? 'up' : 'down'} size="sm" pulse={false} />
            {i.is_up ? t('interfaces.up') : t('interfaces.down')}
          </span>
        ),
      },
      {
        id: 'addresses',
        header: t('interfaces.addresses'),
        hideBelow: 'md',
        cell: (i) =>
          i.addresses.length > 0 ? (
            <ul className="flex flex-col gap-0.5 font-mono text-[0.78rem] text-fg">
              {i.addresses.map((a) => (
                <li key={a} className="break-all">
                  {a}
                </li>
              ))}
            </ul>
          ) : (
            <span className="text-fg-faint">{EMPTY_VALUE}</span>
          ),
      },
      {
        id: 'mac',
        header: t('interfaces.mac'),
        hideBelow: 'xl',
        cell: (i) => (
          <span className="font-mono text-[0.78rem] text-fg-muted">{i.mac || EMPTY_VALUE}</span>
        ),
      },
      {
        id: 'speed',
        header: t('interfaces.speed'),
        align: 'right',
        hideBelow: 'lg',
        cell: (i) => <Bitrate mbps={i.speed_mbps} decimals={0} />,
      },
      {
        id: 'rx',
        header: t('live.inbound'),
        align: 'right',
        cell: (i) => <Bitrate bps={i.rx_bps} />,
      },
      {
        id: 'tx',
        header: t('live.outbound'),
        align: 'right',
        cell: (i) => <Bitrate bps={i.tx_bps} />,
      },
    ],
    [t],
  )
  return (
    <section aria-label={t('overview.interfaces')}>
      <SectionHeader
        as="h3"
        title={
          <span className="inline-flex items-center gap-2">
            <Network className="size-4 text-fg-subtle" aria-hidden />
            {t('overview.interfaces')}
          </span>
        }
        description={
          updatedAt ? (
            <>
              {t('overview.reportedAt')} <TimeAgo date={updatedAt} />
            </>
          ) : undefined
        }
      />
      <DataTable<AssetInterface>
        caption={t('overview.interfaces')}
        columns={columns}
        rows={rows}
        getRowId={(i) => i.name}
        density="compact"
      />
    </section>
  )
}
