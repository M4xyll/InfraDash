import { PlugZap, Plus } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { EnergyPDU } from '@/api/types'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { EMPTY_VALUE, formatNumber } from '@/lib/format'

import { PduActionsMenu, type PduAction } from './PduActionsMenu'

/** SNMPv3 security level, in the usual net-snmp words. */
function securityLevel(pdu: EnergyPDU): string {
  if (!pdu.v3_auth_protocol) return 'noAuthNoPriv'
  return pdu.v3_priv_protocol ? 'authPriv' : 'authNoPriv'
}

/** PDUs: address, SNMP settings, profile and the servers fed by their outlets. */
export function PdusTable({
  pdus,
  loading,
  error,
  onRetry,
  canWrite,
  onAction,
  onCreate,
}: {
  pdus: readonly EnergyPDU[] | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
  canWrite: boolean
  onAction: (action: PduAction, pdu: EnergyPDU) => void
  onCreate: () => void
}) {
  const { t } = useTranslation('energy')
  const columns = useMemo<DataTableColumn<EnergyPDU>[]>(() => {
    const list: DataTableColumn<EnergyPDU>[] = [
      {
        id: 'name',
        header: t('pdus.name'),
        sortValue: (p) => p.name.toLowerCase(),
        cell: (p) => (
          <span className="flex min-w-0 flex-col">
            <span className="font-medium text-fg">{p.name}</span>
            {p.notes ? (
              <span className="max-w-[24rem] truncate text-xs text-fg-subtle">{p.notes}</span>
            ) : null}
          </span>
        ),
      },
      {
        id: 'location',
        header: t('pdus.location'),
        hideBelow: 'lg',
        sortValue: (p) => p.location?.name.toLowerCase() ?? null,
        cell: (p) =>
          p.location ? (
            <span className="text-fg-muted">{p.location.name}</span>
          ) : (
            <span className="text-fg-faint">{EMPTY_VALUE}</span>
          ),
      },
      {
        id: 'address',
        header: t('pdus.address'),
        sortValue: (p) => p.host,
        cell: (p) => (
          <span className="font-mono text-[0.8rem] text-fg">
            {p.host}
            <span className="text-fg-subtle">:{p.port}</span>
          </span>
        ),
      },
      {
        id: 'snmp',
        header: t('pdus.snmp'),
        hideBelow: 'md',
        sortValue: (p) => p.snmp_version,
        cell: (p) => (
          <span className="flex flex-wrap items-center gap-1.5">
            <Badge mono>{p.snmp_version}</Badge>
            {p.snmp_version === 'v3' ? (
              <span className="text-xs text-fg-subtle">{securityLevel(p)}</span>
            ) : null}
          </span>
        ),
      },
      {
        id: 'profile',
        header: t('pdus.profile'),
        hideBelow: 'md',
        sortValue: (p) => p.profile,
        cell: (p) => (
          <span className="flex flex-col text-xs">
            <span className="text-sm text-fg">{t(`profiles.${p.profile}.label`)}</span>
            {p.multiplier !== 1 ? (
              <span className="text-fg-subtle">
                {t('pdus.multiplierShort', { value: formatNumber(p.multiplier, { decimals: 6 }) })}
              </span>
            ) : null}
          </span>
        ),
      },
      {
        id: 'outlets',
        header: t('pdus.outlets'),
        sortValue: (p) => p.outlets.length,
        cell: (p) =>
          p.outlets.length === 0 ? (
            <span className="text-xs text-fg-faint">{t('pdus.noOutlets')}</span>
          ) : (
            <ul className="flex flex-col gap-0.5 text-sm">
              {p.outlets.map((o) => (
                <li key={o.outlet} className="flex items-center gap-1.5">
                  <span className="w-10 shrink-0 numeric text-xs text-fg-subtle">#{o.outlet}</span>
                  <Link
                    to={`/assets/${o.asset.id}?tab=energy`}
                    className="truncate text-fg underline-offset-2 hover:text-accent-ink hover:underline"
                  >
                    {o.asset.name}
                  </Link>
                </li>
              ))}
            </ul>
          ),
      },
    ]
    if (canWrite) {
      list.push({
        id: 'actions',
        header: <span className="sr-only">{t('pdus.actionsHeader')}</span>,
        align: 'right',
        width: '3rem',
        cell: (p) => <PduActionsMenu pdu={p} onAction={onAction} />,
      })
    }
    return list
  }, [t, canWrite, onAction])

  return (
    <DataTable<EnergyPDU>
      caption={t('pdus.title')}
      columns={columns}
      rows={pdus}
      getRowId={(p) => p.id}
      loading={loading}
      error={error}
      onRetry={onRetry}
      clientSort
      skeletonRows={3}
      empty={
        <EmptyState
          icon={<PlugZap />}
          title={t('pdus.emptyTitle')}
          description={t('pdus.emptyDescription')}
          action={
            canWrite ? (
              <Button variant="primary" icon={<Plus />} onClick={onCreate}>
                {t('pdus.add')}
              </Button>
            ) : undefined
          }
        />
      }
    />
  )
}
